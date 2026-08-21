# aicmd — agent guide

## Project overview

`aicmd` converts a natural-language request into a shell command: it asks an
LLM (via the Codex CLI) for the command and **injects it into the terminal's
input buffer** with the `TIOCSTI` ioctl, as if the user typed it. It never
executes the command itself — the user reviews it and presses Enter.

- Single Go module: `github.com/zazencodes/aicmd` (`go.mod`, Go 1.24).
- **Zero dependencies, stdlib only** — a hard constraint, see
  `docs/adr/2026-08-20-zero-dependencies-stdlib-only.md`. Config parsing is a
  hand-rolled minimal TOML subset; terminal ioctls use raw `syscall`, not
  `x/term`.
- Targets macOS and Linux (amd64/arm64). `inject.go` is gated behind
  `//go:build darwin || linux`.
- Runs non-interactively and exits; requires Codex CLI installed and
  authenticated (`codex login`), since it piggybacks on `~/.codex/auth.json`.

## Repository layout

- `main.go` — entry point, flag parsing (`-m`, `-v`/`--verbose`, `--version`,
  `-h`), stdin/argv prompt handling, TTY detection, orchestrates provider →
  inject/print → clipboard.
- `provider.go` — `Provider` interface, provider registry (codex only),
  `ModelSpec` and `parseModelSpec` for the `provider/model/thinking` string,
  and the `Trace` verbose sink. Honoring `Trace` (stream the provider/model
  log through it) is part of the provider contract — it's what keeps verbose
  output uniform across future providers.
- `codex.go` — `Codex` provider: shells out to `codex exec`, `cleanCommand`
  extraction of the command line from the reply, auth-error detection. In
  verbose mode it enables `model_reasoning_summary=auto` and tees codex's
  stderr session trace through `Trace.Log` line by line.
- `prompt.go` — `buildPrompt`: the strict "one single-line command, no
  markdown" prompt with OS/arch/shell/cwd context.
- `config.go` — config file (`~/.config/aicmd.toml`, two keys: `model`,
  `clipboard`), the `aicmd config list|get|set` subcommand.
- `inject.go` — deferred injection: a detached re-exec (`__bg_inject`) waits
  for the line editor's raw mode, joins the tty's foreground process group
  (macOS requires it for `TIOCSTI`), then injects. Also clipboard via first
  available of `pbcopy`/`wl-copy`/`xclip`/`xsel`. See the always-inject ADR
  before touching this.
- `main_test.go` — all unit tests.
- `Makefile` — build/test/vet/cross-compile targets.
- `install.sh` — curl-pipe installer; verifies SHA-256 against the release's
  `checksums.txt`, installs to `${PREFIX:-$HOME/.local/bin}`.
- `.github/workflows/release.yml` — tag-triggered release pipeline.
- `docs/adr/` — architecture decision records (see below).

## Build and test commands

```sh
make build       # build ./aicmd (version injected via -ldflags from git describe)
make test        # go test ./...
make vet         # go vet ./...
make build-all   # cross-compile all 4 targets into dist/
make clean       # rm -rf dist aicmd
```

Run `make vet` and `make test` before considering a change done. Both must be
clean.

After any change to `.go` files, rebuild the repo-root binary with
`make build` — `./aicmd` is what the user runs interactively and must never
be left stale.

## Testing instructions

- All tests live in `main_test.go`; table-driven tests are the local idiom.
- Tests never touch the real Codex CLI or the user's real config:
  `useTempConfig` points `AICMD_CONFIG` at a `t.TempDir()` path, and
  `AICMD_CODEX_BIN` can point at a fake script to test the provider shell-out
  without burning quota. Use these env overrides (`AICMD_CONFIG`,
  `AICMD_CODEX_BIN`) when adding tests for provider or config behaviour.

## Conventions

- Standard `gofmt` Go style; terse, comment-where-nonobvious. Match the
  existing tone — comments explain *why* (e.g. why the prompt goes via stdin,
  why fstat isn't enough for TTY detection), not *what*.
- Error handling: plain wrapped errors (`fmt.Errorf` with `%w` where useful),
  no panic paths; `main` prints `aicmd: <err>` and exits 1.
- CLI flags: single dash is for one-letter short forms (`-m`, `-v`, `-h`),
  double dash for long forms (`--verbose`, `--version`). Go's `flag` package
  treats `-flag` and `--flag` alike, so `checkFlagDashes` in `main.go`
  enforces the convention before parsing. Every new flag must follow it.
- Config additions go through `configKeys` in `config.go` and need both
  `parseValue` (file) and `setValue` (CLI, validated) arms, plus tests.
- The `-m` flag and the `model` config key share one spec string format:
  `provider/model/thinking`, validated in `provider.go`.

## Architecture decision records (ADRs)

Design choices with lasting effect are logged in `docs/adr/`, one dated file
per decision. **Read these before changing behaviour they cover:**

- Never execute the generated command (the review-at-prompt step is the
  product; no auto-Enter/`--yes` mode).
- Zero dependencies, stdlib only.
- Always inject into the terminal; print fallback is automatic, not
  configurable.
- Codex CLI as the only provider; `Provider` interface + spec string is the
  seam for adding more.
- One string for provider/model/thinking.
- Tag-triggered releases + curl-pipe installer.

If you make a new lasting design choice, add a new ADR (paragraph or two,
decision + why + guardrails, no template). Reverse a decision with a new ADR;
never edit old ones.

## Release and deployment

Releases are tag-triggered: pushing a `v*` tag runs
`.github/workflows/release.yml`, which builds the four
`darwin/linux × amd64/arm64` targets, packages `aicmd_<os>_<arch>.tar.gz` +
`checksums.txt`, and creates a GitHub release. `install.sh` consumes those
assets — keep asset names and the `checksums.txt` format compatible with it,
or version them together. The binary version is injected at build time via
`-ldflags "-X main.version=<tag>"`.

## Security considerations

- The generated command is never executed by `aicmd` — do not add a path that
  runs it (ADR-guarded).
- Codex is invoked with `-s read-only`, `--ephemeral`,
  `--ignore-user-config`, and the prompt is passed via **stdin** (`-`), never
  as an argv word, so it isn't exposed in the process list.
- The user prompt is embedded in an LLM prompt that includes cwd and shell;
  treat generated output as untrusted input — it is cleaned by `cleanCommand`
  and always lands at the user's prompt for review, never in a shell.
- The binary is `curl | sh`-installed onto arbitrary machines; supply-chain
  surface is why dependencies are banned.
- Codex stderr (quota, auth failures) is relayed verbatim with a
  `codex login` hint on auth-looking errors.
