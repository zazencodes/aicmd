package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

var agyInfo = ProviderInfo{
	Name: "agy",
	Bin:  "agy",
	// agy --effort accepts only these (verified on 1.1.17); there is no
	// "none" — minimal reasoning is "low".
	EffortLevels: []string{"low", "medium", "high"},
	AuthHint:     "start `agy` interactively to re-authenticate",
	New:          func() Provider { return &Agy{} },
}

// Agy implements Provider by shelling out to the agy CLI (Google
// Antigravity / Gemini) in stream-json print mode.
type Agy struct{}

// agyEnvelope is the single NDJSON line agy reads from stdin in stream-json
// input mode. The prompt never appears in argv — agy has no plain-stdin
// text mode, so this envelope is how the no-argv guardrail is kept.
type agyEnvelope struct {
	Event   string `json:"event"`
	Message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"message"`
}

// agyEvent is one NDJSON line of agy's stream-json output. Only the fields
// aicmd needs are decoded; unknown events and fields are ignored.
type agyEvent struct {
	Event      string `json:"event"`
	StepUpdate *struct {
		StepType  string `json:"step_type"`
		State     string `json:"state"`
		TextDelta string `json:"text_delta"`
	} `json:"step_update"`
	Result *struct {
		Status   string `json:"status"`
		Response string `json:"response"`
		Error    string `json:"error"`
		Usage    struct {
			TotalTokens int `json:"total_tokens"`
		} `json:"usage"`
	} `json:"result"`
}

func (a *Agy) Command(ctx context.Context, prompt string, spec ModelSpec, trace *Trace) (string, error) {
	args := []string{"--input-format", "stream-json", "--output-format", "stream-json"}
	if spec.Model != "" {
		args = append(args, "--model", agyModel(spec))
	}
	if spec.Effort != "" {
		args = append(args, "--effort", spec.Effort)
	}
	// Flag-order trap: agy's -p is a Go-style string flag whose value is the
	// prompt, so in `-p --model X 'prompt'` it swallows "--model" as its
	// value and the model name becomes the prompt — agy then answers about
	// itself with exit 0. All flags must precede -p, which stays last with
	// an empty value (print mode on, prompt via stdin instead).
	args = append(args, "-p", "")

	var env agyEnvelope
	env.Event = "user"
	env.Message.Role = "user"
	env.Message.Content = prompt
	var stdin bytes.Buffer
	if err := json.NewEncoder(&stdin).Encode(env); err != nil {
		return "", err
	}

	cmd := exec.CommandContext(ctx, agyInfo.Bin, args...)
	cmd.Stdin = &stdin
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("agy failed: %w", err)
	}

	var result *agyEvent
	lw := &lineWriter{fn: func(line string) {
		var ev agyEvent
		if json.Unmarshal([]byte(line), &ev) != nil {
			return
		}
		switch {
		case ev.StepUpdate != nil:
			if trace.Enabled() {
				su := ev.StepUpdate
				if su.TextDelta != "" {
					for _, l := range strings.Split(strings.TrimRight(su.TextDelta, "\n"), "\n") {
						trace.Log(l)
					}
				} else {
					trace.Log(fmt.Sprintf("[%s %s]", su.StepType, su.State))
				}
			}
		case ev.Result != nil:
			result = &ev
		}
	}}
	var out bytes.Buffer
	_, copyErr := io.Copy(io.MultiWriter(&out, lw), stdout)
	lw.flush()
	waitErr := cmd.Wait()

	// agy exits 0 even on real errors (invalid model/effort print "Error: ..."
	// and exit 0), so detection is output-driven, not exit-code-driven.
	switch {
	case result != nil && result.Result != nil && result.Result.Status == "SUCCESS":
		if trace.Enabled() {
			trace.Log(fmt.Sprintf("[done: %d tokens]", result.Result.Usage.TotalTokens))
		}
		command, err := cleanCommand(result.Result.Response)
		if err != nil {
			return "", fmt.Errorf("invalid agy output: %w", err)
		}
		return command, nil
	case result != nil && result.Result != nil:
		msg := result.Result.Error
		if msg == "" {
			msg = "status " + result.Result.Status
		}
		return "", fmt.Errorf("agy failed: %s", authHint(agyInfo, msg))
	case waitErr != nil:
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = waitErr.Error()
		}
		return "", fmt.Errorf("agy failed: %s", authHint(agyInfo, msg))
	case copyErr != nil:
		return "", fmt.Errorf("reading agy output: %w", copyErr)
	default:
		msg := strings.TrimSpace(out.String())
		if rest, ok := strings.CutPrefix(msg, "Error:"); ok {
			return "", fmt.Errorf("agy failed: %s", authHint(agyInfo, strings.TrimSpace(rest)))
		}
		return "", fmt.Errorf("agy failed: stream closed without a result: %s", authHint(agyInfo, msg))
	}
}

// agy exposes Gemini effort variants as separate model IDs as well as an
// --effort flag. Keep that duplication out of aicmd's model spec.
func agyModel(spec ModelSpec) string {
	if !strings.HasPrefix(spec.Model, "gemini-") {
		return spec.Model
	}
	model := spec.Model
	for _, suffix := range []string{"-low", "-medium", "-high"} {
		model = strings.TrimSuffix(model, suffix)
	}
	return model + "-" + spec.Effort
}
