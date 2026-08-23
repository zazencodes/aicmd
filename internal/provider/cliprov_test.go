package provider

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeFakeAgy installs a fake agy CLI: it logs its argv to AICMD_FAKE_ARGS,
// saves stdin to AICMD_FAKE_STDIN, and emits stream-json selected by
// AICMD_FAKE_MODE ("success", "error", "rawerror").
func writeFakeAgy(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AICMD_FAKE_ARGS", filepath.Join(dir, "args"))
	t.Setenv("AICMD_FAKE_STDIN", filepath.Join(dir, "stdin"))
	script := `#!/bin/sh
printf '%s\n' "$@" > "$AICMD_FAKE_ARGS"
cat > "$AICMD_FAKE_STDIN"
case "$AICMD_FAKE_MODE" in
error)
  printf '%s\n' '{"event":"result","result":{"status":"ERROR","error":"boom: model exploded"}}'
  ;;
rawerror)
  echo 'Error: invalid model selection (--model "nope")'
  ;;
*)
	printf '%s\n' '{"event":"init","init":{"model":"fake-agy"}}'
  printf '%s\n' '{"event":"step_update","step_update":{"step_type":"agent_response","state":"DONE","text_delta":"fake agy thinking\n"}}'
  printf '%s\n' '{"event":"result","result":{"status":"SUCCESS","response":"ls -la\n","usage":{"total_tokens":42}}}'
  ;;
esac
`
	bin := filepath.Join(dir, "agy")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestAgyCommand(t *testing.T) {
	writeFakeAgy(t)
	t.Setenv("AICMD_FAKE_MODE", "success")
	const prompt = "secret prompt that must not leak into argv"

	var traceBuf strings.Builder
	tr := NewTrace(&traceBuf)
	spec := ModelSpec{Provider: "agy", Model: "gemini-3.7-flash", Effort: "high"}
	got, err := (&Agy{}).Command(t.Context(), prompt, spec, tr)
	if err != nil {
		t.Fatal(err)
	}
	if got != "ls -la" {
		t.Errorf("command = %q, want %q", got, "ls -la")
	}

	argv, _ := os.ReadFile(os.Getenv("AICMD_FAKE_ARGS"))
	// One arg per line; the final newline leaves a trailing empty element.
	// The empty value of -p survives as its own empty line.
	args := strings.Split(string(argv), "\n")
	args = args[:len(args)-1]
	// Flag-order trap guard: -p must be last, with an empty value, and all
	// flags before it.
	if n := len(args); n < 2 || args[n-2] != "-p" || args[n-1] != "" {
		t.Errorf("argv must end with -p '', got %v", args)
	}
	for _, want := range []string{"--input-format", "stream-json", "--model", "gemini-3.7-flash-high", "--effort", "high"} {
		if !slices.Contains(args, want) {
			t.Errorf("argv missing %q: %v", want, args)
		}
	}
	if strings.Contains(string(argv), prompt) {
		t.Errorf("prompt leaked into argv:\n%s", argv)
	}

	stdin, _ := os.ReadFile(os.Getenv("AICMD_FAKE_STDIN"))
	if !strings.Contains(string(stdin), `"event":"user"`) || !strings.Contains(string(stdin), prompt) {
		t.Errorf("stdin missing NDJSON prompt envelope:\n%s", stdin)
	}

	trace := traceBuf.String()
	for _, want := range []string{prompt, `"event":"init"`, "fake agy thinking", `"total_tokens":42`} {
		if !strings.Contains(trace, want) {
			t.Errorf("trace missing %q:\n%s", want, trace)
		}
	}
}

func TestAgyErrors(t *testing.T) {
	// agy exits 0 on real errors, so both of these must surface as errors
	// despite the clean exit code.
	for _, mode := range []string{"error", "rawerror"} {
		t.Run(mode, func(t *testing.T) {
			writeFakeAgy(t)
			t.Setenv("AICMD_FAKE_MODE", mode)
			spec := ModelSpec{Provider: "agy", Model: "m", Effort: "low"}
			_, err := (&Agy{}).Command(t.Context(), "p", spec, nil)
			if err == nil {
				t.Fatal("expected an error")
			}
			want := map[string]string{"error": "boom: model exploded", "rawerror": "invalid model selection"}[mode]
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %q, want it to contain %q", err, want)
			}
		})
	}
}

// writeFakeClaude installs a fake claude CLI: it logs its argv to
// AICMD_FAKE_ARGS, saves stdin to AICMD_FAKE_STDIN, and emits stream-json
// selected by AICMD_FAKE_MODE ("success", "error", "crash").

// writeFakeClaude installs a fake claude CLI: it logs its argv to
// AICMD_FAKE_ARGS, saves stdin to AICMD_FAKE_STDIN, and emits stream-json
// selected by AICMD_FAKE_MODE ("success", "error", "crash").
func writeFakeClaude(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AICMD_FAKE_ARGS", filepath.Join(dir, "args"))
	t.Setenv("AICMD_FAKE_STDIN", filepath.Join(dir, "stdin"))
	t.Setenv("AICMD_FAKE_KEYENV", filepath.Join(dir, "keyenv"))
	script := `#!/bin/sh
printf '%s\n' "$@" > "$AICMD_FAKE_ARGS"
if [ -n "$ANTHROPIC_API_KEY" ]; then echo present; else echo absent; fi > "$AICMD_FAKE_KEYENV"
cat > "$AICMD_FAKE_STDIN"
case "$AICMD_FAKE_MODE" in
error)
  printf '%s\n' '{"type":"result","result":"Credit balance is too low","is_error":true}'
  exit 1
  ;;
crash)
  echo 'some unexpected failure' >&2
  exit 1
  ;;
*)
	printf '%s\n' '{"type":"system","subtype":"init","model":"fake-claude"}'
  printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"fake claude thinking"},{"type":"text","text":"ls -la"}]}}'
  printf '%s\n' '{"type":"result","result":"ls -la","is_error":false}'
  ;;
esac
`
	bin := filepath.Join(dir, "claude")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestClaudeCommand(t *testing.T) {
	writeFakeClaude(t)
	t.Setenv("AICMD_FAKE_MODE", "success")
	const prompt = "secret prompt that must not leak into argv"

	var traceBuf strings.Builder
	tr := NewTrace(&traceBuf)
	spec := ModelSpec{Provider: "claude", Model: "haiku", Effort: "high"}
	got, err := (&Claude{}).Command(t.Context(), prompt, spec, tr)
	if err != nil {
		t.Fatal(err)
	}
	if got != "ls -la" {
		t.Errorf("command = %q, want %q", got, "ls -la")
	}

	argv, _ := os.ReadFile(os.Getenv("AICMD_FAKE_ARGS"))
	args := strings.Split(strings.TrimSpace(string(argv)), "\n")
	for _, want := range []string{"-p", "--output-format", "stream-json", "--verbose", "--model", "haiku", "--effort", "high"} {
		if !slices.Contains(args, want) {
			t.Errorf("argv missing %q: %v", want, args)
		}
	}
	if strings.Contains(string(argv), prompt) {
		t.Errorf("prompt leaked into argv:\n%s", argv)
	}

	stdin, _ := os.ReadFile(os.Getenv("AICMD_FAKE_STDIN"))
	if strings.TrimSpace(string(stdin)) != prompt {
		t.Errorf("stdin = %q, want verbatim prompt %q", stdin, prompt)
	}

	trace := traceBuf.String()
	for _, want := range []string{prompt, `"type":"system"`, "fake claude thinking", `"type":"result"`} {
		if !strings.Contains(trace, want) {
			t.Errorf("trace missing %q:\n%s", want, trace)
		}
	}
}

func TestClaudeStripsAnthropicAPIKey(t *testing.T) {
	writeFakeClaude(t)
	t.Setenv("AICMD_FAKE_MODE", "success")
	t.Setenv("ANTHROPIC_API_KEY", "sk-dead-key")

	spec := ModelSpec{Provider: "claude", Model: "haiku", Effort: "low"}
	if _, err := (&Claude{}).Command(t.Context(), "p", spec, nil); err != nil {
		t.Fatal(err)
	}
	keyenv, _ := os.ReadFile(os.Getenv("AICMD_FAKE_KEYENV"))
	if got := strings.TrimSpace(string(keyenv)); got != "absent" {
		t.Errorf("ANTHROPIC_API_KEY visible to claude child: %q", got)
	}
}

func TestClaudeErrors(t *testing.T) {
	for _, tc := range []struct {
		mode string
		want string
	}{
		{"error", "Credit balance is too low"}, // is_error result event
		{"crash", "some unexpected failure"},   // no result, stderr on exit 1
	} {
		t.Run(tc.mode, func(t *testing.T) {
			writeFakeClaude(t)
			t.Setenv("AICMD_FAKE_MODE", tc.mode)
			spec := ModelSpec{Provider: "claude", Model: "haiku", Effort: "low"}
			_, err := (&Claude{}).Command(t.Context(), "p", spec, nil)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to contain %q", err, tc.want)
			}
		})
	}
}
