package provider

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

const apiMaxCompletionTokens = 4096

// apiProvider implements the OpenAI-compatible Chat Completions transport.
// Provider-specific behavior is limited to credentials, endpoint, and request
// fields so all API integrations share the same streaming and error handling.
//
// The three transports live in api_chat.go, api_responses.go and
// api_anthropic.go; this file holds only what they share — credential
// resolution, transport selection, and error mapping.
type apiProvider struct {
	name            string
	authHint        string
	keyEnv          string
	keyOptional     bool
	baseURL         string
	reasoningEffort bool
	legacyMaxTokens bool
	responsesAPI    bool
	geminiThinking  bool
	anthropicAPI    bool
	requestOptions  func(ModelSpec) []option.RequestOption
}

func (p *apiProvider) Command(ctx context.Context, prompt string, spec ModelSpec, trace *Trace) (string, error) {
	key := os.Getenv(p.keyEnv)
	if key == "" && !p.keyOptional {
		return "", fmt.Errorf("%s is not set", p.keyEnv)
	}
	if key == "" {
		key = "aicmd-local"
	}
	if p.anthropicAPI {
		return p.anthropicCommand(ctx, key, prompt, spec, trace)
	}

	opts := []option.RequestOption{option.WithAPIKey(key)}
	if p.baseURL != "" {
		opts = append(opts, option.WithBaseURL(p.baseURL))
	}
	client := openai.NewClient(opts...)
	if p.responsesAPI {
		return p.responsesCommand(ctx, client, prompt, spec, trace)
	}
	return p.chatCommand(ctx, client, key, prompt, spec, trace)
}

func (p *apiProvider) apiError(err error, key string) error {
	if apiErrorIsContext(err) {
		return fmt.Errorf("%s failed: %w", p.name, err)
	}
	msg := strings.ReplaceAll(err.Error(), key, "[REDACTED]")
	info := ProviderInfo{Name: p.name, AuthHint: p.authHint}
	return fmt.Errorf("%s failed: %s", p.name, authHint(info, msg))
}

func apiAuthHint(keyEnv string) string {
	return "set " + keyEnv + " to a valid API key"
}

func apiErrorIsContext(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}
