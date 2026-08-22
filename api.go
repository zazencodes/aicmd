package main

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
type apiProvider struct {
	name            string
	authHint        string
	keyEnv          string
	baseURL         string
	reasoningEffort bool
	requestOptions  func(ModelSpec) []option.RequestOption
}

func (p *apiProvider) Command(ctx context.Context, prompt string, spec ModelSpec, trace *Trace) (string, error) {
	key := os.Getenv(p.keyEnv)
	if key == "" {
		return "", fmt.Errorf("%s is not set", p.keyEnv)
	}

	opts := []option.RequestOption{option.WithAPIKey(key)}
	if p.baseURL != "" {
		opts = append(opts, option.WithBaseURL(p.baseURL))
	}
	client := openai.NewClient(opts...)
	params := openai.ChatCompletionNewParams{
		Messages:            []openai.ChatCompletionMessageParamUnion{openai.UserMessage(prompt)},
		Model:               openai.ChatModel(spec.Model),
		MaxCompletionTokens: openai.Int(apiMaxCompletionTokens),
	}
	if p.reasoningEffort {
		params.ReasoningEffort = openai.ReasoningEffort(spec.Effort)
	}
	var requestOpts []option.RequestOption
	if p.requestOptions != nil {
		requestOpts = p.requestOptions(spec)
	}

	tracePrompt(trace, prompt)
	if trace.Enabled() {
		trace.Log("assistant")
	}
	stream := client.Chat.Completions.NewStreaming(ctx, params, requestOpts...)
	defer stream.Close()

	var output, refusal strings.Builder
	var traced *lineWriter
	if trace.Enabled() {
		traced = &lineWriter{fn: trace.Log}
	}
	for stream.Next() {
		chunk := stream.Current()
		for _, choice := range chunk.Choices {
			if choice.Index != 0 {
				continue
			}
			output.WriteString(choice.Delta.Content)
			refusal.WriteString(choice.Delta.Refusal)
			if traced != nil {
				_, _ = traced.Write([]byte(choice.Delta.Content))
			}
		}
	}
	if traced != nil {
		traced.flush()
	}
	if err := stream.Err(); err != nil {
		if apiErrorIsContext(err) {
			return "", fmt.Errorf("%s failed: %w", p.name, err)
		}
		msg := strings.ReplaceAll(err.Error(), key, "[REDACTED]")
		info := ProviderInfo{Name: p.name, AuthHint: p.authHint}
		return "", fmt.Errorf("%s failed: %s", p.name, authHint(info, msg))
	}
	if output.Len() == 0 && refusal.Len() > 0 {
		return "", fmt.Errorf("%s refused the request: %s", p.name, refusal.String())
	}
	command, err := cleanCommand(output.String())
	if err != nil {
		return "", fmt.Errorf("invalid %s output: %w", p.name, err)
	}
	return command, nil
}

func apiAuthHint(keyEnv string) string {
	return "set " + keyEnv + " to a valid API key"
}

func apiErrorIsContext(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}
