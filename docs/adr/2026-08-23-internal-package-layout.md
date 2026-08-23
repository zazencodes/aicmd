# Internal package layout

2026-08-23

Every `.go` file lived in `package main` at the repository root: 14 source
files plus a 1085-line `main_test.go`, so the root of the GitHub repo was
mostly Go files and the tool's own scaffolding was hard to see. Source now
lives under `internal/`, leaving exactly one `.go` file at the root.

- `internal/cli` — usage text, flag parsing, prompt building, debug logging,
  and `Run`, which is the whole pipeline: parse, generate, deliver.
- `internal/config` — `Config`, the minimal TOML subset, and the
  `aicmd config` subcommand.
- `internal/provider` — the `Provider` interface, the registry, `ModelSpec`,
  `Trace`, `CleanCommand`, and every provider implementation.
- `internal/terminal` — TIOCSTI injection, TTY detection, clipboard.

Root `main.go` keeps only `var version` (the `-ldflags -X main.version`
target) and a `main` that calls `cli.Run`. `go build .` and
`go install github.com/zazencodes/aicmd@latest` are unchanged, so the
Makefile, the release workflow, and `install.sh` needed no edits.

Dependencies run one way: `cli → {config, provider, terminal}` and
`config → provider`. Getting there forced two fixes. `ModelSpec` and
`defaultModelSpec` moved to `provider`, where the per-provider effort lists
they validate against already lived; previously `config` and `provider`
each needed the other. And local providers no longer read `Config`: the
duck-typed `interface{ configure(Config) }` assertion and the
`switch p.name` behind it are replaced by `provider.Options`, passed in
explicitly by `cli`.

Guardrails. Package layout is a compile-time construct — this is a pure
code move and the binary's behaviour is byte-identical, which is the bar
any future restructure of this kind has to clear. Providers are still
registered by the explicit `providerRegistry` slice: no `init()`-based
self-registration, which would add startup work and make the set of live
providers untraceable. And `internal/` means none of this is importable by
anything outside the module; in particular there is no exported path that
runs a generated command.
