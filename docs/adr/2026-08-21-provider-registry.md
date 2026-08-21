# Provider registry

2026-08-21

Provider support is a registry of `ProviderInfo` descriptors
(`provider.go`): name, binary + `AICMD_<NAME>_BIN` env override, valid
thinking levels, auth hint, factory. Everything else — argv layout, prompt
transport, output extraction, error detection, trace streaming — lives
behind the unchanged `Provider` interface, one file per provider.

The seam that the codex-only ADR predicted (`Provider` interface +
`provider/model/thinking` spec) held for `agy` and `claude`, with one
exception: thinking levels are not universal. codex takes
`none|low|medium|high|xhigh|max`, agy only `low|medium|high`, claude has no
`none`. So the global `thinkingLevels` list is gone and `parseModelSpec`
validates the third component against the provider's own list, making the
error name the valid set for *that* provider.

Guardrail: adding a provider is one new file plus one registry entry. If a
change reaches into a second provider's file, the abstraction is wrong —
fix the interface, don't leak specifics.
