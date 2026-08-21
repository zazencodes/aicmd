package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBuildPrompt(t *testing.T) {
	t.Setenv("SHELL", "/bin/zsh")
	p := buildPrompt("list js files recursively")

	wants := []string{
		"Request: list js files recursively",
		"shell: /bin/zsh",
		"OS: " + runtime.GOOS,
		"arch: " + runtime.GOARCH,
		"cwd: ",
		"single-line",
		"No markdown",
	}
	for _, want := range wants {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q\n--- prompt ---\n%s", want, p)
		}
	}
}

func TestCleanCommand(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "ls -la", "ls -la"},
		{"trailing newline", "ls -la\n", "ls -la"},
		{"surrounding blank lines", "\n\n  ls -la  \n\n", "ls -la"},
		{"fenced block", "```sh\nls -la\n```\n", "ls -la"},
		{"fenced no language", "```\nfind . -name '*.js'\n```", "find . -name '*.js'"},
		{"inline backticks", "`ls -la`", "ls -la"},
		{"double quoted", "\"ls -la\"", "ls -la"},
		{"single quoted", "'ls -la'", "ls -la"},
		{"inner quotes preserved", "find . -name '*.js'", "find . -name '*.js'"},
		{"explanation before command", "Sure! Here you go:\nls -la", "Sure! Here you go:"},
		{"fence glued to prose", "Sure! ```sh\nfind . -type f\n```", "find . -type f"},
		{"dollar prompt stripped", "$ ls -la", "ls -la"},
		{"empty", "", ""},
		{"only fences", "```\n```", ""},
		{"whitespace only", "  \n\t\n", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := cleanCommand(tc.in); got != tc.want {
				t.Errorf("cleanCommand(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestLegacyTIOCSTIDisabled(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-file")
	if legacyTIOCSTIDisabled(missing) {
		t.Error("missing sysctl file (pre-6.2 kernel) should not block injection")
	}

	cases := []struct {
		name    string
		content string
		want    bool
	}{
		{"disabled", "0\n", true},
		{"disabled no newline", "0", true},
		{"enabled", "1\n", false},
		{"garbage", "not-a-number\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "legacy_tiocsti")
			if err := os.WriteFile(p, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			if got := legacyTIOCSTIDisabled(p); got != tc.want {
				t.Errorf("legacyTIOCSTIDisabled(%q) = %v, want %v", tc.content, got, tc.want)
			}
		})
	}
}

func TestLooksLikeAuthError(t *testing.T) {
	auth := []string{
		"401 Unauthorized",
		"error: not logged in, run codex login",
		"Authentication failed",
	}
	for _, m := range auth {
		if !looksLikeAuthError(m) {
			t.Errorf("looksLikeAuthError(%q) = false, want true", m)
		}
	}
	if looksLikeAuthError("usage limit exceeded, try again later") {
		t.Error("quota error misclassified as auth error")
	}
}

func TestParseModelSpec(t *testing.T) {
	spec, err := parseModelSpec(defaultModelSpec)
	if err != nil {
		t.Fatalf("default spec %q should parse: %v", defaultModelSpec, err)
	}
	if spec.Provider != "codex" || spec.Model != "gpt-5.6-terra" || spec.Thinking != "low" {
		t.Errorf("unexpected parse: %+v", spec)
	}

	bad := []string{
		"",
		"codex",
		"codex/gpt-5.6-terra",
		"codex/gpt-5.6-terra/low/extra",
		"codex//low",
		"/gpt-5.6-terra/low",
		"codex/gpt-5.6-terra/",
		"nope/gpt-5.6-terra/low",   // unknown provider
		"codex/gpt-5.6-terra/slow", // unknown thinking level
	}
	for _, s := range bad {
		if _, err := parseModelSpec(s); err == nil {
			t.Errorf("parseModelSpec(%q) should fail", s)
		}
	}
}

// useTempConfig points AICMD_CONFIG at a fresh path in a temp dir.
func useTempConfig(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "aicmd.toml")
	t.Setenv("AICMD_CONFIG", p)
	return p
}

func TestLoadConfigDefaults(t *testing.T) {
	useTempConfig(t) // file does not exist
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Model != defaultModelSpec {
		t.Errorf("default model = %q, want %q", cfg.Model, defaultModelSpec)
	}
	if cfg.Clipboard {
		t.Error("clipboard should default to off")
	}
	if len(cfg.set) != 0 {
		t.Errorf("no keys should be marked set, got %v", cfg.set)
	}
}

func TestConfigSetSaveLoadRoundTrip(t *testing.T) {
	p := useTempConfig(t)

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.setValue("model", "codex/gpt-5/medium"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.setValue("clipboard", "on"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.save(); err != nil {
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

	cfg2, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg2.Model != "codex/gpt-5/medium" || !cfg2.Clipboard {
		t.Errorf("reload mismatch: %+v", cfg2)
	}
}

func TestConfigSetRejectsBadValues(t *testing.T) {
	useTempConfig(t)
	cfg, _ := loadConfig()
	for _, kv := range [][2]string{
		{"model", "not-a-spec"},
		{"model", "codex/gpt-5/slow"},
		{"clipboard", "yes"},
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
	} {
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := loadConfig(); err == nil {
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
	cfg, err := loadConfig()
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

	if err := runConfig([]string{"set", "model", "codex/gpt-5/high"}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runConfig([]string{"get", "model"}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "codex/gpt-5/high" {
		t.Errorf("get model = %q", got)
	}

	out.Reset()
	if err := runConfig([]string{"list"}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	list := out.String()
	if !strings.Contains(list, "model = codex/gpt-5/high") {
		t.Errorf("list missing model:\n%s", list)
	}
	if !strings.Contains(list, "clipboard = off (default)") {
		t.Errorf("list missing clipboard default:\n%s", list)
	}

	if err := runConfig([]string{"get", "nope"}, &out, &errb); err == nil {
		t.Error("get with unknown key should fail")
	}
	if err := runConfig([]string{"frobnicate"}, &out, &errb); err == nil {
		t.Error("unknown subcommand should fail")
	}
}
