package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
)

var claudeInfo = ProviderInfo{
	Name: "claude",
	Bin:  "claude",
	// claude --effort per `claude --help` (2.1.238); no "none".
	EffortLevels: []string{"low", "medium", "high", "xhigh", "max"},
	AuthHint:     "run `claude auth login` to re-authenticate",
	New:          func(Options) Provider { return &Claude{} },
}

// Claude implements Provider by shelling out to the claude CLI (Claude
// Code) in print mode: prompt via stdin, answer via stream-json on stdout.
type Claude struct{}

// claudeEvent is one NDJSON line of claude's stream-json output. Only the
// fields aicmd needs are decoded; unknown events and fields are ignored.
type claudeEvent struct {
	Type    string `json:"type"`
	Message *struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
		} `json:"content"`
	} `json:"message"`
	Result  string `json:"result"`
	IsError bool   `json:"is_error"`
}

func (c *Claude) Command(ctx context.Context, prompt string, spec ModelSpec, trace *Trace) (string, error) {
	// stream-json gives structured error detection (is_error) that text mode
	// lacks; --verbose is required for stream-json in print mode. It also
	// means quiet runs do the same NDJSON parsing as traced ones — one path.
	args := []string{"-p", "--output-format", "stream-json", "--verbose"}
	if spec.Model != "" {
		args = append(args, "--model", spec.Model)
	}
	if spec.Effort != "" {
		args = append(args, "--effort", spec.Effort)
	}

	cmd := exec.CommandContext(ctx, claudeInfo.Bin, args...)
	cmd.Stdin = strings.NewReader(prompt) // prompt via stdin, never argv
	// Strip ANTHROPIC_API_KEY: when set, it takes precedence over the
	// claude.ai OAuth login (by design, for CI), silently rerouting claude
	// to a different billing identity — a dead key fails every run with
	// "Credit balance is too low". aicmd piggybacks on the CLI's own auth,
	// never on API keys, so the child must not see it.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "ANTHROPIC_API_KEY=")
	})
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	var stderrTrace *lineWriter
	if trace.Enabled() {
		tracePrompt(trace, prompt)
		stderrTrace = &lineWriter{fn: trace.Log}
		cmd.Stderr = io.MultiWriter(&stderr, stderrTrace)
	}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("claude failed: %w", err)
	}

	var result *claudeEvent
	lw := &lineWriter{fn: func(line string) {
		// Forward every event verbatim so new progress or reasoning event types
		// remain visible even when command extraction does not need them.
		trace.Log(line)
		var ev claudeEvent
		if json.Unmarshal([]byte(line), &ev) != nil {
			return
		}
		if ev.Type == "result" {
			result = &ev
		}
	}}
	var out bytes.Buffer
	_, copyErr := io.Copy(io.MultiWriter(&out, lw), stdout)
	lw.flush()
	waitErr := cmd.Wait()
	if stderrTrace != nil {
		stderrTrace.flush()
	}

	// claude's exit codes are honest; prefer the structured result when one
	// arrived, then stderr.
	switch {
	case result != nil && !result.IsError:
		command, err := CleanCommand(result.Result)
		if err != nil {
			return "", fmt.Errorf("invalid claude output: %w", err)
		}
		return command, nil
	case result != nil:
		return "", fmt.Errorf("claude failed: %s", authHint(claudeInfo, result.Result))
	case waitErr != nil:
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		if msg == "" {
			msg = waitErr.Error()
		}
		return "", fmt.Errorf("claude failed: %s", authHint(claudeInfo, msg))
	case copyErr != nil:
		return "", fmt.Errorf("reading claude output: %w", copyErr)
	default:
		return "", fmt.Errorf("claude failed: stream closed without a result")
	}
}
