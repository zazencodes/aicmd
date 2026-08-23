package provider

const geminiOpenAIBaseURL = "https://generativelanguage.googleapis.com/v1beta/openai/"

var geminiAPIInfo = ProviderInfo{
	Name:         "gemini-api",
	EffortLevels: []string{"low", "medium", "high"},
	AuthHint:     apiAuthHint("GEMINI_API_KEY"),
	New: func(Options) Provider {
		return &apiProvider{
			name:            "gemini-api",
			authHint:        apiAuthHint("GEMINI_API_KEY"),
			keyEnv:          "GEMINI_API_KEY",
			baseURL:         geminiOpenAIBaseURL,
			reasoningEffort: true,
			geminiThinking:  true,
		}
	},
}
