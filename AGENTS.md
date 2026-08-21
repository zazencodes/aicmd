# aicmd — agent guide

`README.md` covers what the tool does, requirements, usage, configuration,
the "How it works" internals, and the `make` targets. Don't repeat those
here.

## Working rules

- Run `make vet` and `make test` before considering a change done. Both must
  be clean.
- After any change to `.go` files, rebuild the repo-root binary with
  `make build` — `./aicmd` is what the user runs interactively and must
  never be left stale.
- **Zero dependencies, stdlib only** — a hard constraint, see
  `docs/adr/2026-08-20-zero-dependencies-stdlib-only.md`. Config parsing is a
  hand-rolled minimal TOML subset; terminal ioctls use raw `syscall`, not
  `x/term`.

## Testing instructions

- All tests live in `main_test.go`; table-driven tests are the local idiom.
- Tests never touch the real provider CLIs or the user's real config:
  `useTempConfig` points `AICMD_CONFIG` at a `t.TempDir()` path, and each
  provider has a binary override env var (`AICMD_CODEX_BIN`, `AICMD_AGY_BIN`,
  `AICMD_CLAUDE_BIN`) that can point at a fake script to test the shell-out
  without burning quota. Use these hooks when adding tests for provider or
  config behaviour.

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
per decision.

If you make a new lasting design choice, add a new ADR (paragraph or two,
decision + why + guardrails, no template). Reverse a decision with a new ADR;
never edit old ones.

## Guardrails

- The generated command is never executed by `aicmd` — do not add a path
  that runs it (ADR-guarded).
- The user prompt goes to every provider via **stdin** (codex `-`, claude
  piped text, agy a stream-json envelope), never as an argv word, so it
  isn't exposed in the process list. Keep it that way.
- Treat generated output as untrusted input: it is cleaned by `cleanCommand`
  and always lands at the user's prompt for review, never in a shell.
- The release workflow's asset names and `checksums.txt` format are consumed
  by `install.sh` — keep them compatible, or version them together.
- The binary is `curl | sh`-installed onto arbitrary machines; supply-chain
  surface is why dependencies are banned.
