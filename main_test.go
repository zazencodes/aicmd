package main

import (
	"runtime"
	"strings"
	"testing"
)

func TestBuildPrompt(t *testing.T) {
	t.Setenv("SHELL", "/bin/zsh")
	p := buildPrompt("list js files recursively")

	wants := []string{
		"Request: list js files recursively",
		"shell: /bin/zsh",
		"OS: " + runtime.GOOS,
		"arch: " + runtime.GOARCH,
		"cwd: ",
		"single-line",
		"No markdown",
	}
	for _, want := range wants {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q\n--- prompt ---\n%s", want, p)
		}
	}
}

func TestCleanCommand(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "ls -la", "ls -la"},
		{"trailing newline", "ls -la\n", "ls -la"},
		{"surrounding blank lines", "\n\n  ls -la  \n\n", "ls -la"},
		{"fenced block", "```sh\nls -la\n```\n", "ls -la"},
		{"fenced no language", "```\nfind . -name '*.js'\n```", "find . -name '*.js'"},
		{"inline backticks", "`ls -la`", "ls -la"},
		{"double quoted", "\"ls -la\"", "ls -la"},
		{"single quoted", "'ls -la'", "ls -la"},
		{"inner quotes preserved", "find . -name '*.js'", "find . -name '*.js'"},
		{"explanation before command", "Sure! Here you go:\nls -la", "Sure! Here you go:"},
		{"fence glued to prose", "Sure! ```sh\nfind . -type f\n```", "find . -type f"},
		{"dollar prompt stripped", "$ ls -la", "ls -la"},
		{"empty", "", ""},
		{"only fences", "```\n```", ""},
		{"whitespace only", "  \n\t\n", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := cleanCommand(tc.in); got != tc.want {
				t.Errorf("cleanCommand(%q) = %q, want %q", tc.in, got, tc.want)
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
