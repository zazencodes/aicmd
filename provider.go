package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Provider generates a shell command from a natural-language prompt.
type Provider interface {
	Command(ctx context.Context, prompt string, spec ModelSpec) (string, error)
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
