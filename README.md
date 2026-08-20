# aicmd

Natural language → shell command, without leaving your prompt.

```
$ aicmd list js files recursively
$ find . -name "*.js" -type f          ← appears at your prompt, press Enter
```

`aicmd` asks an LLM for the command, **injects it into your terminal's input
buffer** (as if you typed it) **and copies it to the clipboard**, then exits.
It never executes the command itself and never stays interactive — you review
the command and press Enter.

## Requirements

- macOS or Linux (amd64/arm64)
- [Codex CLI](https://github.com/openai/codex) installed and authenticated
  (`codex login`) — `aicmd` piggybacks on `~/.codex/auth.json`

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
aicmd <prompt words...>   generate a command, inject into terminal + clipboard
... | aicmd               read the prompt from stdin when no args are given
```

Flags:

| Flag | Meaning |
| --- | --- |
| `-m <model>` | model to pass through to codex |
| `-p <provider>` | provider to use (default `codex`, the only one for now) |
| `--no-inject` | print only, don't touch the terminal input buffer |
| `--no-clipboard` | skip the clipboard |
| `-v`, `--version` | print version |
| `-h`, `--help` | print usage |

Notes:

- Injection is auto-disabled (falls back to printing) when stdout is not a
  TTY, so `aicmd ... | xargs ...` and friends are safe.
- If terminal injection fails (no controlling terminal, `TIOCSTI` blocked),
  the command is printed instead, with a one-line notice.
- Clipboard uses the first available of `pbcopy`, `wl-copy`, `xclip`, `xsel`.
- Codex errors (auth, usage limits) are relayed verbatim, with a
  `codex login` hint on auth failures.
- `AICMD_CODEX_BIN` overrides the codex binary path — point it at a fake
  script to test without burning quota.

## How it works

`aicmd` builds a strict prompt (your OS, arch, `$SHELL`, and cwd, plus a
"one single-line command, no markdown" contract) and runs:

```
codex exec --ignore-user-config --skip-git-repo-check -s read-only \
           --ephemeral --color never -o <tmpfile> -
```

The first non-empty, non-fence line of the reply is cleaned and pushed into
the controlling terminal via the `TIOCSTI` ioctl, one byte at a time.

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
