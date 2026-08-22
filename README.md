# aicmd

Turn plain English into a shell command without leaving your terminal.

```console
>>> aicmd spin down the app on 8080
pids=$(lsof -ti tcp:8080); [ -z "$pids" ] || kill $pids

>>> aicmd list js files recursively by date modified
find . -type f -name '*.js' -print0 | xargs -0 stat -f '%m %N' | sort -n
```

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/zazencodes/aicmd/main/install.sh | sh
```

MacOS and Linux are supported.

## How it works

`aicmd` is very simple. It finds the best terminal command for your prompt.

The generated command appears on a new line, ready to send. You can review, modify and run it as you like.

It's powered by the CLI that you already pay for: Codex, Claude Code or Antigravity.

Under the hood, your `aicmd` request is dynamically injected into the following prompt, which is passed to the underlying LLM:

```
You convert natural language into a single shell command.

Environment:
- OS: <os>
- arch: <arch>
- shell: <shell>
- cwd: <cwd>

Rules:
- Output ONE single-line shell command and nothing else.
- No markdown, no backticks, no explanation, no leading `$` prompt.
- The command must run as-is in the environment above.

Request: <your request>
```

## Why aicmd

- **Stay in the terminal.** Move faster. Use your mouse less.
- **Use the AI access you already pay for.** No API keys needed.


## Usage

```sh
aicmd <description of command...>
```

Flags:

| Flag | Meaning |
| --- | --- |
| `-m <spec>`, `--model <spec>` | model spec override: `provider/model/effort` (e.g. `codex/gpt-5.6-terra/low`) |
| `-x`, `--verbose` | show the prompt sent to the model and stream the model's thinking to stderr |
| `-v`, `--version` | print version |
| `-h`, `--help` | print usage |

The generated command is placed at your prompt for review. When output is redirected, e.g. with a pipe command, the `aicmd` result is printed instead of being inserted into the terminal.

See the [usage guide](docs/usage.md) for a more detailed guide on input forms, flag placement, terminal injection, pipelines, provider errors, and safety behavior.

## Configuration

The installer creates a documented starting config in `~/.config/aicmd.toml`

```toml
model = "codex/gpt-5.6-terra/none"   # provider/model/effort
clipboard = false                   # also copy the command to the clipboard
```

Manage it with the `config` subcommand:

```
aicmd config list                            show all settings
aicmd config get model                       print one setting
aicmd config set model codex/gpt-5.6-terra/medium
aicmd config set clipboard on
```

## Requirements

- macOS or Linux (amd64/arm64). On modern Linux, automatic insertion into
  the shell prompt may be disabled by the kernel; `aicmd` falls back to
  printing the command. See [docs/portability.md](docs/portability.md) for
  platform support notes

- At least one supported provider CLI, installed and authenticated:
  [Codex CLI](https://github.com/openai/codex) (`codex login`), `agy`
  (Google Antigravity / Gemini), or `claude` (Claude Code,
  `claude auth login`). `aicmd` uses the CLI's own authenticated session.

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

## Documentation

- [Usage guide](docs/usage.md) — prompts, flags, output behavior, safety, and
  provider troubleshooting
- [Configuration guide](docs/configuration.md) — settings, model specs,
  provider differences, clipboard support, and config file format
- [Platform support](docs/portability.md) — terminal injection behavior on
  macOS, Linux, and Windows
- [Architecture decision records](docs/adr/README.md) — lasting design
  decisions and repository guardrails
- [Modular provider architecture](docs/modular-providers-spec.md) — the
  implemented design specification for provider integrations
