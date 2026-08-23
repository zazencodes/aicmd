package provider

import (
	"slices"
	"testing"
)

func TestCleanCommand(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"plain", "ls -la", "ls -la", false},
		{"trailing newline", "ls -la\n", "ls -la", false},
		{"surrounding blank lines", "\n\n  ls -la  \n\n", "ls -la", false},
		{"fenced block", "```sh\nls -la\n```\n", "ls -la", false},
		{"fenced no language", "```\nfind . -name '*.js'\n```", "find . -name '*.js'", false},
		{"inline backticks", "`ls -la`", "ls -la", false},
		{"double quoted", "\"ls -la\"", "ls -la", false},
		{"single quoted", "'ls -la'", "ls -la", false},
		{"inner quotes preserved", "find . -name '*.js'", "find . -name '*.js'", false},
		{"dollar prompt stripped", "$ ls -la", "ls -la", false},
		{"explanation before command", "Sure! Here you go:\nls -la", "", true},
		{"fence glued to prose", "Sure! ```sh\nfind . -type f\n```", "", true},
		{"embedded carriage return", "echo safe\rrm -rf /", "", true},
		{"escape sequence", "echo safe\x1b[2J", "", true},
		{"tab", "echo\tunsafe", "", true},
		{"invalid UTF-8", string([]byte{0xff}), "", true},
		{"empty", "", "", true},
		{"only fences", "```\n```", "", true},
		{"whitespace only", "  \n\t\n", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CleanCommand(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("CleanCommand(%q) error = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("CleanCommand(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestLooksLikeAuthError(t *testing.T) {
	auth := []string{
		"401 Unauthorized",
		"error: not logged in, run codex login",
		"Authentication failed",
	}
	for _, m := range auth {
		if !looksLikeAuthError(m) {
			t.Errorf("looksLikeAuthError(%q) = false, want true", m)
		}
	}
	if looksLikeAuthError("usage limit exceeded, try again later") {
		t.Error("quota error misclassified as auth error")
	}
}

func TestLineWriter(t *testing.T) {
	var lines []string
	w := &lineWriter{fn: func(s string) { lines = append(lines, s) }}
	w.Write([]byte("one\ntw"))
	w.Write([]byte("o\r\nthree"))
	w.flush()
	want := []string{"one", "two", "three"}
	if !slices.Equal(lines, want) {
		t.Errorf("lines = %v, want %v", lines, want)
	}
}
