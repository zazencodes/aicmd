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

// Codex implements Provider by shelling out to the codex CLI,
// piggybacking on ~/.codex/auth.json.
type Codex struct{}

func (c *Codex) Command(ctx context.Context, prompt string, spec ModelSpec, trace *Trace) (string, error) {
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
	if trace.Enabled() {
		// Off by default under --ignore-user-config; needed for the
		// thinking sections in codex's stderr trace.
		args = append(args, "-c", "model_reasoning_summary="+strconv.Quote("auto"))
	}
	// "-" reads the prompt from stdin; passing it as an argv word would
	// expose it in the process list and hit length limits.
	args = append(args, "-")

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = strings.NewReader(prompt)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	// Verbose: report the exact prompt, then tee codex's session trace
	// (which it writes to stderr) through line by line. The buffer still
	// captures everything verbatim for the error path below.
	var lw *lineWriter
	if trace.Enabled() {
		trace.Prompt(prompt)
		lw = &lineWriter{fn: trace.Thinking}
		cmd.Stderr = io.MultiWriter(&stderr, lw)
	}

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
	if lw != nil {
		lw.flush()
	}

	out, err := os.ReadFile(tmp.Name())
	if err != nil {
		return "", fmt.Errorf("reading codex output: %w", err)
	}
	return cleanCommand(string(out)), nil
}

// lineWriter splits a byte stream into lines and forwards each to fn;
// a trailing partial line is held until flush.
type lineWriter struct {
	fn  func(string)
	buf []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.fn(strings.TrimRight(string(w.buf[:i]), "\r"))
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.fn(string(w.buf))
		w.buf = nil
	}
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
