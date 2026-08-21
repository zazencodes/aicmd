package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

var codexInfo = ProviderInfo{
	Name:      "codex",
	Bin:       "codex",
	BinEnvVar: "AICMD_CODEX_BIN",
	// Reasoning-effort values accepted by current codex models (verified
	// against gpt-5.6-terra and gpt-5.6-luna). aicmd passes the string
	// through; the API enforces per-model support.
	ThinkingLevels: []string{"none", "low", "medium", "high", "xhigh", "max"},
	AuthHint:       "run `codex login` to re-authenticate",
	New:            func() Provider { return &Codex{} },
}

// Codex implements Provider by shelling out to the codex CLI,
// piggybacking on ~/.codex/auth.json.
type Codex struct{}

func (c *Codex) Command(ctx context.Context, prompt string, spec ModelSpec, trace *Trace) (string, error) {
	tmp, err := os.CreateTemp("", "aicmd-codex-*.txt")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	tmp.Close()

	args := []string{
		"exec",
		"--ignore-user-config",
		"--skip-git-repo-check",
		"-s", "read-only",
		"--ephemeral",
		"--color", "never",
		"-o", tmp.Name(),
	}
	if spec.Model != "" {
		args = append(args, "-m", spec.Model)
	}
	if spec.Thinking != "" {
		args = append(args, "-c", "model_reasoning_effort="+strconv.Quote(spec.Thinking))
	}
	if trace.Enabled() {
		// Off by default under --ignore-user-config; needed for the
		// thinking sections in codex's stderr trace.
		args = append(args, "-c", "model_reasoning_summary="+strconv.Quote("auto"))
	}
	// "-" reads the prompt from stdin; passing it as an argv word would
	// expose it in the process list and hit length limits.
	args = append(args, "-")

	cmd := exec.CommandContext(ctx, providerBin(codexInfo), args...)
	cmd.Stdin = strings.NewReader(prompt)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	// Verbose: tee codex's session trace (which it writes to stderr, prompt
	// echo included) through line by line. The buffer still captures
	// everything verbatim for the error path below.
	var lw *lineWriter
	if trace.Enabled() {
		lw = &lineWriter{fn: trace.Log}
		cmd.Stderr = io.MultiWriter(&stderr, lw)
	}

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("codex failed: %s", authHint(codexInfo, msg))
	}
	if lw != nil {
		lw.flush()
	}

	out, err := os.ReadFile(tmp.Name())
	if err != nil {
		return "", fmt.Errorf("reading codex output: %w", err)
	}
	command, err := cleanCommand(string(out))
	if err != nil {
		return "", fmt.Errorf("invalid codex output: %w", err)
	}
	return command, nil
}
