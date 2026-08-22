package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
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
	responsesAPI    bool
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
	if p.responsesAPI {
		return p.responsesCommand(ctx, client, prompt, spec, trace)
	}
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

// responsesCommand uses OpenAI's native Responses stream, which exposes
// reasoning summaries as deltas; Chat Completions only exposes the answer.
func (p *apiProvider) responsesCommand(ctx context.Context, client openai.Client, prompt string, spec ModelSpec, trace *Trace) (string, error) {
	params := responses.ResponseNewParams{
		Input:           responses.ResponseNewParamsInputUnion{OfString: openai.String(prompt)},
		Model:           shared.ResponsesModel(spec.Model),
		MaxOutputTokens: openai.Int(apiMaxCompletionTokens),
		Reasoning: shared.ReasoningParam{
			Effort:  shared.ReasoningEffort(spec.Effort),
			Summary: shared.ReasoningSummaryAuto,
		},
	}

	tracePrompt(trace, prompt)
	stream := client.Responses.NewStreaming(ctx, params)
	defer stream.Close()

	var output, refusal strings.Builder
	var reasoningTrace, outputTrace *lineWriter
	if trace.Enabled() {
		trace.Log("reasoning")
		reasoningTrace = &lineWriter{fn: trace.Log}
		outputTrace = &lineWriter{fn: trace.Log}
	}
	outputStarted := false
	for stream.Next() {
		event := stream.Current()
		switch event.Type {
		case "response.reasoning_summary_text.delta":
			if reasoningTrace != nil {
				_, _ = reasoningTrace.Write([]byte(event.AsResponseReasoningSummaryTextDelta().Delta))
			}
		case "response.output_text.delta":
			delta := event.AsResponseOutputTextDelta().Delta
			output.WriteString(delta)
			if outputTrace != nil {
				if !outputStarted {
					reasoningTrace.flush()
					trace.Log("")
					trace.Log("assistant")
					outputStarted = true
				}
				_, _ = outputTrace.Write([]byte(delta))
			}
		case "response.refusal.delta":
			refusal.WriteString(event.AsResponseRefusalDelta().Delta)
		}
	}
	if reasoningTrace != nil && !outputStarted {
		reasoningTrace.flush()
	}
	if outputTrace != nil {
		outputTrace.flush()
	}
	if err := stream.Err(); err != nil {
		return "", p.apiError(err, os.Getenv(p.keyEnv))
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
