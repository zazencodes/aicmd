package provider

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
)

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
	command, err := CleanCommand(output.String())
	if err != nil {
		return "", fmt.Errorf("invalid %s output: %w", p.name, err)
	}
	return command, nil
}
