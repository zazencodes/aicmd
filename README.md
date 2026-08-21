# aicmd

Turn plain English into a shell command, right at your prompt.

```console
$ aicmd list js files recursively
$ find . -name "*.js" -type f          ← appears at your prompt, press Enter
```

> **Video demo coming soon.**
>
> <!-- Replace this block with the demo embed or thumbnail link. -->

`aicmd` gives you the command without breaking your flow. It sends your
request through an AI coding CLI you already use—Codex, Claude Code, or
Google Antigravity—then places the result on your command line for review.

There is no API key to create and no separate per-token API bill. `aicmd`
uses each provider CLI's existing authentication, so it works with the access
you already have there, subject to that provider's plan and usage limits.

The generated command is never executed for you. It appears at your prompt
as editable text. Read it, change it, then press Enter when you are ready.

## Why aicmd

- **Use the AI access you already pay for.** No second account, API key, or
  usage bill to manage.
- **Stay in the terminal.** Ask for a command in plain English and get it on
  the next prompt, ready to edit.
- **Keep control.** The model proposes a command; you decide whether it runs.
- **Choose your provider.** Switch between Codex, Google Antigravity, and
  Claude Code with one model setting.

Clipboard output is also available as an opt-in setting.

## Requirements

- macOS or Linux (amd64/arm64) — on Linux, terminal injection needs
  `dev.tty.legacy_tiocsti=1`; see
  [docs/portability.md](docs/portability.md) for platform support notes
- At least one supported provider CLI, installed and authenticated:
  [Codex CLI](https://github.com/openai/codex) (`codex login`), `agy`
  (Google Antigravity / Gemini), or `claude` (Claude Code,
  `claude auth login`). `aicmd` uses the CLI's own authenticated session.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/zazencodes/aicmd/main/install.sh | sh
```

Installs to `${PREFIX:-$HOME/.local/bin}` and verifies SHA-256 against the
release's `checksums.txt`.

> **While this repo is private**, the installer needs an authenticated `gh`
> CLI or `GH_TOKEN`/`GITHUB_TOKEN` exported with repo read access:
>
> ```sh
> GH_TOKEN=$(gh auth token) curl -fsSL https://raw.githubusercontent.com/zazencodes/aicmd/main/install.sh | sh
> ```
>
> Once the repo is public, the plain anonymous one-liner above works as-is.

## Usage

```
aicmd <prompt words...>   generate a command, inject it into the terminal
... | aicmd               read the prompt from stdin when no args are given
```

Flags:

| Flag | Meaning |
| --- | --- |
| `-m <spec>`, `--model <spec>` | model spec override: `provider/model/thinking` (e.g. `codex/gpt-5.6-terra/medium`) |
| `-x`, `--verbose` | show the prompt sent to the model and stream the model's thinking to stderr |
| `-v`, `--version` | print version |
| `-h`, `--help` | print usage |

Notes:

- Flags may appear before or after prompt words. Use `--` when prompt text
  should contain something that looks like a recognized flag.
- Injection is auto-disabled (falls back to printing) when stdout is not a
  TTY, so `aicmd ... | xargs ...` and friends are safe.
- If terminal injection fails (no controlling terminal, `TIOCSTI` blocked),
  the command is printed instead, with a one-line notice.
- Injection is deferred: a detached helper re-exec waits for your shell's
  line editor to activate, then types the command into it. Bytes queued
  before ZLE/readline starts are mangled by prompt frameworks (p10k redraws
  typeahead above the prompt), so the command must arrive *after* aicmd
  exits. On-screen you'll see the text pop in a split second after the
  prompt returns.
- This "always inject" behaviour is a deliberate design choice — see
  [docs/adr/2026-08-20-always-inject-into-terminal.md](docs/adr/2026-08-20-always-inject-into-terminal.md).
- Provider errors (auth, usage limits) are relayed verbatim, with a
  re-login hint on auth failures.
- Provider replies must contain exactly one command line. Ambiguous replies
  and replies containing terminal control characters are rejected rather
  than injected.
- `AICMD_CODEX_BIN`, `AICMD_AGY_BIN`, `AICMD_CLAUDE_BIN` override the
  provider binary paths.
- aicmd never uses API keys — each provider runs under its own CLI's
  authentication. The claude provider strips `ANTHROPIC_API_KEY` from the
  child environment so claude always uses its OAuth login even if you
  export a key for other tools.

## Configuration

Config lives at `~/.config/aicmd.toml` (override the path with
`AICMD_CONFIG`). Two keys:

```toml
model = "codex/gpt-5.6-terra/none"   # provider/model/thinking
clipboard = false                   # also copy the command to the clipboard
```

Both have defaults (`model` as above, `clipboard` off), so the file is
optional. Manage it with the `config` subcommand:

```
aicmd config list                            show all settings
aicmd config get model                       print one setting
aicmd config set model codex/gpt-5.6-terra/medium
aicmd config set clipboard on
```

The spec is `provider/model/thinking`. Models and thinking levels are
provider-specific — the thinking level is validated against the provider
you name:

| Provider | Models (2nd component) | Thinking levels (3rd component) |
| --- | --- | --- |
| `codex` | `gpt-5.6-terra` (aicmd's default), `gpt-5.6-luna`, … | `none`, `low`, `medium`, `high`, `xhigh`, `max` |
| `agy` | `gemini-3.7-flash-high`, `gemini-3.7-flash-medium`, `gemini-3.7-flash-low`, `gemini-3.6-flash-high`, `gemini-3.6-flash-medium`, `gemini-3.6-flash-low`, `gemini-3.5-flash-high`, `gemini-3.5-flash-medium`, `gemini-3.5-flash-low`, `gemini-3.1-pro-high`, `gemini-3.1-pro-low`, `claude-sonnet-4-6`, `claude-opus-4-6-thinking`, `gpt-oss-120b-medium` | `low`, `medium`, `high` |
| `claude` | aliases `haiku`, `sonnet`, `opus`, `fable`, or a full name like `claude-haiku-4-5-20251001` | `low`, `medium`, `high`, `xhigh`, `max` |

Notes:

- Model catalogs drift as the CLIs add releases. `agy models` prints agy's
  current list; codex accepts any `-m` string and validates it server-side
  (the two above are the ones aicmd is tested against); claude's aliases
  always track the latest release of each tier.
- agy's Gemini model names carry their own effort suffix
  (`gemini-3.5-flash-low` vs `-high`) in addition to the thinking level.
- Examples: `codex/gpt-5.6-terra/medium`, `agy/gemini-3.5-flash-low/low`,
  `claude/haiku/high`.

The `-m` flag takes the same spec string and overrides the configured
`model` for one run. Clipboard uses the first available of
`pbcopy`, `wl-copy`, `xclip`, `xsel`.

## How it works

`aicmd` builds a strict prompt (your OS, arch, `$SHELL`, and cwd, plus a
"one single-line command, no markdown" contract) and hands it to the
configured provider. Each provider is one file behind a small registry
(`provider.go`) and owns its own transport: codex runs
`codex exec ... -o <tmpfile> -` with the prompt on stdin, agy runs in
stream-json print mode with the prompt as a stdin NDJSON envelope, and
claude runs `claude -p --output-format stream-json` with the prompt on
stdin. The prompt never appears in any provider's argv.

The first non-empty, non-fence line of the reply becomes the command. A
detached re-exec of `aicmd` waits for the shell's line editor to go into raw
mode, joins the terminal's foreground process group (macOS requires this for
`TIOCSTI`), and pushes the command into the input queue one byte at a time.

## Development

Zero dependencies, Go 1.24 stdlib only.

```sh
make build       # build ./aicmd
make test        # unit tests
make vet         # go vet
make build-all   # cross-compile all 4 targets into dist/
```

Releases are tag-triggered (`.github/workflows/release.yml`): pushing a `v*`
tag builds the 4 targets, packages `aicmd_<os>_<arch>.tar.gz` +
`checksums.txt`, and creates a GitHub release.
