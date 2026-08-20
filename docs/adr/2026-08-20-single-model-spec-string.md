# One string for provider/model/thinking

2026-08-20

Model selection is a single slash-separated string —
`provider/model/thinking`, e.g. `codex/gpt-5.6-terra/low` — used identically
by the `model` config key and the `-m` flag (which overrides config for one
run). One string keeps the CLI surface tiny (no separate `-p` or thinking
flag) and makes the config file self-describing. The string is validated up
front: exactly three non-empty parts, a known provider, and thinking in
`minimal|low|medium|high` (codex's reasoning-effort values, passed through as
`-c model_reasoning_effort="..."`). New providers or thinking levels extend
the validators in `provider.go`, not the format.
