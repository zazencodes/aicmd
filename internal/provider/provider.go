package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// DefaultModelSpec is used when neither the config file nor -m says otherwise.
const DefaultModelSpec = "openai-api/gpt-5.6-luna/none"

// Provider generates a shell command from a natural-language prompt.
//
// Honoring trace is part of the provider contract: when it is enabled,
// stream the provider/model log (prompt echo, reasoning, progress) through
// it, whatever the backend exposes.
type Provider interface {
	Command(ctx context.Context, prompt string, spec ModelSpec, trace *Trace) (string, error)
}

// Options carries the settings a provider may need from the user's config.
// It is passed in explicitly rather than read from the config package, which
// keeps the dependency one-way: config imports provider, never the reverse.
type Options struct {
	OllamaLocalURL string
	LlamaLocalURL  string
}

// ProviderInfo carries the per-provider facts shared code needs; everything
// else lives behind the Provider implementation. A new provider is one file
// defining its ProviderInfo and Provider, plus one registry entry.
type ProviderInfo struct {
	Name         string   // registry key, used as ModelSpec.Provider
	Bin          string   // binary name on PATH; empty for API providers
	EffortLevels []string // valid `effort` values in a ModelSpec
	AuthHint     string   // appended to auth-looking errors
	New          func(Options) Provider
}

// registry lists every provider, in display order for error messages.
// Registration is an explicit slice, not init()-based self-registration:
// startup stays free of package init work and the live set is greppable.
var registry = []ProviderInfo{
	codexInfo, agyInfo, claudeInfo,
	openAIAPIInfo, geminiAPIInfo, claudeAPIInfo,
	ollamaInfo, llamaInfo,
}

func findProvider(name string) *ProviderInfo {
	for i := range registry {
		if registry[i].Name == name {
			return &registry[i]
		}
	}
	return nil
}

// Names lists every registered provider, for error messages.
func Names() string {
	names := make([]string, len(registry))
	for i, p := range registry {
		names[i] = p.Name
	}
	return strings.Join(names, ", ")
}

// Get builds the named provider, applying any config-derived options.
func Get(name string, opts Options) (Provider, error) {
	info := findProvider(name)
	if info == nil {
		return nil, fmt.Errorf("unknown provider %q (available: %s)", name, Names())
	}
	return info.New(opts), nil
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

// ParseModelSpec validates a provider/model/effort string.
func ParseModelSpec(s string) (ModelSpec, error) {
	parts := strings.Split(s, "/")
	bad := fmt.Errorf("invalid model spec %q: want provider/model/effort (e.g. %s)", s, DefaultModelSpec)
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
		return ModelSpec{}, fmt.Errorf("unknown provider %q (available: %s)", parts[0], Names())
	}
	if !slices.Contains(info.EffortLevels, parts[2]) {
		return ModelSpec{}, fmt.Errorf("invalid effort level %q for provider %s (want %s)",
			parts[2], info.Name, strings.Join(info.EffortLevels, "|"))
	}
	return ModelSpec{Provider: parts[0], Model: parts[1], Effort: parts[2]}, nil
}
