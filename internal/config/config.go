package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zazencodes/aicmd/internal/provider"
)

// Keys lists every valid config key, in display order.
var Keys = []string{"model", "clipboard", "ollama.local_url", "llama.local_url"}

// Config holds aicmd's settings, stored in $XDG_CONFIG_HOME/aicmd.toml
// (or ~/.config/aicmd.toml when XDG_CONFIG_HOME is unset).
// The file format is a minimal TOML subset: one `key = value` per line,
// two provider tables, `#` comments, quoted strings and booleans only.
type Config struct {
	Model          string // provider/model/effort
	Clipboard      bool
	OllamaLocalURL string
	LlamaLocalURL  string
	set            map[string]bool // keys explicitly present in the file
}

func configPath() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "aicmd.toml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locating home directory: %w", err)
	}
	return filepath.Join(home, ".config", "aicmd.toml"), nil
}

// loadConfig reads the config file, applying defaults for unset keys.
// A missing file is not an error.
func Load() (Config, error) {
	cfg := Config{Model: provider.DefaultModelSpec, set: map[string]bool{}}
	path, err := configPath()
	if err != nil {
		return cfg, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("reading config: %w", err)
	}
	section := ""
	for n, raw := range strings.Split(string(b), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if !strings.HasSuffix(line, "]") || strings.Contains(line[1:len(line)-1], "[") {
				return cfg, fmt.Errorf("%s:%d: malformed table %q", path, n+1, line)
			}
			section = line[1 : len(line)-1]
			if section != "ollama" && section != "llama" {
				return cfg, fmt.Errorf("%s:%d: unknown table %q", path, n+1, section)
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return cfg, fmt.Errorf("%s:%d: malformed line %q (want key = value)", path, n+1, line)
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if section != "" {
			key = section + "." + key
		}
		if err := cfg.parseValue(key, value); err != nil {
			return cfg, fmt.Errorf("%s:%d: %w", path, n+1, err)
		}
		cfg.set[key] = true
	}
	return cfg, nil
}

// parseValue sets a field from a TOML file value (model is quoted there).
func (c *Config) parseValue(key, value string) error {
	switch key {
	case "model":
		s, err := parseTOMLString(value)
		if err != nil {
			return err
		}
		c.Model = s
	case "clipboard":
		b, err := parseBool(value)
		if err != nil {
			return err
		}
		c.Clipboard = b
	case "ollama.local_url":
		s, err := parseTOMLString(value)
		if err != nil {
			return err
		}
		if err := validateLocalURL(s); err != nil {
			return err
		}
		c.OllamaLocalURL = s
	case "llama.local_url":
		s, err := parseTOMLString(value)
		if err != nil {
			return err
		}
		if err := validateLocalURL(s); err != nil {
			return err
		}
		c.LlamaLocalURL = s
	default:
		return fmt.Errorf("unknown config key %q (valid: %s)", key, strings.Join(Keys, ", "))
	}
	return nil
}

// setValue sets a field from a `config set` CLI value (validated).
func (c *Config) setValue(key, value string) error {
	switch key {
	case "model":
		if _, err := provider.ParseModelSpec(value); err != nil {
			return err
		}
		c.Model = value
	case "clipboard":
		b, err := parseBool(value)
		if err != nil {
			return err
		}
		c.Clipboard = b
	case "ollama.local_url":
		if err := validateLocalURL(value); err != nil {
			return err
		}
		c.OllamaLocalURL = value
	case "llama.local_url":
		if err := validateLocalURL(value); err != nil {
			return err
		}
		c.LlamaLocalURL = value
	default:
		return fmt.Errorf("unknown config key %q (valid: %s)", key, strings.Join(Keys, ", "))
	}
	c.set[key] = true
	return nil
}

// value renders a key's current value (booleans as on/off).
func (c Config) value(key string) (string, error) {
	switch key {
	case "model":
		return c.Model, nil
	case "clipboard":
		if c.Clipboard {
			return "on", nil
		}
		return "off", nil
	case "ollama.local_url":
		if c.OllamaLocalURL == "" {
			return provider.OllamaDefaultBaseURL, nil
		}
		return c.OllamaLocalURL, nil
	case "llama.local_url":
		if c.LlamaLocalURL == "" {
			return provider.LlamaDefaultBaseURL, nil
		}
		return c.LlamaLocalURL, nil
	}
	return "", fmt.Errorf("unknown config key %q (valid: %s)", key, strings.Join(Keys, ", "))
}

// save writes the config file, preserving only explicitly-set keys.
func (c Config) Save() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# aicmd configuration\n")
	for _, k := range Keys[:2] {
		if !c.set[k] {
			continue
		}
		switch k {
		case "model":
			fmt.Fprintf(&b, "model = %q\n", c.Model)
		case "clipboard":
			fmt.Fprintf(&b, "clipboard = %t\n", c.Clipboard)
		}
	}
	for _, section := range []struct {
		name, key, value string
	}{
		{"ollama", "ollama.local_url", c.OllamaLocalURL},
		{"llama", "llama.local_url", c.LlamaLocalURL},
	} {
		if !c.set[section.key] {
			continue
		}
		fmt.Fprintf(&b, "\n[%s]\nlocal_url = %q\n", section.name, section.value)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".aicmd.toml-*")
	if err != nil {
		return fmt.Errorf("creating temporary config: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return fmt.Errorf("setting config permissions: %w", err)
	}
	if _, err := io.WriteString(tmp, b.String()); err != nil {
		tmp.Close()
		return fmt.Errorf("writing config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("syncing config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing config: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replacing config: %w", err)
	}
	return nil
}

// parseTOMLString reads a "quoted" value, allowing a trailing # comment.
// No escape sequences — model specs never contain quotes or backslashes.
func parseTOMLString(v string) (string, error) {
	if !strings.HasPrefix(v, `"`) {
		return "", fmt.Errorf("value must be a quoted string, got %q", v)
	}
	end := strings.LastIndex(v, `"`)
	if end == 0 {
		return "", fmt.Errorf("unterminated string %q", v)
	}
	if rest := strings.TrimSpace(v[end+1:]); rest != "" && !strings.HasPrefix(rest, "#") {
		return "", fmt.Errorf("unexpected content after string: %q", rest)
	}
	return v[1:end], nil
}

func validateLocalURL(value string) error {
	if !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
		return fmt.Errorf("local_url must start with http:// or https://, got %q", value)
	}
	return nil
}

// parseBool accepts true/false (TOML style) and on/off (CLI style),
// allowing a trailing # comment.
func parseBool(v string) (bool, error) {
	if i := strings.Index(v, "#"); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	switch v {
	case "true", "on":
		return true, nil
	case "false", "off":
		return false, nil
	}
	return false, fmt.Errorf("want true/false (or on/off), got %q", v)
}
