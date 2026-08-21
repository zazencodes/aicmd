# agy and claude providers: transports and quirks

2026-08-21

Supersedes the "codex as the only provider" part of
`2026-08-20-codex-cli-as-only-provider.md`.

Both new providers keep the standing guardrails: the prompt never appears
in the child's argv, and generated output is still cleaned by
`cleanCommand` before landing at the user's prompt.

**agy** (Google Antigravity / Gemini CLI) has no plain-stdin text mode —
its `-p` flag takes the prompt as its *value*. To keep the no-argv
guardrail, aicmd uses stream-json mode: the prompt goes to stdin as one
`{"event":"user","message":{...}}` NDJSON line, and the answer comes from
the final `result` event. Two verified traps, both documented in `agy.go`:

- Flag order: in `agy -p --model X 'prompt'`, `-p` swallows `--model` as
  its value and the model name becomes the prompt — agy answers about
  itself with exit 0. All flags precede `-p`, which stays last, empty.
- agy exits 0 on real errors (invalid model/effort print `Error: ...` and
  exit 0). Error detection is output-driven: `result.status`, then stderr,
  then an `Error:` prefix. Never trust the exit code.

**claude** (Claude Code CLI) accepts a piped stdin prompt in `-p` print
mode directly. aicmd still runs it with `--output-format stream-json
--verbose` (verbose is required for stream-json in print mode): the
`result` event carries the answer and a structured `is_error` flag, and
assistant events carry thinking/text blocks for the trace — one code path
for quiet and verbose runs. claude's exit codes are honest, unlike agy's.

Environment footgun (documented in README, not worked around in code):
`ANTHROPIC_API_KEY`, when set, takes precedence over the claude.ai OAuth
login, so a dead key fails every run with `Credit balance is too low`.
