package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// Provider generates a shell command from a natural-language prompt.
//
// Honoring trace is part of the provider contract: when it is enabled,
// stream the provider/model log (prompt echo, reasoning, progress) through
// it, whatever the backend exposes.
type Provider interface {
	Command(ctx context.Context, prompt string, spec ModelSpec, trace *Trace) (string, error)
}

// Trace is the verbose sink a Provider streams its log through. Providers
// write raw lines; rendering decisions belong to the provider, not Trace,
// so output stays uniform across integrations. A nil *Trace means quiet;
// all methods are no-ops on it.
type Trace struct {
	w io.Writer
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
	fmt.Fprintln(t.w, line)
}

// ProviderInfo carries the per-provider facts shared code needs; everything
// else lives behind the Provider implementation. A new provider is one file
// defining its ProviderInfo and Provider, plus one registry entry.
type ProviderInfo struct {
	Name           string   // registry key, used as ModelSpec.Provider
	Bin            string   // default binary name on PATH
	BinEnvVar      string   // env override for tests, e.g. AICMD_AGY_BIN
	ThinkingLevels []string // valid `thinking` values in a ModelSpec
	AuthHint       string   // appended to auth-looking errors
	New            func() Provider
}

// providerRegistry lists every provider, in display order for error messages.
var providerRegistry = []ProviderInfo{codexInfo, agyInfo, claudeInfo}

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

// providerBin resolves a provider's binary, honoring its env override.
func providerBin(info ProviderInfo) string {
	if b := os.Getenv(info.BinEnvVar); b != "" {
		return b
	}
	return info.Bin
}

// authHint appends the provider's re-auth hint when msg smells like an
// authentication failure.
func authHint(info ProviderInfo, msg string) string {
	if looksLikeAuthError(msg) {
		msg += "\nhint: " + info.AuthHint
	}
	return msg
}

// ModelSpec is a provider/model/thinking triple, e.g. codex/gpt-5.6-terra/low.
// The thinking level is validated against the provider's own list — each
// backend accepts a different set.
type ModelSpec struct {
	Provider string
	Model    string
	Thinking string
}

func parseModelSpec(s string) (ModelSpec, error) {
	parts := strings.Split(s, "/")
	bad := fmt.Errorf("invalid model spec %q: want provider/model/thinking (e.g. %s)", s, defaultModelSpec)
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
	if !slices.Contains(info.ThinkingLevels, parts[2]) {
		return ModelSpec{}, fmt.Errorf("invalid thinking level %q for provider %s (want %s)",
			parts[2], info.Name, strings.Join(info.ThinkingLevels, "|"))
	}
	return ModelSpec{Provider: parts[0], Model: parts[1], Thinking: parts[2]}, nil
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

// cleanCommand extracts the command from a model's last message: first
// non-empty, non-fence line, stripped of stray backticks and quotes.
func cleanCommand(s string) string {
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.Contains(ln, "```") {
			continue
		}
		ln = strings.TrimPrefix(ln, "$ ")
		ln = strings.Trim(ln, "`")
		if len(ln) >= 2 {
			first, last := ln[0], ln[len(ln)-1]
			if first == last && (first == '"' || first == '\'') {
				ln = ln[1 : len(ln)-1]
			}
		}
		return strings.TrimSpace(ln)
	}
	return ""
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
