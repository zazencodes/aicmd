package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// version is set via -ldflags "-X main.version=<tag>" at release time.
var version = "dev"

const usage = `aicmd — natural language → shell command

Usage:
  aicmd <prompt words...>   generate a command and inject it into the
                            terminal input buffer
  ... | aicmd               read the prompt from stdin when no args are given
  aicmd config list         show current configuration
  aicmd config get <key>    print one setting (model, clipboard)
  aicmd config set <key> <value>
                            e.g. aicmd config set model codex/gpt-5.6-terra/medium
                                 aicmd config set clipboard on

The generated command is never executed by aicmd itself — it appears at
your prompt so you can review it and press Enter.

Config file: ~/.config/aicmd.toml

Flags:
  -m, --model <spec>  override the configured provider/model/effort spec
  -x, --verbose       show configuration, model prompt, and thinking
  -v, --version       print version
  -h, --help          print help
`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "aicmd:", err)
		os.Exit(1)
	}
}

// debugf is a no-op unless AICMD_DEBUG is set: "1"/"true" logs to stderr,
// any other value is treated as a log file path (used by the detached
// injector child, whose stderr goes nowhere).
var debugf = func(string, ...any) {}

func setupDebug() {
	switch d := os.Getenv("AICMD_DEBUG"); d {
	case "":
	case "1", "true":
		debugf = func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, "aicmd debug: "+format+"\n", args...)
		}
	default:
		debugf = func(format string, args ...any) {
			f, err := os.OpenFile(d, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
			if err != nil {
				return
			}
			defer f.Close()
			fmt.Fprintf(f, "aicmd debug: "+format+"\n", args...)
		}
	}
}

func run(argv []string, stdin *os.File, stdout, stderr io.Writer) error {
	setupDebug()
	if len(argv) > 0 && argv[0] == "config" {
		return runConfig(argv[1:], stdout, stderr)
	}
	// Detached injector child — see scheduleInjection. Hidden; not in usage.
	if len(argv) > 0 && argv[0] == bgInjectArg {
		return runBGInject()
	}
	if len(argv) == 0 && isTTY(stdin) {
		fmt.Fprint(stdout, usage)
		return nil
	}

	fs := flag.NewFlagSet("aicmd", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var model string
	fs.StringVar(&model, "m", "", "shorthand for --model")
	fs.StringVar(&model, "model", "", "model spec override: provider/model/effort (e.g. "+defaultModelSpec+")")
	var verbose bool
	fs.BoolVar(&verbose, "x", false, "shorthand for --verbose")
	fs.BoolVar(&verbose, "verbose", false, "show configuration, the model prompt, and the model's thinking")
	var showVersion bool
	fs.BoolVar(&showVersion, "v", false, "shorthand for --version")
	fs.BoolVar(&showVersion, "version", false, "print version")
	fs.Usage = func() {}
	if err := checkFlagDashes(argv); err != nil {
		return err
	}
	parseArgv, err := intersperseFlags(argv)
	if err != nil {
		return err
	}
	if err := fs.Parse(parseArgv); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprint(stdout, usage)
			return nil
		}
		return err
	}
	if showVersion {
		fmt.Fprintln(stdout, "aicmd", version)
		return nil
	}

	request := strings.Join(fs.Args(), " ")
	if request == "" && !isTTY(stdin) {
		b, err := io.ReadAll(stdin)
		if err != nil {
			return err
		}
		request = strings.TrimSpace(string(b))
	}
	if request == "" {
		return errors.New("no prompt given")
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	specStr := cfg.Model
	if model != "" {
		specStr = model
	}
	spec, err := parseModelSpec(specStr)
	if err != nil {
		return err
	}
	prov, err := getProvider(spec.Provider)
	if err != nil {
		return err
	}
	if configurable, ok := prov.(interface{ configure(Config) }); ok {
		configurable.configure(cfg)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var trace *Trace
	if verbose {
		trace = NewTrace(stderr)
		trace.Section("configuration")
		trace.Log("model     " + specStr)
		trace.Log(fmt.Sprintf("clipboard %t", cfg.Clipboard))
		trace.Log("")
	}
	command, err := prov.Command(ctx, buildPrompt(request), spec, trace)
	if err != nil {
		return err
	}
	if command == "" {
		return errors.New("provider returned an empty command")
	}

	injected := false
	debugf("stdin tty=%v, stdout tty=%v", isTTY(stdin), isTTY(os.Stdout))
	if isTTY(os.Stdout) {
		if reason := injectionBlocker(); reason != "" {
			fmt.Fprintf(stderr, "aicmd: %s; printing instead\n", reason)
		} else if err := scheduleInjection(command); err != nil {
			fmt.Fprintf(stderr, "aicmd: terminal injection unavailable (%v); printing instead\n", err)
		} else {
			injected = true
		}
		debugf("injection scheduled=%v", injected)
	}
	if !injected {
		fmt.Fprintln(stdout, command)
		debugf("printed to stdout")
	}

	if cfg.Clipboard {
		if err := copyToClipboard(command); err != nil {
			fmt.Fprintf(stderr, "aicmd: clipboard: %v\n", err)
		}
	}
	return nil
}

// checkFlagDashes enforces the CLI convention Go's flag package ignores:
// single dash for one-letter short flags (-v), double dash for long flags
// (--verbose). Known flags are checked anywhere before a -- separator.
func checkFlagDashes(argv []string) error {
	for _, a := range argv {
		if a == "--" {
			break
		}
		if len(a) < 2 || a[0] != '-' {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !isFlagName(name) {
			continue
		}
		if strings.HasPrefix(a, "--") && len(name) == 1 {
			return fmt.Errorf("use -%s (short flags take a single dash)", name)
		}
		if !strings.HasPrefix(a, "--") && len(name) > 1 {
			return fmt.Errorf("use --%s (long flags take a double dash)", name)
		}
	}
	return nil
}

func isFlagName(name string) bool {
	switch name {
	case "m", "model", "x", "verbose", "v", "version", "h", "help":
		return true
	}
	return false
}

// intersperseFlags moves recognized flags ahead of prompt words because the
// standard flag package stops parsing at the first positional argument.
func intersperseFlags(argv []string) ([]string, error) {
	var flags, words []string
	seenWord := false
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if a == "--" {
			words = append(words, argv[i+1:]...)
			break
		}
		name, _, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if strings.HasPrefix(a, "-") && isFlagName(name) {
			flags = append(flags, a)
			if (name == "m" || name == "model") && !hasValue {
				if i+1 >= len(argv) {
					return nil, fmt.Errorf("flag needs an argument: %s", a)
				}
				i++
				flags = append(flags, argv[i])
			}
			continue
		}
		if strings.HasPrefix(a, "-") && !seenWord {
			flags = append(flags, a)
			continue
		}
		seenWord = true
		words = append(words, a)
	}
	return append(flags, words...), nil
}

// isTTY reports whether f is a real terminal.
func isTTY(f *os.File) bool {
	return isTerminal(f.Fd())
}
