package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/zazencodes/aicmd/internal/config"
	"github.com/zazencodes/aicmd/internal/debug"
	"github.com/zazencodes/aicmd/internal/provider"
	"github.com/zazencodes/aicmd/internal/terminal"
)

// Run is the whole pipeline: parse the argv, generate a command from the
// configured provider, then deliver it to the terminal. version is injected
// from package main, which is where -ldflags -X writes it.
func Run(version string, argv []string, stdin *os.File, stdout, stderr io.Writer) error {
	debug.Setup()
	if len(argv) > 0 && argv[0] == "config" {
		return config.Run(argv[1:], stdout, stderr)
	}
	// Detached injector child — see scheduleInjection. Hidden; not in usage.
	if len(argv) > 0 && argv[0] == terminal.BGInjectArg {
		return terminal.RunBGInject()
	}
	if len(argv) == 0 && isTTY(stdin) {
		fmt.Fprint(stdout, usage)
		return nil
	}

	fs := flag.NewFlagSet("aicmd", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var model string
	fs.StringVar(&model, "m", "", "shorthand for --model")
	fs.StringVar(&model, "model", "", "model spec override: provider/model/effort (e.g. "+provider.DefaultModelSpec+")")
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

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	specStr := cfg.Model
	if model != "" {
		specStr = model
	}
	spec, err := provider.ParseModelSpec(specStr)
	if err != nil {
		return err
	}
	prov, err := provider.Get(spec.Provider, provider.Options{
		OllamaLocalURL: cfg.OllamaLocalURL,
		LlamaLocalURL:  cfg.LlamaLocalURL,
	})
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var trace *provider.Trace
	if verbose {
		trace = provider.NewTrace(stderr)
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
	debug.Logf("stdin tty=%v, stdout tty=%v", isTTY(stdin), isTTY(os.Stdout))
	if isTTY(os.Stdout) {
		if reason := terminal.InjectionBlocker(); reason != "" {
			fmt.Fprintf(stderr, "aicmd: %s; printing instead\n", reason)
		} else if err := terminal.ScheduleInjection(command); err != nil {
			fmt.Fprintf(stderr, "aicmd: terminal injection unavailable (%v); printing instead\n", err)
		} else {
			injected = true
		}
		debug.Logf("injection scheduled=%v", injected)
	}
	if !injected {
		fmt.Fprintln(stdout, command)
		debug.Logf("printed to stdout")
	}

	if cfg.Clipboard {
		if err := terminal.CopyToClipboard(command); err != nil {
			fmt.Fprintf(stderr, "aicmd: clipboard: %v\n", err)
		}
	}
	return nil
}

// isTTY reports whether f is a real terminal.
func isTTY(f *os.File) bool {
	return terminal.IsTerminal(f.Fd())
}
