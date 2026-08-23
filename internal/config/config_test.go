package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zazencodes/aicmd/internal/provider"
)

// useTempConfig points XDG_CONFIG_HOME at a fresh directory.
func useTempConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	return filepath.Join(dir, "aicmd.toml")
}

func TestConfigPath(t *testing.T) {
	t.Run("absolute XDG path", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", dir)
		got, err := configPath()
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(dir, "aicmd.toml"); got != want {
			t.Errorf("configPath() = %q, want %q", got, want)
		}
	})

	t.Run("relative XDG path falls back", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_CONFIG_HOME", "relative/config")
		got, err := configPath()
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(home, ".config", "aicmd.toml"); got != want {
			t.Errorf("configPath() = %q, want %q", got, want)
		}
	})
}

func TestLoadConfigDefaults(t *testing.T) {
	useTempConfig(t) // file does not exist
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Model != provider.DefaultModelSpec {
		t.Errorf("default model = %q, want %q", cfg.Model, provider.DefaultModelSpec)
	}
	if cfg.Clipboard {
		t.Error("clipboard should default to off")
	}
	for key, want := range map[string]string{
		"ollama.local_url": provider.OllamaDefaultBaseURL,
		"llama.local_url":  provider.LlamaDefaultBaseURL,
	} {
		got, err := cfg.value(key)
		if err != nil || got != want {
			t.Errorf("%s default = %q, %v; want %q", key, got, err, want)
		}
	}
	if len(cfg.set) != 0 {
		t.Errorf("no keys should be marked set, got %v", cfg.set)
	}
}

func TestConfigSetSaveLoadRoundTrip(t *testing.T) {
	p := useTempConfig(t)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.setValue("model", "codex/gpt-5/medium"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.setValue("clipboard", "on"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.setValue("ollama.local_url", "http://ollama.test:11434/v1/"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.setValue("llama.local_url", "https://llama.test/v1/"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	b, _ := os.ReadFile(p)
	text := string(b)
	if !strings.Contains(text, `model = "codex/gpt-5/medium"`) {
		t.Errorf("saved file missing model line:\n%s", text)
	}
	if !strings.Contains(text, "clipboard = true") {
		t.Errorf("saved file missing clipboard line:\n%s", text)
	}
	if !strings.Contains(text, "[ollama]\nlocal_url = \"http://ollama.test:11434/v1/\"") ||
		!strings.Contains(text, "[llama]\nlocal_url = \"https://llama.test/v1/\"") {
		t.Errorf("saved file missing provider tables:\n%s", text)
	}

	cfg2, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg2.Model != "codex/gpt-5/medium" || !cfg2.Clipboard ||
		cfg2.OllamaLocalURL != "http://ollama.test:11434/v1/" || cfg2.LlamaLocalURL != "https://llama.test/v1/" {
		t.Errorf("reload mismatch: %+v", cfg2)
	}
}

func TestConfigSetRejectsBadValues(t *testing.T) {
	useTempConfig(t)
	cfg, _ := Load()
	for _, kv := range [][2]string{
		{"model", "not-a-spec"},
		{"model", "codex/gpt-5/slow"},
		{"clipboard", "yes"},
		{"ollama.local_url", "localhost:11434/v1"},
		{"nope", "x"},
	} {
		if err := cfg.setValue(kv[0], kv[1]); err == nil {
			t.Errorf("setValue(%q, %q) should fail", kv[0], kv[1])
		}
	}
}

func TestLoadConfigStrict(t *testing.T) {
	p := useTempConfig(t)
	for _, content := range []string{
		"this is not toml\n",
		"unknown_key = 1\n",
		"model = unquoted\n",
		"clipboard = maybe\n",
		"[ollama]\nlocal_url = \"file:///tmp/socket\"\n",
		"[unknown]\nlocal_url = \"http://localhost\"\n",
	} {
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(); err == nil {
			t.Errorf("loadConfig(%q) should fail", content)
		}
	}
}

func TestLoadConfigToleratesCommentsAndBlankLines(t *testing.T) {
	p := useTempConfig(t)
	content := "# aicmd config\n\nmodel = \"codex/gpt-5/high\" # pinned\nclipboard = off\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Model != "codex/gpt-5/high" || cfg.Clipboard {
		t.Errorf("unexpected config: %+v", cfg)
	}
}

func TestRunConfigCLI(t *testing.T) {
	useTempConfig(t)
	var out, errb strings.Builder

	if err := Run([]string{"set", "model", "codex/gpt-5/high"}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := Run([]string{"get", "model"}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "codex/gpt-5/high" {
		t.Errorf("get model = %q", got)
	}

	out.Reset()
	if err := Run([]string{"list"}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	list := out.String()
	if !strings.Contains(list, "model = codex/gpt-5/high") {
		t.Errorf("list missing model:\n%s", list)
	}
	if !strings.Contains(list, "clipboard = off (default)") {
		t.Errorf("list missing clipboard default:\n%s", list)
	}

	if err := Run([]string{"get", "nope"}, &out, &errb); err == nil {
		t.Error("get with unknown key should fail")
	}
	if err := Run([]string{"frobnicate"}, &out, &errb); err == nil {
		t.Error("unknown subcommand should fail")
	}
}

// writeFakeCodex installs a fake codex CLI: it logs its argv to the file
// named by AICMD_FAKE_ARGS, drains the stdin prompt, emits a fake thinking
// line on stderr, and writes a canned command to the -o file.
