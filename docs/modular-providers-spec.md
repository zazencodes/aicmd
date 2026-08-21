# Spec: modular provider architecture + agy & claude providers

Status: implemented (2026-08-21). See `docs/adr/2026-08-21-provider-registry.md`
and `docs/adr/2026-08-21-agy-and-claude-providers.md`.

## 1. Goal

Add `agy` (Google Antigravity / Gemini CLI) and `claude` (Claude Code CLI) as
providers, and restructure provider support so each integration lives in
isolation behind a registry — future providers (which may differ more than
these three) slot in by adding one file and one registry entry, touching no
shared code beyond the registry itself.

## 2. Non-goals

- No new config keys. The existing `model` key (`provider/model/thinking`)
  already carries everything; `-m` overrides it as today.
- No execution of generated commands (ADR-guarded, unchanged).
- No interactive/session modes of the CLIs — print/headless mode only.
- No support for agy's positional-prompt argv mode, claude's stream-json
  output parsing, or either CLI's tool-use machinery.

## 3. Architecture

### 3.1 Registry

`provider.go` gains a registry of provider descriptors, replacing the bare
`map[string]func() Provider`:

```go
type ProviderInfo struct {
    Name           string   // registry key, e.g. "agy"; used in ModelSpec.Provider
    Bin            string   // default binary name on PATH, e.g. "agy"
    BinEnvVar      string   // test/override hook, e.g. "AICMD_AGY_BIN"
    ThinkingLevels []string // valid `thinking` values for this provider
    AuthHint       string   // appended to auth-looking errors, e.g. "run `agy auth login`"
    New            func() Provider
}
```

- Registry is an ordered slice (or map + ordered name list) so error messages
  list providers in a stable, deliberate order.
- The hardcoded `"(available: codex)"` strings in `getProvider` and
  `parseModelSpec` are replaced by joining registry names.
- `AICMD_CODEX_BIN` keeps its exact name; new providers follow the
  `AICMD_<NAME>_BIN` convention (`AICMD_AGY_BIN`, `AICMD_CLAUDE_BIN`).

### 3.2 Provider contract

The `Provider` interface itself is unchanged:

```go
Command(ctx context.Context, prompt string, spec ModelSpec, trace *Trace) (string, error)
```

Everything provider-specific moves behind it:

- argv construction and flag ordering
- prompt transport (stdin text, NDJSON envelope, output file)
- output extraction (stdout text, NDJSON result event, `-o` file)
- error detection (exit code, stderr, in-band `Error:`/status parsing)
- trace streaming (whatever the backend exposes; nil-trace stays quiet)

`ProviderInfo.ThinkingLevels` is the only per-provider fact the shared code
needs, and only for validation (§3.3).

### 3.3 ModelSpec validation

`parseModelSpec` keeps the `provider/model/thinking` format but delegates the
third component to the provider: the spec's thinking level must be in that
provider's `ThinkingLevels`. Error message names the valid set for *that*
provider, e.g.:

```
invalid thinking level "none" for provider agy (want low|medium|high)
```

The global `thinkingLevels` var (codex-shaped today) is removed; each
provider's file owns its list.

### 3.4 Shared helpers (kept thin)

Things that are genuinely generic stay in shared files so provider files
don't duplicate them:

- `lineWriter` (codex.go) — stream splitting for trace; reused by any
  provider that tees a byte stream.
- `cleanCommand` — extracts the one-liner from model output; applies to all
  providers' final text.
- `looksLikeAuthError` + auth-hint attachment — a small wrapper: if the
  provider's error text looks like an auth failure, append
  `ProviderInfo.AuthHint`. Today codex does this inline; it becomes uniform.
- A minimal exec helper *may* be extracted (run bin with stdin string,
  capture stdout/stderr), but only if all three providers actually share its
  shape — no speculative abstraction. agy captures stdout NDJSON, claude
  captures stdout text, codex captures stderr + an output file; if the shapes
  diverge, each provider runs `exec.CommandContext` directly.

### 3.5 File layout

- `provider.go` — interface, Trace, registry, `getProvider`, `ModelSpec`,
  `parseModelSpec` (validation delegated to registry).
- `codex.go` — codex provider + its `ProviderInfo` (thinking levels
  none|low|medium|high|xhigh|max, `AICMD_CODEX_BIN`, hint `codex login`).
  Behavior unchanged.
- `agy.go` — new, §4.
- `claude.go` — new, §5.

## 4. agy provider

Verified against agy 1.1.17 on this machine.

### 4.1 Invocation

```
agy --input-format stream-json --output-format stream-json \
    [--model <model>] [--effort <level>] -p ''
```

- **Flag order matters.** agy's `-p` is a string flag whose value is the
  prompt (Go-flag parsing); in `agy -p --model X 'prompt'`, `-p` swallows
  `--model` as its value and the model name becomes the prompt — agy then
  answers about itself with exit 0. All flags go before `-p`, which is always
  last with an empty value. A comment in agy.go must record this trap.
- **No positional prompt, ever** — that would put the prompt in the process
  list (ADR guardrail). The prompt goes via stdin only.

### 4.2 Prompt transport

Stdin carries one NDJSON line:

```json
{"event":"user","message":{"role":"user","content":"<prompt>"}}
```

(Reverse-engineered from binary strings — `stream input "user" message is
missing the "message" field` etc. — and verified end-to-end.)

### 4.3 Output parsing

Stdout is NDJSON events. Read line by line:

- `{"event":"result","result":{...}}` — terminal event. `result.status`:
  - `"SUCCESS"` → answer is `result.response`, passed through `cleanCommand`.
  - `"ERROR"` → return an error containing `result.error`.
- `{"event":"step_update",...}` — progress; see trace below.
- Unknown events are ignored (forward compatibility).
- EOF with no result event → error "agy closed stream without a result".

### 4.4 Error detection — do NOT trust the exit code

agy exits 0 on real errors (verified: invalid `--effort`, unknown `--model`
both print `Error: ...` and exit 0). Detection order:

1. NDJSON `result.status == "ERROR"` → error.
2. Non-zero process exit → error with captured stderr.
3. Zero exit but stdout (or partial stream) starts with `Error:` → error.
   (Covers text printed before/instead of a result event.)

### 4.5 Thinking levels

`--effort` accepts exactly `low|medium|high` (verified: `xhigh` rejected).
`ThinkingLevels = ["low", "medium", "high"]`; there is no "none" — users who
want minimal reasoning pick `low` or an effort-suffixed model like
`gemini-3.5-flash-low`.

### 4.6 Trace

When trace is enabled, log `step_update` events as they arrive: step type +
state, and `text_delta` content for `agent_response` steps (the thinking/
answer stream). The final result's token usage is a reasonable closing line.
Quiet mode emits nothing (agy writes nothing to stderr in normal runs).

### 4.7 ProviderInfo

`Name: "agy"`, `Bin: "agy"`, `BinEnvVar: "AICMD_AGY_BIN"`,
`ThinkingLevels: [low medium high]`, `AuthHint`: agy's re-login command —
confirm exact command during implementation (`agy auth` was not exercised in
research; verify and use the real one).

## 5. claude provider

Verified against claude 2.1.238 on this machine.

### 5.1 Invocation

```
claude -p [--model <model>] [--effort <level>]
```

Prompt goes via **stdin as plain text** (verified: piped stdin with no
positional prompt works). Guardrail honored without any envelope.

### 5.2 Output and errors

- Answer is stdout, plain text → `cleanCommand`.
- Exit codes are honest (verified: exit 1 with `Credit balance is too low` on
  auth/billing failure). Non-zero exit → error with stdout+stderr text.
- `--output-format` stays `text` (default); the JSON envelope is not needed.

### 5.3 Thinking levels

`--effort` accepts `low|medium|high|xhigh|max` (per `--help`).
`ThinkingLevels = ["low", "medium", "high", "xhigh", "max"]`; no "none".

### 5.4 Trace

claude's print mode writes little to stderr. Trace implementation: run with
`--output-format stream-json --verbose` when trace is enabled and stream
assistant text events as lines; fall back to plain-text mode when trace is
off. *Implementation must verify the exact stream-json requirements of the
installed version* (some versions gate stream-json behind `--verbose`); if it
proves fragile, v1 trace may log just the raw response, documented as a
limitation.

### 5.5 ProviderInfo

`Name: "claude"`, `Bin: "claude"`, `BinEnvVar: "AICMD_CLAUDE_BIN"`,
`ThinkingLevels: [low medium high xhigh max]`, `AuthHint`: re-auth guidance
(e.g. `claude /login` — confirm exact wording during implementation).

aicmd piggybacks on each CLI's own auth and never uses API keys: the
claude provider strips `ANTHROPIC_API_KEY` from the child environment so
claude always uses its OAuth login (see
`docs/adr/2026-08-21-claude-strips-anthropic-api-key.md`).

## 6. Testing

All in `main_test.go`, table-driven, using the `BinEnvVar` hooks pointed at
fake scripts (pattern already established with `AICMD_CODEX_BIN`).

Registry/validation:

- `parseModelSpec` accepts `agy/gemini-3.5-flash-low/low`,
  `claude/haiku/high`; rejects `agy/x/none`, `claude/x/max`-style mismatches
  per provider, unknown provider, wrong field count.
- Error messages list all registered providers.

agy provider (fake `agy` script):

- Fake records its argv + stdin; test asserts flags precede `-p`, `-p` value
  is empty, stdin is exactly one `event:"user"` NDJSON line containing the
  prompt (no prompt substring in argv — guardrail test).
- SUCCESS result event → cleaned command returned.
- ERROR status, zero exit → error surfaced (exit-code distrust test).
- `Error:...` line with zero exit and no result event → error.
- step_update events reach the trace sink; nil trace → no output.
- Unsupported thinking level rejected before any exec.

claude provider (fake `claude` script):

- Prompt arrives on stdin verbatim; `-p`, `--model`, `--effort` argv correct.
- stdout text → cleaned command; non-zero exit → error with output text.
- Trace path per §5.4 decision.

## 7. Docs and ADRs

Per AGENTS.md, lasting decisions here get ADRs at implementation time:

- New ADR: provider registry architecture (descriptors + delegated
  validation; why provider facts live in one file each).
- New ADR: agy transport (stream-json stdin instead of argv prompt —
  guardrail preservation despite agy having no plain-stdin text mode; flag
  order trap; exit-code distrust).

README: provider list, example `aicmd config set model agy/...` and
`claude/...`, per-provider thinking levels, the `ANTHROPIC_API_KEY` footgun.

## 8. Guardrails preserved

- Generated command never executed by aicmd.
- Prompt never appears in argv of any provider child process (agy gets the
  NDJSON envelope on stdin; codex/claude already use stdin).
- Output still treated as untrusted: `cleanCommand` → user prompt review.
- Zero dependencies, stdlib only (NDJSON via `encoding/json`).
- `make vet`, `make test`, `make build` clean; repo-root `./aicmd` rebuilt.

## 9. Open questions — resolved at implementation

1. agy has no auth subcommand; print mode starts a login flow itself when
   unauthenticated. `AuthHint` is "start `agy` interactively to
   re-authenticate".
2. claude stream-json verified on 2.1.238: the `result` event carries the
   answer and `is_error`, assistant events carry thinking/text blocks.
   Implemented as the single code path (quiet and verbose alike).
3. No shared exec helper was extracted — the three providers' I/O shapes
   (output file, NDJSON stream, NDJSON stream) share too little; each runs
   `exec.CommandContext` directly.
