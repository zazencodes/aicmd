package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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
	params := openai.ChatCompletionNewParams{
		Messages: []openai.ChatCompletionMessageParamUnion{openai.UserMessage(prompt)},
		Model:    openai.ChatModel(spec.Model),
	}
	if p.legacyMaxTokens {
		params.MaxTokens = openai.Int(apiMaxCompletionTokens)
	} else {
		params.MaxCompletionTokens = openai.Int(apiMaxCompletionTokens)
	}
	if p.reasoningEffort && !(p.geminiThinking && trace.Enabled()) {
		params.ReasoningEffort = openai.ReasoningEffort(spec.Effort)
	}
	var requestOpts []option.RequestOption
	if p.requestOptions != nil {
		requestOpts = p.requestOptions(spec)
	}
	if p.geminiThinking && trace.Enabled() {
		requestOpts = append(requestOpts,
			option.WithJSONSet("extra_body.google.thinking_config.thinking_level", spec.Effort),
			option.WithJSONSet("extra_body.google.thinking_config.include_thoughts", true),
		)
	}

	tracePrompt(trace, prompt)
	if trace.Enabled() && !p.geminiThinking {
		trace.Section("assistant")
	}
	stream := client.Chat.Completions.NewStreaming(ctx, params, requestOpts...)
	defer stream.Close()

	var output, refusal strings.Builder
	var traced *lineWriter
	if trace.Enabled() && !p.geminiThinking {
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
	answer := output.String()
	if p.geminiThinking && trace.Enabled() {
		var thoughts string
		thoughts, answer = splitGeminiThoughts(answer)
		if thoughts != "" {
			trace.Section("reasoning")
			for _, line := range strings.Split(strings.TrimSpace(thoughts), "\n") {
				trace.Log(line)
			}
			trace.Log("")
		}
		trace.Section("assistant")
		for _, line := range strings.Split(strings.TrimRight(answer, "\n"), "\n") {
			trace.Log(line)
		}
	}
	command, err := cleanCommand(answer)
	if err != nil {
		return "", fmt.Errorf("invalid %s output: %w", p.name, err)
	}
	return command, nil
}

// Gemini's compatibility stream wraps requested thought summaries in tags in
// the content stream. Keep those summaries out of the generated command.
func splitGeminiThoughts(s string) (string, string) {
	var thoughts, answer strings.Builder
	for {
		before, rest, ok := strings.Cut(s, "<thought>")
		answer.WriteString(before)
		if !ok {
			break
		}
		thought, after, closed := strings.Cut(rest, "</thought>")
		if !closed {
			answer.WriteString("<thought>")
			answer.WriteString(rest)
			break
		}
		thoughts.WriteString(thought)
		s = after
	}
	return thoughts.String(), answer.String()
}

func (p *apiProvider) anthropicCommand(ctx context.Context, key, prompt string, spec ModelSpec, trace *Trace) (string, error) {
	requestBody := map[string]any{
		"model": spec.Model, "max_tokens": apiMaxCompletionTokens, "stream": true,
		"messages": []map[string]string{{"role": "user", "content": prompt}},
	}
	if strings.Contains(spec.Model, "haiku") || strings.Contains(spec.Model, "4-5") {
		requestBody["thinking"] = map[string]any{"type": "enabled", "budget_tokens": anthropicThinkingBudget(spec.Effort)}
	} else {
		requestBody["thinking"] = map[string]string{"type": "adaptive", "display": "summarized"}
		requestBody["output_config"] = map[string]string{"effort": spec.Effort}
	}
	body, err := json.Marshal(requestBody)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(p.baseURL, "/")+"/messages", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("x-api-key", key)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", p.apiError(err, key)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return "", p.apiError(fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b))), key)
	}

	tracePrompt(trace, prompt)
	var output strings.Builder
	var thinkingTrace, outputTrace *lineWriter
	if trace.Enabled() {
		trace.Section("reasoning")
		thinkingTrace = &lineWriter{fn: trace.Log}
		outputTrace = &lineWriter{fn: trace.Log}
	}
	outputStarted := false
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var event struct {
			Type  string `json:"type"`
			Delta struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				Thinking string `json:"thinking"`
			} `json:"delta"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event); err != nil {
			return "", fmt.Errorf("%s failed: decode stream: %w", p.name, err)
		}
		if event.Type == "error" {
			return "", p.apiError(errors.New(event.Error.Message), key)
		}
		switch event.Delta.Type {
		case "thinking_delta":
			if thinkingTrace != nil {
				_, _ = thinkingTrace.Write([]byte(event.Delta.Thinking))
			}
		case "text_delta":
			output.WriteString(event.Delta.Text)
			if outputTrace != nil {
				if !outputStarted {
					thinkingTrace.flush()
					trace.Log("")
					trace.Section("assistant")
					outputStarted = true
				}
				_, _ = outputTrace.Write([]byte(event.Delta.Text))
			}
		}
	}
	if thinkingTrace != nil && !outputStarted {
		thinkingTrace.flush()
	}
	if outputTrace != nil {
		outputTrace.flush()
	}
	if err := scanner.Err(); err != nil {
		return "", p.apiError(err, key)
	}
	command, err := cleanCommand(output.String())
	if err != nil {
		return "", fmt.Errorf("invalid %s output: %w", p.name, err)
	}
	return command, nil
}

func anthropicThinkingBudget(effort string) int {
	switch effort {
	case "medium":
		return 2048
	case "high":
		return 3072
	case "xhigh", "max":
		return 3584
	default:
		return 1024
	}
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
		trace.Section("reasoning")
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
					trace.Section("assistant")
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
