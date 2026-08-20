# Codex CLI as the only provider

2026-08-20

`aicmd` shells out to `codex exec` instead of talking to any LLM API
directly. This piggybacks on the user's existing `~/.codex/auth.json`, so
there are no API keys to manage, no SDK to vendor, and no auth flow to build.
The invocation is fixed and minimal (`--ignore-user-config` to dodge user
hooks, `-s read-only`, `--ephemeral`, prompt via stdin, last message captured
with `-o`), and codex's stderr — quota limits, auth failures — is relayed
verbatim with a `codex login` hint when appropriate.

Codex is the only provider for now, but the `Provider` interface and the
`provider/model/thinking` spec string are the deliberate seam: adding another
provider means implementing the interface and teaching `parseModelSpec` a new
prefix, not restructuring anything.
