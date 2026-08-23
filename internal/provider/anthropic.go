package provider

const claudeOpenAIBaseURL = "https://api.anthropic.com/v1/"

var claudeAPIInfo = ProviderInfo{
	Name:         "claude-api",
	EffortLevels: []string{"low", "medium", "high", "xhigh", "max"},
	AuthHint:     apiAuthHint("ANTHROPIC_API_KEY"),
	New: func(Options) Provider {
		return &apiProvider{
			name:         "claude-api",
			authHint:     apiAuthHint("ANTHROPIC_API_KEY"),
			keyEnv:       "ANTHROPIC_API_KEY",
			baseURL:      claudeOpenAIBaseURL,
			anthropicAPI: true,
		}
	},
}
