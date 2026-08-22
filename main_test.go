package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	// Tests opt in with fake keys only after redirecting the provider to a
	// loopback httptest server. Never let ambient credentials authorize a
	// billable request if a test forgets that setup.
	for _, key := range []string{"OPENAI_API_KEY", "GEMINI_API_KEY", "ANTHROPIC_API_KEY", "OLLAMA_API_KEY", "LLAMA_API_KEY"} {
		_ = os.Unsetenv(key)
	}
	os.Exit(m.Run())
}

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
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"plain", "ls -la", "ls -la", false},
		{"trailing newline", "ls -la\n", "ls -la", false},
		{"surrounding blank lines", "\n\n  ls -la  \n\n", "ls -la", false},
		{"fenced block", "```sh\nls -la\n```\n", "ls -la", false},
		{"fenced no language", "```\nfind . -name '*.js'\n```", "find . -name '*.js'", false},
		{"inline backticks", "`ls -la`", "ls -la", false},
		{"double quoted", "\"ls -la\"", "ls -la", false},
		{"single quoted", "'ls -la'", "ls -la", false},
		{"inner quotes preserved", "find . -name '*.js'", "find . -name '*.js'", false},
		{"dollar prompt stripped", "$ ls -la", "ls -la", false},
		{"explanation before command", "Sure! Here you go:\nls -la", "", true},
		{"fence glued to prose", "Sure! ```sh\nfind . -type f\n```", "", true},
		{"embedded carriage return", "echo safe\rrm -rf /", "", true},
		{"escape sequence", "echo safe\x1b[2J", "", true},
		{"tab", "echo\tunsafe", "", true},
		{"invalid UTF-8", string([]byte{0xff}), "", true},
		{"empty", "", "", true},
		{"only fences", "```\n```", "", true},
		{"whitespace only", "  \n\t\n", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := cleanCommand(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("cleanCommand(%q) error = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
			if got != tc.want {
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

func TestTrace(t *testing.T) {
	// nil trace is quiet and safe to call.
	var nilTrace *Trace
	nilTrace.Log("x")
	if nilTrace.Enabled() {
		t.Error("nil trace should not be enabled")
	}
	if NewTrace(nil) != nil {
		t.Error("NewTrace(nil) should return nil")
	}

	var b strings.Builder
	tr := NewTrace(&b)
	tr.Log("line one")
	tr.Log("line two")
	tr.Section("user")
	if got, want := b.String(), "line one\nline two\n── USER "+strings.Repeat("─", 56)+"\n\n"; got != want {
		t.Errorf("trace output = %q, want %q", got, want)
	}
}

func TestLineWriter(t *testing.T) {
	var lines []string
	w := &lineWriter{fn: func(s string) { lines = append(lines, s) }}
	w.Write([]byte("one\ntw"))
	w.Write([]byte("o\r\nthree"))
	w.flush()
	want := []string{"one", "two", "three"}
	if !slices.Equal(lines, want) {
		t.Errorf("lines = %v, want %v", lines, want)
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
	if spec.Provider != "openai-api" || spec.Model != "gpt-5.6-luna" || spec.Effort != "none" {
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
		"codex/gpt-5.6-terra/slow", // unknown effort level
	}
	for _, s := range bad {
		if _, err := parseModelSpec(s); err == nil {
			t.Errorf("parseModelSpec(%q) should fail", s)
		}
	}
}

func TestParseModelSpecPerProviderEffort(t *testing.T) {
	good := []string{
		"agy/gemini-3.7-flash/low",
		"agy/gemini-3.7-flash/high",
		"claude/haiku/low",
		"claude/haiku/max",
		"openai-api/gpt-5.6/none",
		"openai-api/gpt-5.6/max",
		"openai-api/gpt-5.6-terra/low",
		"openai-api/gpt-5.6-luna/medium",
		"gemini-api/gemini-3.7-flash/low",
		"claude-api/claude-sonnet-4-6/xhigh",
		"ollama/qwen3-coder:30b/none",
		"ollama/qwen3-coder:30b/high",
		"llama/local/none",
	}
	for _, s := range good {
		if _, err := parseModelSpec(s); err != nil {
			t.Errorf("parseModelSpec(%q) should parse: %v", s, err)
		}
	}

	// Effort levels are provider-specific: agy and Claude have no "none",
	// and Gemini tops out at "high".
	bad := []string{
		"agy/gemini-3.7-flash/none",
		"agy/gemini-3.7-flash/xhigh",
		"claude/haiku/none",
		"openai-api/gpt-5.6/minimal",
		"gemini-api/gemini-3.7-flash/none",
		"gemini-api/gemini-3.7-flash/minimal",
		"gemini-api/gemini-3.7-flash/xhigh",
		"claude-api/claude-sonnet-4-6/none",
		"ollama/qwen3-coder:30b/xhigh",
		"llama/local/low",
	}
	for _, s := range bad {
		if _, err := parseModelSpec(s); err == nil {
			t.Errorf("parseModelSpec(%q) should fail", s)
		}
	}
}

func TestAPIProviders(t *testing.T) {
	tests := []struct {
		name       string
		info       ProviderInfo
		keyEnv     string
		spec       ModelSpec
		wantEffort string
		wantClaude bool
	}{
		{"openai", openAIAPIInfo, "OPENAI_API_KEY", ModelSpec{"openai-api", "gpt-5.6", "low"}, "low", false},
		{"gemini", geminiAPIInfo, "GEMINI_API_KEY", ModelSpec{"gemini-api", "gemini-3.7-flash", "medium"}, "medium", false},
		{"claude", claudeAPIInfo, "ANTHROPIC_API_KEY", ModelSpec{"claude-api", "claude-sonnet-4-6", "high"}, "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			const key = "test-secret-key"
			t.Setenv(tc.keyEnv, key)
			var body map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				wantPath := "/chat/completions"
				if tc.name == "openai" {
					wantPath = "/responses"
				} else if tc.name == "claude" {
					wantPath = "/messages"
				}
				if r.URL.Path != wantPath {
					t.Errorf("path = %q, want %s", r.URL.Path, wantPath)
				}
				if tc.name == "claude" {
					if got := r.Header.Get("x-api-key"); got != key {
						t.Errorf("x-api-key = %q", got)
					}
				} else if got := r.Header.Get("Authorization"); got != "Bearer "+key {
					t.Errorf("Authorization = %q", got)
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				if tc.name == "openai" {
					io.WriteString(w, "event: response.reasoning_summary_text.delta\ndata: {\"type\":\"response.reasoning_summary_text.delta\",\"item_id\":\"r1\",\"output_index\":0,\"summary_index\":0,\"delta\":\"inspect files\",\"sequence_number\":1}\n\n")
					io.WriteString(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"item_id\":\"m1\",\"output_index\":0,\"content_index\":0,\"delta\":\"ls \",\"sequence_number\":2}\n\n")
					io.WriteString(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"item_id\":\"m1\",\"output_index\":0,\"content_index\":0,\"delta\":\"-la\",\"sequence_number\":3}\n\n")
				} else if tc.name == "gemini" {
					io.WriteString(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"test\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"<thought>inspect files</thought>ls \"},\"finish_reason\":\"\"}]}\n\n")
					io.WriteString(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"test\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"-la\"},\"finish_reason\":\"stop\"}]}\n\n")
					io.WriteString(w, "data: [DONE]\n\n")
				} else {
					io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"inspect files\"}}\n\n")
					io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"ls \"}}\n\n")
					io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"-la\"}}\n\n")
				}
				if tc.name == "openai" {
					io.WriteString(w, "data: [DONE]\n\n")
				}
			}))
			defer server.Close()

			p := tc.info.New().(*apiProvider)
			p.baseURL = server.URL + "/"
			var trace strings.Builder
			got, err := p.Command(t.Context(), "make a listing", tc.spec, NewTrace(&trace))
			if err != nil {
				t.Fatal(err)
			}
			if got != "ls -la" {
				t.Errorf("command = %q", got)
			}
			maxTokens := body["max_completion_tokens"]
			if tc.name == "openai" {
				maxTokens = body["max_output_tokens"]
			} else if tc.name == "claude" {
				maxTokens = body["max_tokens"]
			}
			if body["model"] != tc.spec.Model || maxTokens != float64(apiMaxCompletionTokens) {
				t.Errorf("request body = %#v", body)
			}
			if tc.name == "openai" {
				if body["input"] != "make a listing" {
					t.Errorf("input = %#v", body["input"])
				}
				reasoning, _ := body["reasoning"].(map[string]any)
				if reasoning["effort"] != tc.wantEffort || reasoning["summary"] != "auto" {
					t.Errorf("reasoning = %#v", reasoning)
				}
			} else {
				messages, _ := body["messages"].([]any)
				if len(messages) != 1 || messages[0].(map[string]any)["content"] != "make a listing" {
					t.Errorf("messages = %#v", messages)
				}
			}
			if tc.name == "gemini" {
				extra, _ := body["extra_body"].(map[string]any)
				google, _ := extra["google"].(map[string]any)
				thinking, _ := google["thinking_config"].(map[string]any)
				if thinking["thinking_level"] != tc.wantEffort || thinking["include_thoughts"] != true {
					t.Errorf("thinking_config = %#v", thinking)
				}
			}
			if tc.name != "openai" && tc.name != "gemini" && tc.wantEffort != "" && body["reasoning_effort"] != tc.wantEffort {
				t.Errorf("reasoning_effort = %#v, want %q", body["reasoning_effort"], tc.wantEffort)
			}
			if tc.wantEffort == "" || tc.name == "gemini" {
				if _, ok := body["reasoning_effort"]; ok {
					t.Errorf("unexpected reasoning_effort in request: %#v", body)
				}
			}
			if tc.wantClaude {
				out, _ := body["output_config"].(map[string]any)
				if out["effort"] != tc.spec.Effort {
					t.Errorf("output_config = %#v", out)
				}
				thinking, _ := body["thinking"].(map[string]any)
				if thinking["type"] != "adaptive" || thinking["display"] != "summarized" {
					t.Errorf("thinking = %#v", thinking)
				}
			}
			wants := []string{"make a listing", "── ASSISTANT ", "ls -la"}
			if tc.name == "openai" || tc.name == "gemini" || tc.name == "claude" {
				wants = append(wants, "── REASONING ", "inspect files")
			}
			for _, want := range wants {
				if !strings.Contains(trace.String(), want) {
					t.Errorf("trace missing %q: %s", want, trace.String())
				}
			}
		})
	}
}

func TestAPIThinkingHelpers(t *testing.T) {
	thoughts, answer := splitGeminiThoughts("<thought>inspect\nfiles</thought>ls -la")
	if thoughts != "inspect\nfiles" || answer != "ls -la" {
		t.Fatalf("splitGeminiThoughts = %q, %q", thoughts, answer)
	}
	for _, tc := range []struct {
		effort string
		want   int
	}{{"low", 1024}, {"medium", 2048}, {"high", 3072}, {"max", 3584}} {
		if got := anthropicThinkingBudget(tc.effort); got != tc.want {
			t.Errorf("anthropicThinkingBudget(%q) = %d, want %d", tc.effort, got, tc.want)
		}
	}
}

func TestAPIProviderErrors(t *testing.T) {
	p := openAIAPIInfo.New().(*apiProvider)
	t.Setenv("OPENAI_API_KEY", "")
	if _, err := p.Command(t.Context(), "p", ModelSpec{}, nil); err == nil || !strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Fatalf("missing key error = %v", err)
	}

	const key = "must-not-leak"
	t.Setenv("OPENAI_API_KEY", key)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprintf(w, `{"error":{"message":"bad key %s","type":"authentication_error"}}`, key)
	}))
	defer server.Close()
	p.baseURL = server.URL + "/"
	_, err := p.Command(t.Context(), "p", ModelSpec{Model: "m", Effort: "low"}, nil)
	if err == nil || strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), openAIAPIInfo.AuthHint) {
		t.Fatalf("auth error = %v", err)
	}
}

func TestLocalAPIProviders(t *testing.T) {
	tests := []struct {
		name       string
		info       ProviderInfo
		keyEnv     string
		spec       ModelSpec
		wantEffort string
	}{
		{"ollama", ollamaInfo, "OLLAMA_API_KEY", ModelSpec{"ollama", "qwen3-coder:30b", "medium"}, "medium"},
		{"llama", llamaInfo, "LLAMA_API_KEY", ModelSpec{"llama", "local", "none"}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var body map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/chat/completions" {
					t.Errorf("path = %q", r.URL.Path)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer aicmd-local" {
					t.Errorf("Authorization = %q", got)
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"test\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"ls -la\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
			}))
			defer server.Close()

			p := tc.info.New().(*apiProvider)
			cfg := Config{}
			if tc.name == "ollama" {
				cfg.OllamaLocalURL = server.URL + "/v1/"
			} else {
				cfg.LlamaLocalURL = server.URL + "/v1/"
			}
			p.configure(cfg)
			got, err := p.Command(t.Context(), "list files", tc.spec, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got != "ls -la" || body["model"] != tc.spec.Model {
				t.Errorf("command = %q, body = %#v", got, body)
			}
			if body["max_tokens"] != float64(apiMaxCompletionTokens) {
				t.Errorf("max_tokens = %#v", body["max_tokens"])
			}
			if _, ok := body["max_completion_tokens"]; ok {
				t.Errorf("unexpected max_completion_tokens: %#v", body)
			}
			if effort, ok := body["reasoning_effort"]; ok != (tc.wantEffort != "") || (ok && effort != tc.wantEffort) {
				t.Errorf("reasoning_effort = %#v, want %q", effort, tc.wantEffort)
			}

			t.Setenv(tc.keyEnv, "provider-secret")
			p.baseURL = server.URL + "/v1/"
			server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Authorization"); got != "Bearer provider-secret" {
					t.Errorf("Authorization = %q", got)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"pwd\"}}]}\n\ndata: [DONE]\n\n")
			})
			if _, err := p.Command(t.Context(), "where", tc.spec, nil); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAPIProviderCancellation(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "key")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(100 * time.Millisecond):
		}
	}))
	defer server.Close()
	p := openAIAPIInfo.New().(*apiProvider)
	p.baseURL = server.URL + "/"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := p.Command(ctx, "p", ModelSpec{Model: "m", Effort: "low"}, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want deadline exceeded", err)
	}
}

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
	for key, want := range map[string]string{
		"ollama.local_url": ollamaDefaultBaseURL,
		"llama.local_url":  llamaDefaultBaseURL,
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
	if err := cfg.setValue("ollama.local_url", "http://ollama.test:11434/v1/"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.setValue("llama.local_url", "https://llama.test/v1/"); err != nil {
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
	if !strings.Contains(text, "[ollama]\nlocal_url = \"http://ollama.test:11434/v1/\"") ||
		!strings.Contains(text, "[llama]\nlocal_url = \"https://llama.test/v1/\"") {
		t.Errorf("saved file missing provider tables:\n%s", text)
	}

	cfg2, err := loadConfig()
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
	cfg, _ := loadConfig()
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

// writeFakeCodex installs a fake codex CLI: it logs its argv to the file
// named by AICMD_FAKE_ARGS, drains the stdin prompt, emits a fake thinking
// line on stderr, and writes a canned command to the -o file.
func writeFakeCodex(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AICMD_FAKE_ARGS", filepath.Join(dir, "args"))
	script := `#!/bin/sh
printf '%s\n' "$@" > "$AICMD_FAKE_ARGS"
out=
while [ $# -gt 0 ]; do
  if [ "$1" = "-o" ]; then out=$2; shift 2; continue; fi
  shift
done
cat > /dev/null
echo "fake thinking line" >&2
printf 'ls -la\n' > "$out"
`
	bin := filepath.Join(dir, "codex")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestRunVerbose(t *testing.T) {
	const testModel = "codex/gpt-5.6-terra/none"
	cases := []struct {
		name    string
		argv    []string
		verbose bool
	}{
		{"quiet", []string{"-m", testModel, "list", "files"}, false},
		{"verbose short", []string{"-x", "-m", testModel, "list", "files"}, true},
		{"verbose long", []string{"--verbose", "--model", testModel, "list", "files"}, true},
		{"verbose after prompt", []string{"list", "files", "--verbose", "-m", testModel}, true},
		{"verbose model override", []string{"-x", "-m", "codex/gpt-5/high", "list", "files"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			useTempConfig(t)
			writeFakeCodex(t)
			devnull, err := os.Open(os.DevNull)
			if err != nil {
				t.Fatal(err)
			}
			defer devnull.Close()

			var out, errb strings.Builder
			if err := run(tc.argv, devnull, &out, &errb); err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSpace(out.String()); got != "ls -la" {
				t.Errorf("stdout = %q, want %q", got, "ls -la")
			}

			args, err := os.ReadFile(os.Getenv("AICMD_FAKE_ARGS"))
			if err != nil {
				t.Fatal(err)
			}
			if has := strings.Contains(string(args), "model_reasoning_summary"); has != tc.verbose {
				t.Errorf("reasoning summary flag present=%v, verbose=%v\nargv:\n%s", has, tc.verbose, args)
			}

			stderr := errb.String()
			if tc.verbose {
				wantModel := testModel
				if tc.name == "verbose model override" {
					wantModel = "codex/gpt-5/high"
				}
				header := "── CONFIGURATION " + strings.Repeat("─", 47) + "\n\nmodel     " + wantModel + "\nclipboard false\n"
				if !strings.HasPrefix(stderr, header) {
					t.Errorf("verbose stderr missing configuration header %q:\n%s", header, stderr)
				}
				if want := "fake thinking line"; !strings.Contains(stderr, want) {
					t.Errorf("verbose stderr missing %q:\n%s", want, stderr)
				}
			} else if stderr != "" {
				t.Errorf("quiet stderr should be empty, got:\n%s", stderr)
			}
		})
	}
}

func TestRunFlags(t *testing.T) {
	t.Run("version aliases", func(t *testing.T) {
		for _, arg := range []string{"-v", "--version"} {
			var out, errb strings.Builder
			if err := run([]string{arg}, os.Stdin, &out, &errb); err != nil {
				t.Fatalf("run(%q): %v", arg, err)
			}
			if got, want := out.String(), "aicmd "+version+"\n"; got != want {
				t.Errorf("run(%q) output = %q, want %q", arg, got, want)
			}
		}
	})

	t.Run("model aliases", func(t *testing.T) {
		for _, arg := range []string{"-m", "--model"} {
			t.Run(arg, func(t *testing.T) {
				useTempConfig(t)
				writeFakeCodex(t)
				devnull, err := os.Open(os.DevNull)
				if err != nil {
					t.Fatal(err)
				}
				defer devnull.Close()

				var out, errb strings.Builder
				if err := run([]string{arg, "codex/gpt-5/medium", "list", "files"}, devnull, &out, &errb); err != nil {
					t.Fatal(err)
				}
				argv, err := os.ReadFile(os.Getenv("AICMD_FAKE_ARGS"))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(argv), "gpt-5") {
					t.Errorf("provider argv missing model override:\n%s", argv)
				}
			})
		}
	})

	t.Run("help uses stdout", func(t *testing.T) {
		var out, errb strings.Builder
		if err := run([]string{"--help"}, os.Stdin, &out, &errb); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "Usage:") {
			t.Errorf("help output missing usage:\n%s", out.String())
		}
		if errb.String() != "" {
			t.Errorf("help wrote to stderr:\n%s", errb.String())
		}
		for _, invalid := range []string{"  -model", "  -verbose", "  -version"} {
			if strings.Contains(out.String(), invalid) {
				t.Errorf("help advertises invalid flag form %q:\n%s", invalid, out.String())
			}
		}
	})

	t.Run("empty pipeline is an error", func(t *testing.T) {
		devnull, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatal(err)
		}
		defer devnull.Close()

		var out, errb strings.Builder
		if err := run(nil, devnull, &out, &errb); err == nil || !strings.Contains(err.Error(), "no prompt") {
			t.Fatalf("empty pipeline error = %v, want no prompt", err)
		}
	})
}

func TestIntersperseFlags(t *testing.T) {
	got, err := intersperseFlags([]string{"list", "files", "--model", "codex/gpt-5/low", "--verbose"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--model", "codex/gpt-5/low", "--verbose", "list", "files"}
	if !slices.Equal(got, want) {
		t.Errorf("intersperseFlags() = %q, want %q", got, want)
	}

	got, err = intersperseFlags([]string{"show", "--", "--version"})
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"show", "--version"}
	if !slices.Equal(got, want) {
		t.Errorf("intersperseFlags() with separator = %q, want %q", got, want)
	}
}

func TestCheckFlagDashes(t *testing.T) {
	for _, argv := range [][]string{{"-version"}, {"-verbose"}, {"-model", "x"}, {"--v"}, {"--m", "x"}, {"--x"}} {
		if err := checkFlagDashes(argv); err == nil {
			t.Errorf("checkFlagDashes(%q) should fail", argv)
		}
	}
	for _, argv := range [][]string{{"-v"}, {"--version"}, {"-x"}, {"--verbose"}, {"-m", "x"}, {"--model", "x"}} {
		if err := checkFlagDashes(argv); err != nil {
			t.Errorf("checkFlagDashes(%q): %v", argv, err)
		}
	}
}

// writeFakeAgy installs a fake agy CLI: it logs its argv to AICMD_FAKE_ARGS,
// saves stdin to AICMD_FAKE_STDIN, and emits stream-json selected by
// AICMD_FAKE_MODE ("success", "error", "rawerror").
func writeFakeAgy(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AICMD_FAKE_ARGS", filepath.Join(dir, "args"))
	t.Setenv("AICMD_FAKE_STDIN", filepath.Join(dir, "stdin"))
	script := `#!/bin/sh
printf '%s\n' "$@" > "$AICMD_FAKE_ARGS"
cat > "$AICMD_FAKE_STDIN"
case "$AICMD_FAKE_MODE" in
error)
  printf '%s\n' '{"event":"result","result":{"status":"ERROR","error":"boom: model exploded"}}'
  ;;
rawerror)
  echo 'Error: invalid model selection (--model "nope")'
  ;;
*)
	printf '%s\n' '{"event":"init","init":{"model":"fake-agy"}}'
  printf '%s\n' '{"event":"step_update","step_update":{"step_type":"agent_response","state":"DONE","text_delta":"fake agy thinking\n"}}'
  printf '%s\n' '{"event":"result","result":{"status":"SUCCESS","response":"ls -la\n","usage":{"total_tokens":42}}}'
  ;;
esac
`
	bin := filepath.Join(dir, "agy")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestAgyCommand(t *testing.T) {
	writeFakeAgy(t)
	t.Setenv("AICMD_FAKE_MODE", "success")
	const prompt = "secret prompt that must not leak into argv"

	var traceBuf strings.Builder
	tr := NewTrace(&traceBuf)
	spec := ModelSpec{Provider: "agy", Model: "gemini-3.7-flash", Effort: "high"}
	got, err := (&Agy{}).Command(t.Context(), prompt, spec, tr)
	if err != nil {
		t.Fatal(err)
	}
	if got != "ls -la" {
		t.Errorf("command = %q, want %q", got, "ls -la")
	}

	argv, _ := os.ReadFile(os.Getenv("AICMD_FAKE_ARGS"))
	// One arg per line; the final newline leaves a trailing empty element.
	// The empty value of -p survives as its own empty line.
	args := strings.Split(string(argv), "\n")
	args = args[:len(args)-1]
	// Flag-order trap guard: -p must be last, with an empty value, and all
	// flags before it.
	if n := len(args); n < 2 || args[n-2] != "-p" || args[n-1] != "" {
		t.Errorf("argv must end with -p '', got %v", args)
	}
	for _, want := range []string{"--input-format", "stream-json", "--model", "gemini-3.7-flash-high", "--effort", "high"} {
		if !slices.Contains(args, want) {
			t.Errorf("argv missing %q: %v", want, args)
		}
	}
	if strings.Contains(string(argv), prompt) {
		t.Errorf("prompt leaked into argv:\n%s", argv)
	}

	stdin, _ := os.ReadFile(os.Getenv("AICMD_FAKE_STDIN"))
	if !strings.Contains(string(stdin), `"event":"user"`) || !strings.Contains(string(stdin), prompt) {
		t.Errorf("stdin missing NDJSON prompt envelope:\n%s", stdin)
	}

	trace := traceBuf.String()
	for _, want := range []string{prompt, `"event":"init"`, "fake agy thinking", `"total_tokens":42`} {
		if !strings.Contains(trace, want) {
			t.Errorf("trace missing %q:\n%s", want, trace)
		}
	}
}

func TestAgyErrors(t *testing.T) {
	// agy exits 0 on real errors, so both of these must surface as errors
	// despite the clean exit code.
	for _, mode := range []string{"error", "rawerror"} {
		t.Run(mode, func(t *testing.T) {
			writeFakeAgy(t)
			t.Setenv("AICMD_FAKE_MODE", mode)
			spec := ModelSpec{Provider: "agy", Model: "m", Effort: "low"}
			_, err := (&Agy{}).Command(t.Context(), "p", spec, nil)
			if err == nil {
				t.Fatal("expected an error")
			}
			want := map[string]string{"error": "boom: model exploded", "rawerror": "invalid model selection"}[mode]
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %q, want it to contain %q", err, want)
			}
		})
	}
}

// writeFakeClaude installs a fake claude CLI: it logs its argv to
// AICMD_FAKE_ARGS, saves stdin to AICMD_FAKE_STDIN, and emits stream-json
// selected by AICMD_FAKE_MODE ("success", "error", "crash").
func writeFakeClaude(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AICMD_FAKE_ARGS", filepath.Join(dir, "args"))
	t.Setenv("AICMD_FAKE_STDIN", filepath.Join(dir, "stdin"))
	t.Setenv("AICMD_FAKE_KEYENV", filepath.Join(dir, "keyenv"))
	script := `#!/bin/sh
printf '%s\n' "$@" > "$AICMD_FAKE_ARGS"
if [ -n "$ANTHROPIC_API_KEY" ]; then echo present; else echo absent; fi > "$AICMD_FAKE_KEYENV"
cat > "$AICMD_FAKE_STDIN"
case "$AICMD_FAKE_MODE" in
error)
  printf '%s\n' '{"type":"result","result":"Credit balance is too low","is_error":true}'
  exit 1
  ;;
crash)
  echo 'some unexpected failure' >&2
  exit 1
  ;;
*)
	printf '%s\n' '{"type":"system","subtype":"init","model":"fake-claude"}'
  printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"fake claude thinking"},{"type":"text","text":"ls -la"}]}}'
  printf '%s\n' '{"type":"result","result":"ls -la","is_error":false}'
  ;;
esac
`
	bin := filepath.Join(dir, "claude")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestClaudeCommand(t *testing.T) {
	writeFakeClaude(t)
	t.Setenv("AICMD_FAKE_MODE", "success")
	const prompt = "secret prompt that must not leak into argv"

	var traceBuf strings.Builder
	tr := NewTrace(&traceBuf)
	spec := ModelSpec{Provider: "claude", Model: "haiku", Effort: "high"}
	got, err := (&Claude{}).Command(t.Context(), prompt, spec, tr)
	if err != nil {
		t.Fatal(err)
	}
	if got != "ls -la" {
		t.Errorf("command = %q, want %q", got, "ls -la")
	}

	argv, _ := os.ReadFile(os.Getenv("AICMD_FAKE_ARGS"))
	args := strings.Split(strings.TrimSpace(string(argv)), "\n")
	for _, want := range []string{"-p", "--output-format", "stream-json", "--verbose", "--model", "haiku", "--effort", "high"} {
		if !slices.Contains(args, want) {
			t.Errorf("argv missing %q: %v", want, args)
		}
	}
	if strings.Contains(string(argv), prompt) {
		t.Errorf("prompt leaked into argv:\n%s", argv)
	}

	stdin, _ := os.ReadFile(os.Getenv("AICMD_FAKE_STDIN"))
	if strings.TrimSpace(string(stdin)) != prompt {
		t.Errorf("stdin = %q, want verbatim prompt %q", stdin, prompt)
	}

	trace := traceBuf.String()
	for _, want := range []string{prompt, `"type":"system"`, "fake claude thinking", `"type":"result"`} {
		if !strings.Contains(trace, want) {
			t.Errorf("trace missing %q:\n%s", want, trace)
		}
	}
}

func TestClaudeStripsAnthropicAPIKey(t *testing.T) {
	writeFakeClaude(t)
	t.Setenv("AICMD_FAKE_MODE", "success")
	t.Setenv("ANTHROPIC_API_KEY", "sk-dead-key")

	spec := ModelSpec{Provider: "claude", Model: "haiku", Effort: "low"}
	if _, err := (&Claude{}).Command(t.Context(), "p", spec, nil); err != nil {
		t.Fatal(err)
	}
	keyenv, _ := os.ReadFile(os.Getenv("AICMD_FAKE_KEYENV"))
	if got := strings.TrimSpace(string(keyenv)); got != "absent" {
		t.Errorf("ANTHROPIC_API_KEY visible to claude child: %q", got)
	}
}

func TestClaudeErrors(t *testing.T) {
	for _, tc := range []struct {
		mode string
		want string
	}{
		{"error", "Credit balance is too low"}, // is_error result event
		{"crash", "some unexpected failure"},   // no result, stderr on exit 1
	} {
		t.Run(tc.mode, func(t *testing.T) {
			writeFakeClaude(t)
			t.Setenv("AICMD_FAKE_MODE", tc.mode)
			spec := ModelSpec{Provider: "claude", Model: "haiku", Effort: "low"}
			_, err := (&Claude{}).Command(t.Context(), "p", spec, nil)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to contain %q", err, tc.want)
			}
		})
	}
}
