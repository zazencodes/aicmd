package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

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
	command, err := CleanCommand(output.String())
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
