package cli

import (
	"fmt"
	"strings"

	"github.com/zazencodes/aicmd/internal/provider"
)

const usage = `aicmd — natural language → shell command

Usage:
  aicmd <prompt words...>   generate a command and inject it into the
                            terminal input buffer
  ... | aicmd               read the prompt from stdin when no args are given
  aicmd config list         show current configuration
  aicmd config get <key>    print one setting (model, clipboard)
  aicmd config set <key> <value>
                            e.g. aicmd config set model ` + provider.DefaultModelSpec + `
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
