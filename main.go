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

	fs := flag.NewFlagSet("aicmd", flag.ContinueOnError)
	fs.SetOutput(stderr)
	model := fs.String("m", "", "model spec override: provider/model/thinking (e.g. "+defaultModelSpec+")")
	var verbose bool
	fs.BoolVar(&verbose, "v", false, "shorthand for --verbose")
	fs.BoolVar(&verbose, "verbose", false, "show the prompt sent to the model and the model's thinking")
	showVersion := fs.Bool("version", false, "print version")
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	if err := checkFlagDashes(argv); err != nil {
		return err
	}
	if err := fs.Parse(argv); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if *showVersion {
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
		fs.Usage()
		return errors.New("no prompt given")
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	specStr := cfg.Model
	if *model != "" {
		specStr = *model
	}
	spec, err := parseModelSpec(specStr)
	if err != nil {
		return err
	}
	prov, err := getProvider(spec.Provider)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var trace *Trace
	if verbose {
		trace = NewTrace(stderr)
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
// (--verbose). Like flag.Parse, it stops at the first non-flag argument.
func checkFlagDashes(argv []string) error {
	for _, a := range argv {
		if len(a) < 2 || a[0] != '-' || a == "--" {
			break
		}
		name, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if strings.HasPrefix(a, "--") && len(name) == 1 {
			return fmt.Errorf("use -%s (short flags take a single dash)", name)
		}
		if !strings.HasPrefix(a, "--") && len(name) > 1 {
			return fmt.Errorf("use --%s (long flags take a double dash)", name)
		}
	}
	return nil
}

// isTTY reports whether f is a real terminal.
func isTTY(f *os.File) bool {
	return isTerminal(f.Fd())
}
