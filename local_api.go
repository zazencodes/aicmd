package main

const (
	ollamaDefaultBaseURL = "http://127.0.0.1:11434/v1/"
	llamaDefaultBaseURL  = "http://127.0.0.1:8080/v1/"
)

var ollamaInfo = ProviderInfo{
	Name:         "ollama",
	EffortLevels: []string{"none", "low", "medium", "high"},
	AuthHint:     "check OLLAMA_API_KEY if the server requires authentication",
	New: func() Provider {
		return &apiProvider{
			name:            "ollama",
			authHint:        "check OLLAMA_API_KEY if the server requires authentication",
			keyEnv:          "OLLAMA_API_KEY",
			keyOptional:     true,
			baseURL:         ollamaDefaultBaseURL,
			reasoningEffort: true,
			legacyMaxTokens: true,
		}
	},
}

var llamaInfo = ProviderInfo{
	Name:         "llama",
	EffortLevels: []string{"none"},
	AuthHint:     "check LLAMA_API_KEY if the server requires authentication",
	New: func() Provider {
		return &apiProvider{
			name:            "llama",
			authHint:        "check LLAMA_API_KEY if the server requires authentication",
			keyEnv:          "LLAMA_API_KEY",
			keyOptional:     true,
			baseURL:         llamaDefaultBaseURL,
			legacyMaxTokens: true,
		}
	},
}

func (p *apiProvider) configure(cfg Config) {
	switch p.name {
	case "ollama":
		if cfg.OllamaLocalURL != "" {
			p.baseURL = cfg.OllamaLocalURL
		}
	case "llama":
		if cfg.LlamaLocalURL != "" {
			p.baseURL = cfg.LlamaLocalURL
		}
	}
}
