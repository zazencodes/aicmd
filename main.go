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
  aicmd <prompt words...>   generate a command, inject it into the terminal
                            input buffer, and copy it to the clipboard
  ... | aicmd               read the prompt from stdin when no args are given

The generated command is never executed by aicmd itself — it appears at
your prompt (and on your clipboard) so you can review it and press Enter.

Flags:
`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "aicmd:", err)
		os.Exit(1)
	}
}

func run(argv []string, stdin *os.File, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("aicmd", flag.ContinueOnError)
	fs.SetOutput(stderr)
	model := fs.String("m", "", "model to pass through to codex")
	provider := fs.String("p", "codex", "provider to use")
	noInject := fs.Bool("no-inject", false, "print only; do not inject into the terminal")
	noClipboard := fs.Bool("no-clipboard", false, "do not copy to the clipboard")
	showVersion := fs.Bool("v", false, "print version")
	showVersionLong := fs.Bool("version", false, "print version")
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
	if *showVersion || *showVersionLong {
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

	prov, err := getProvider(*provider)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	command, err := prov.Command(ctx, buildPrompt(request), Options{Model: *model})
	if err != nil {
		return err
	}
	if command == "" {
		return errors.New("provider returned an empty command")
	}

	injected := false
	if !*noInject && isTTY(os.Stdout) {
		if err := injectIntoTerminal(command); err != nil {
			fmt.Fprintf(stderr, "aicmd: terminal injection unavailable (%v); printing instead\n", err)
		} else {
			injected = true
		}
	}
	if !injected {
		fmt.Fprintln(stdout, command)
	}

	if !*noClipboard {
		if err := copyToClipboard(command); err != nil {
			fmt.Fprintf(stderr, "aicmd: clipboard: %v\n", err)
		}
	}
	return nil
}

// isTTY reports whether f is a character device (terminal).
func isTTY(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
