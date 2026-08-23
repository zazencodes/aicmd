package provider

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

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

// CleanCommand accepts exactly one non-empty output line, optionally wrapped
// in a Markdown fence. Ambiguous output is rejected instead of guessing which
// line the model intended as the command.
func CleanCommand(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", errors.New("provider returned invalid UTF-8")
	}
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) >= 2 && strings.HasPrefix(strings.TrimSpace(lines[0]), "```") && strings.TrimSpace(lines[len(lines)-1]) == "```" {
		lines = lines[1 : len(lines)-1]
	}
	var command string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if command != "" || strings.Contains(line, "```") {
			return "", errors.New("provider returned multiple lines instead of one command")
		}
		command = line
	}
	if command == "" {
		return "", errors.New("provider returned an empty command")
	}
	command = strings.TrimPrefix(command, "$ ")
	command = strings.Trim(command, "`")
	if len(command) >= 2 {
		first, last := command[0], command[len(command)-1]
		if first == last && (first == '"' || first == '\'') {
			command = command[1 : len(command)-1]
		}
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return "", errors.New("provider returned an empty command")
	}
	for _, r := range command {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("provider returned unsafe control character %U", r)
		}
	}
	return command, nil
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
