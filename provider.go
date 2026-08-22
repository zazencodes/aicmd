package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Provider generates a shell command from a natural-language prompt.
//
// Honoring trace is part of the provider contract: when it is enabled,
// stream the provider/model log (prompt echo, reasoning, progress) through
// it, whatever the backend exposes.
type Provider interface {
	Command(ctx context.Context, prompt string, spec ModelSpec, trace *Trace) (string, error)
}

// Trace is the verbose sink a Provider streams its log through. A nil *Trace
// means quiet; all methods are no-ops on it.
type Trace struct {
	w  io.Writer
	mu sync.Mutex
}

// NewTrace returns a Trace writing to w, or nil when w is nil (quiet).
func NewTrace(w io.Writer) *Trace {
	if w == nil {
		return nil
	}
	return &Trace{w: w}
}

// Enabled reports whether verbose output is on; safe on a nil Trace.
func (t *Trace) Enabled() bool { return t != nil }

// Log writes one line of provider/model output.
func (t *Trace) Log(line string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	fmt.Fprintln(t.w, line)
}

// Section writes a visually distinct header followed by a blank line.
func (t *Trace) Section(name string) {
	if t == nil {
		return
	}
	const width = 64
	label := "── " + strings.ToUpper(name) + " "
	t.Log(label + strings.Repeat("─", max(0, width-len([]rune(label)))))
	t.Log("")
}

// tracePrompt makes stdin-only prompts visible before a provider's event
// stream. Codex echoes its own prompt, while agy and claude do not.
func tracePrompt(t *Trace, prompt string) {
	if !t.Enabled() {
		return
	}
	t.Section("user")
	for _, line := range strings.Split(strings.TrimRight(prompt, "\n"), "\n") {
		t.Log(line)
	}
	t.Log("")
}

// ProviderInfo carries the per-provider facts shared code needs; everything
// else lives behind the Provider implementation. A new provider is one file
// defining its ProviderInfo and Provider, plus one registry entry.
type ProviderInfo struct {
	Name         string   // registry key, used as ModelSpec.Provider
	Bin          string   // binary name on PATH; empty for API providers
	EffortLevels []string // valid `effort` values in a ModelSpec
	AuthHint     string   // appended to auth-looking errors
	New          func() Provider
}

// providerRegistry lists every provider, in display order for error messages.
var providerRegistry = []ProviderInfo{
	codexInfo, agyInfo, claudeInfo,
	openAIAPIInfo, geminiAPIInfo, claudeAPIInfo,
	ollamaInfo, llamaInfo,
}

func findProvider(name string) *ProviderInfo {
	for i := range providerRegistry {
		if providerRegistry[i].Name == name {
			return &providerRegistry[i]
		}
	}
	return nil
}

func providerNames() string {
	names := make([]string, len(providerRegistry))
	for i, p := range providerRegistry {
		names[i] = p.Name
	}
	return strings.Join(names, ", ")
}

func getProvider(name string) (Provider, error) {
	info := findProvider(name)
	if info == nil {
		return nil, fmt.Errorf("unknown provider %q (available: %s)", name, providerNames())
	}
	return info.New(), nil
}

// authHint appends the provider's re-auth hint when msg smells like an
// authentication failure.
func authHint(info ProviderInfo, msg string) string {
	if looksLikeAuthError(msg) {
		msg += "\nhint: " + info.AuthHint
	}
	return msg
}

// ModelSpec is a provider/model/effort triple, e.g. codex/gpt-5.6-terra/low.
// The effort level is validated against the provider's own list — each
// backend accepts a different set.
type ModelSpec struct {
	Provider string
	Model    string
	Effort   string
}

func parseModelSpec(s string) (ModelSpec, error) {
	parts := strings.Split(s, "/")
	bad := fmt.Errorf("invalid model spec %q: want provider/model/effort (e.g. %s)", s, defaultModelSpec)
	if len(parts) != 3 {
		return ModelSpec{}, bad
	}
	for _, p := range parts {
		if p == "" {
			return ModelSpec{}, bad
		}
	}
	info := findProvider(parts[0])
	if info == nil {
		return ModelSpec{}, fmt.Errorf("unknown provider %q (available: %s)", parts[0], providerNames())
	}
	if !slices.Contains(info.EffortLevels, parts[2]) {
		return ModelSpec{}, fmt.Errorf("invalid effort level %q for provider %s (want %s)",
			parts[2], info.Name, strings.Join(info.EffortLevels, "|"))
	}
	return ModelSpec{Provider: parts[0], Model: parts[1], Effort: parts[2]}, nil
}

// lineWriter splits a byte stream into lines and forwards each to fn;
// a trailing partial line is held until flush.
type lineWriter struct {
	fn  func(string)
	buf []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.fn(strings.TrimRight(string(w.buf[:i]), "\r"))
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.fn(string(w.buf))
		w.buf = nil
	}
}

// cleanCommand accepts exactly one non-empty output line, optionally wrapped
// in a Markdown fence. Ambiguous output is rejected instead of guessing which
// line the model intended as the command.
func cleanCommand(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", errors.New("provider returned invalid UTF-8")
	}
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) >= 2 && strings.HasPrefix(strings.TrimSpace(lines[0]), "```") && strings.TrimSpace(lines[len(lines)-1]) == "```" {
		lines = lines[1 : len(lines)-1]
	}
	var command string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if command != "" || strings.Contains(line, "```") {
			return "", errors.New("provider returned multiple lines instead of one command")
		}
		command = line
	}
	if command == "" {
		return "", errors.New("provider returned an empty command")
	}
	command = strings.TrimPrefix(command, "$ ")
	command = strings.Trim(command, "`")
	if len(command) >= 2 {
		first, last := command[0], command[len(command)-1]
		if first == last && (first == '"' || first == '\'') {
			command = command[1 : len(command)-1]
		}
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return "", errors.New("provider returned an empty command")
	}
	for _, r := range command {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("provider returned unsafe control character %U", r)
		}
	}
	return command, nil
}

func looksLikeAuthError(msg string) bool {
	m := strings.ToLower(msg)
	for _, kw := range []string{"401", "unauthorized", "authentication", "not logged in", "login"} {
		if strings.Contains(m, kw) {
			return true
		}
	}
	return false
}
