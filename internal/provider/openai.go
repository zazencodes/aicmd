package provider

const openAIDefaultBaseURL = "https://api.openai.com/v1/"

var openAIAPIInfo = ProviderInfo{
	Name:         "openai-api",
	EffortLevels: []string{"none", "low", "medium", "high", "xhigh", "max"},
	AuthHint:     apiAuthHint("OPENAI_API_KEY"),
	New: func(Options) Provider {
		return &apiProvider{
			name:            "openai-api",
			authHint:        apiAuthHint("OPENAI_API_KEY"),
			keyEnv:          "OPENAI_API_KEY",
			baseURL:         openAIDefaultBaseURL,
			reasoningEffort: true,
			responsesAPI:    true,
		}
	},
}
