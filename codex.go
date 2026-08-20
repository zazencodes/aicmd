package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Codex implements Provider by shelling out to the codex CLI,
// piggybacking on ~/.codex/auth.json.
type Codex struct{}

func (c *Codex) Command(ctx context.Context, prompt string, spec ModelSpec) (string, error) {
	bin := os.Getenv("AICMD_CODEX_BIN")
	if bin == "" {
		bin = "codex"
	}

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
	// "-" reads the prompt from stdin; passing it as an argv word would
	// expose it in the process list and hit length limits.
	args = append(args, "-")

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = strings.NewReader(prompt)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if looksLikeAuthError(msg) {
			msg += "\nhint: run `codex login` to re-authenticate"
		}
		return "", fmt.Errorf("codex failed: %s", msg)
	}

	out, err := os.ReadFile(tmp.Name())
	if err != nil {
		return "", fmt.Errorf("reading codex output: %w", err)
	}
	return cleanCommand(string(out)), nil
}

// cleanCommand extracts the command from codex's last message: first
// non-empty, non-fence line, stripped of stray backticks and quotes.
func cleanCommand(s string) string {
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.Contains(ln, "```") {
			continue
		}
		ln = strings.TrimPrefix(ln, "$ ")
		ln = strings.Trim(ln, "`")
		if len(ln) >= 2 {
			first, last := ln[0], ln[len(ln)-1]
			if first == last && (first == '"' || first == '\'') {
				ln = ln[1 : len(ln)-1]
			}
		}
		return strings.TrimSpace(ln)
	}
	return ""
}

func looksLikeAuthError(msg string) bool {
	m := strings.ToLower(msg)
	for _, kw := range []string{"401", "unauthorized", "authentication", "not logged in", "login"} {
		if strings.Contains(m, kw) {
			return true
		}
	}
	return false
}
