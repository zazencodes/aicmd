# OpenAI SDK for API providers

2026-08-21

`aicmd` adds `openai-api`, `gemini-api`, and `claude-api` providers using the
official OpenAI Go SDK and the OpenAI-compatible Chat Completions API. This
reverses the zero-dependency decision in
`2026-08-20-zero-dependencies-stdlib-only.md`: direct API access is a
user-visible capability, and one shared SDK keeps request streaming, errors,
retries, and compatibility behavior consistent across all three services.
The SDK is pinned to v3.44.0, the final version supporting this project's Go
1.24 baseline; upgrades must review Go-version and transitive-dependency
changes. No vendor-specific SDKs are added unless the compatibility surface
proves insufficient for a required feature.

API credentials come only from `OPENAI_API_KEY`, `GEMINI_API_KEY`, and
`ANTHROPIC_API_KEY`; config files and flags never accept secrets. OpenAI and
Gemini use `reasoning_effort`. Anthropic ignores that compatible field, so its
provider injects native `output_config.effort`. All API output remains
untrusted: it passes through `cleanCommand` and is presented for review, never
executed. Detailed reasoning is best-effort because compatible streaming APIs
do not expose it uniformly.
