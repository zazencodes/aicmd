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
// Honoring trace is part of the provider contract: report the exact prompt
// sent to the model, then stream whatever reasoning the backend exposes.
type Provider interface {
	Command(ctx context.Context, prompt string, spec ModelSpec, trace *Trace) (string, error)
}

// Trace receives verbose output from a Provider and renders it in uniform
// labeled sections, so output looks the same no matter which provider
// produced it. A nil *Trace means quiet; all methods are no-ops on it.
type Trace struct {
	w        io.Writer
	prompted bool
	thought  bool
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

// Prompt reports the exact prompt sent to the model.
func (t *Trace) Prompt(text string) {
	if t == nil {
		return
	}
	if !t.prompted {
		fmt.Fprintln(t.w, "── prompt ──")
		t.prompted = true
	}
	fmt.Fprintln(t.w, text)
}

// Thinking reports one line of model reasoning or provider progress.
func (t *Trace) Thinking(line string) {
	if t == nil {
		return
	}
	if !t.thought {
		fmt.Fprintln(t.w, "── thinking ──")
		t.thought = true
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

var thinkingLevels = []string{"minimal", "low", "medium", "high"}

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
