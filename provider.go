package main

import (
	"context"
	"fmt"
	"io"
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

var providers = map[string]func() Provider{
	"codex": func() Provider { return &Codex{} },
}

func getProvider(name string) (Provider, error) {
	f, ok := providers[name]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q (available: codex)", name)
	}
	return f(), nil
}

// ModelSpec is a provider/model/thinking triple, e.g. codex/gpt-5.6-terra/low.
type ModelSpec struct {
	Provider string
	Model    string
	Thinking string
}

// Reasoning-effort values accepted by current codex models (verified
// against gpt-5.6-terra and gpt-5.6-luna). aicmd passes the string
// through; the API enforces per-model support.
var thinkingLevels = []string{"none", "low", "medium", "high", "xhigh", "max"}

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
	if _, ok := providers[parts[0]]; !ok {
		return ModelSpec{}, fmt.Errorf("unknown provider %q (available: codex)", parts[0])
	}
	if !slices.Contains(thinkingLevels, parts[2]) {
		return ModelSpec{}, fmt.Errorf("invalid thinking level %q (want %s)", parts[2], strings.Join(thinkingLevels, "|"))
	}
	return ModelSpec{Provider: parts[0], Model: parts[1], Thinking: parts[2]}, nil
}
