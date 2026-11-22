package config

import (
	"errors"
	"fmt"
	"io"

	"github.com/zazencodes/aicmd/internal/provider"
)

const configUsage = `usage:
  aicmd config list              show all settings
  aicmd config get <key>         print one setting
  aicmd config set <key> <value> update the config file

keys:
  model       provider/model/effort, e.g. ` + provider.DefaultModelSpec + `
  clipboard   on | off
  ollama.local_url    Ollama OpenAI-compatible endpoint
  llama.local_url   llama.cpp OpenAI-compatible endpoint
`

func Run(args []string, stdout, stderr io.Writer) error {
	fail := func(err error) error {
		fmt.Fprint(stderr, configUsage)
		return err
	}
	if len(args) == 0 {
		return fail(errors.New("config: missing subcommand (list, get, set)"))
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return fail(errors.New("config list takes no arguments"))
		}
		cfg, err := Load()
		if err != nil {
			return err
		}
		for _, k := range Keys {
			v, _ := cfg.value(k)
			src := ""
			if !cfg.set[k] {
				src = " (default)"
			}
			fmt.Fprintf(stdout, "%s = %s%s\n", k, v, src)
		}
		return nil
	case "get":
		if len(args) != 2 {
			return fail(errors.New("config get: want exactly one key"))
		}
		cfg, err := Load()
		if err != nil {
			return err
		}
		v, err := cfg.value(args[1])
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, v)
		return nil
	case "set":
		if len(args) != 3 {
			return fail(errors.New("config set: want a key and a value"))
		}
		cfg, err := Load()
		if err != nil {
			return err
		}
		if err := cfg.setValue(args[1], args[2]); err != nil {
			return err
		}
		if err := cfg.Save(); err != nil {
			return fmt.Errorf("writing config: %w", err)
		}
		v, _ := cfg.value(args[1])
		fmt.Fprintf(stdout, "%s = %s\n", args[1], v)
		return nil
	default:
		return fail(fmt.Errorf("config: unknown subcommand %q", args[0]))
	}
}
