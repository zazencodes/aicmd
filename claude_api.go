package main

import "github.com/openai/openai-go/v3/option"

const claudeOpenAIBaseURL = "https://api.anthropic.com/v1/"

var claudeAPIInfo = ProviderInfo{
	Name:         "claude-api",
	EffortLevels: []string{"low", "medium", "high", "xhigh", "max"},
	AuthHint:     apiAuthHint("ANTHROPIC_API_KEY"),
	New: func() Provider {
		return &apiProvider{
			name:     "claude-api",
			authHint: apiAuthHint("ANTHROPIC_API_KEY"),
			keyEnv:   "ANTHROPIC_API_KEY",
			baseURL:  claudeOpenAIBaseURL,
			requestOptions: func(spec ModelSpec) []option.RequestOption {
				// Anthropic's compatibility layer ignores reasoning_effort. Its
				// native effort control is accepted as a top-level extension.
				return []option.RequestOption{
					option.WithJSONSet("output_config.effort", spec.Effort),
				}
			},
		}
	},
}
