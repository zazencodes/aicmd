package main

import (
	"context"
	"fmt"
)

// Provider generates a shell command from a natural-language prompt.
type Provider interface {
	Command(ctx context.Context, prompt string, opts Options) (string, error)
}

// Options carries CLI flags through to providers.
type Options struct {
	Model string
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
