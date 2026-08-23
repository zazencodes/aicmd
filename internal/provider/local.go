package provider

const (
	OllamaDefaultBaseURL = "http://127.0.0.1:11434/v1/"
	LlamaDefaultBaseURL  = "http://127.0.0.1:8080/v1/"
)

// Local providers are the only ones that read user config: the endpoint is
// taken from Options at construction time, so there is no post-hoc
// configure() hook and no switch on the provider's own name.
var ollamaInfo = ProviderInfo{
	Name:         "ollama",
	EffortLevels: []string{"none", "low", "medium", "high"},
	AuthHint:     "check OLLAMA_API_KEY if the server requires authentication",
	New: func(opts Options) Provider {
		baseURL := OllamaDefaultBaseURL
		if opts.OllamaLocalURL != "" {
			baseURL = opts.OllamaLocalURL
		}
		return &apiProvider{
			name:            "ollama",
			authHint:        "check OLLAMA_API_KEY if the server requires authentication",
			keyEnv:          "OLLAMA_API_KEY",
			keyOptional:     true,
			baseURL:         baseURL,
			reasoningEffort: true,
			legacyMaxTokens: true,
		}
	},
}

var llamaInfo = ProviderInfo{
	Name:         "llama",
	EffortLevels: []string{"none"},
	AuthHint:     "check LLAMA_API_KEY if the server requires authentication",
	New: func(opts Options) Provider {
		baseURL := LlamaDefaultBaseURL
		if opts.LlamaLocalURL != "" {
			baseURL = opts.LlamaLocalURL
		}
		return &apiProvider{
			name:            "llama",
			authHint:        "check LLAMA_API_KEY if the server requires authentication",
			keyEnv:          "LLAMA_API_KEY",
			keyOptional:     true,
			baseURL:         baseURL,
			legacyMaxTokens: true,
		}
	},
}
