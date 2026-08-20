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

func run(argv []string, stdin *os.File, stdout, stderr io.Writer) error {
	if len(argv) > 0 && argv[0] == "config" {
		return runConfig(argv[1:], stdout, stderr)
	}

	fs := flag.NewFlagSet("aicmd", flag.ContinueOnError)
	fs.SetOutput(stderr)
	model := fs.String("m", "", "model spec override: provider/model/thinking (e.g. "+defaultModelSpec+")")
	showVersion := fs.Bool("v", false, "print version")
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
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

	command, err := prov.Command(ctx, buildPrompt(request), spec)
	if err != nil {
		return err
	}
	if command == "" {
		return errors.New("provider returned an empty command")
	}

	injected := false
	if isTTY(os.Stdout) {
		if err := injectIntoTerminal(command); err != nil {
			fmt.Fprintf(stderr, "aicmd: terminal injection unavailable (%v); printing instead\n", err)
		} else {
			injected = true
		}
	}
	if !injected {
		fmt.Fprintln(stdout, command)
	}

	if cfg.Clipboard {
		if err := copyToClipboard(command); err != nil {
			fmt.Fprintf(stderr, "aicmd: clipboard: %v\n", err)
		}
	}
	return nil
}

// isTTY reports whether f is a real terminal.
func isTTY(f *os.File) bool {
	return isTerminal(f.Fd())
}
