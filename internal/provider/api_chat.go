package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

// chatCommand is the OpenAI-compatible Chat Completions transport, used by
// every provider that is neither the OpenAI Responses API nor Anthropic.
func (p *apiProvider) chatCommand(ctx context.Context, client openai.Client, key, prompt string, spec ModelSpec, trace *Trace) (string, error) {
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
	command, err := CleanCommand(answer)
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
