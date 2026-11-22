# Configuration guide

The installer creates a starting config file on first install and preserves it
on upgrades. The file and each individual setting remain optional: when either
is absent, `aicmd` uses its built-in defaults.

| Setting | Default | Meaning |
| --- | --- | --- |
| `model` | `openai-api/gpt-6-luna/none` | Provider, model, and reasoning effort |
| `clipboard` | `false` | Also copy every generated command to the clipboard |
| `ollama.local_url` | `http://127.0.0.1:11434/v1/` | Ollama's OpenAI-compatible endpoint |
| `llama.local_url` | `http://127.0.0.1:8080/v1/` | llama.cpp's OpenAI-compatible endpoint |

## Manage settings from the CLI

The `config` subcommand is the safest way to inspect and update settings:

```sh
aicmd config list
aicmd config get model
aicmd config get clipboard
aicmd config set model openai-api/gpt-6-luna/none
aicmd config set clipboard on
aicmd config set ollama.local_url http://server.example:11434/v1/
```

`config list` marks values coming from built-in defaults. `config get` prints
only the value, which is convenient in scripts. `config set` validates the
value before replacing the file and preserves settings that were already
explicitly set.

The `-m` or `--model` flag uses the same model-spec format and takes precedence
for one request. It does not change the config file:

```sh
aicmd -m claude/haiku/high find duplicate filenames
```

Precedence, from highest to lowest, is:

1. `-m` or `--model` for the current request;
2. a value explicitly stored in the config file; and
3. the built-in default.

## Config file

The config path is `$XDG_CONFIG_HOME/aicmd.toml` when `XDG_CONFIG_HOME` is an
absolute path, and `~/.config/aicmd.toml` otherwise. The installer and binary
use the same rule.

On first install, `install.sh` writes a documented file containing the current
defaults. If that path already exists, the installer leaves it untouched.

A complete file looks like this:

```toml
model = "openai-api/gpt-6-luna/none"
clipboard = false

[ollama]
local_url = "http://127.0.0.1:11434/v1/"

[llama]
local_url = "http://127.0.0.1:8080/v1/"
```

The parser intentionally supports only the subset needed by `aicmd`: one
`key = value` per line, the `[ollama]` and `[llama]` tables, blank lines,
`#` comments, quoted strings, and boolean clipboard values. It is not a
general TOML parser. Unknown keys or tables, unquoted string values, malformed
lines, and unsupported values are errors.
The CLI accepts `on`/`off` for booleans; files accept `true`/`false` and also
tolerate `on`/`off`.

## Model specs

A model spec has exactly three slash-separated fields:

```text
provider/model/effort
```

Examples:

```text
# cli
codex/gpt-6.2-sol/low
agy/gemini-3.8-flash/low
claude/haiku/low

# hosted API
openai-api/gpt-6-luna/none
gemini-api/gemini-4-hydrogen/low
claude-api/claude-sonnet-5-5/low

# local
ollama/gemma4:e2b/none
llama/gemma-4-e2b-it/none
```

The provider and effort are validated locally. The provider CLI or its service
validates the model name, since model catalogs change independently of
`aicmd`.

| Provider | Model examples | Effort values accepted by `aicmd` |
| --- | --- | --- |
| `codex` | `gpt-6.2-sol`, `gpt-6.2-astra`, `gpt-6-luna` | `none`, `low`, `medium`, `high`, `xhigh`, `max` |
| `agy` | `gemini-3.8-flash` | `low`, `medium`, `high` |
| `claude` | `haiku`, `sonnet`, `opus` | `low`, `medium`, `high`, `xhigh`, `max` |
| `openai-api` | `gpt-6-luna`, `gpt-6.2-sol`, `gpt-6.2-astra` | `none`, `low`, `medium`, `high`, `xhigh`, `max` |
| `gemini-api` | `gemini-4-hydrogen` | `low`, `medium`, `high` |
| `claude-api` | `claude-sonnet-5-5` | `low`, `medium`, `high`, `xhigh`, `max` |
| `ollama` | any installed Ollama model | `none`, `low`, `medium`, `high` |
| `llama` | a llama.cpp alias such as `gemma-4-e2b-it` | `none` |

Model availability and effort support depend on the provider and model.
For example, the OpenAI API accepts `none` for GPT-6 Luna, and GPT-6.2 Sol
and Astra require `low` or higher. Claude's tier aliases track the release
assigned by Claude Code. Use `agy models` to inspect agy's current catalog.

Use an unsuffixed model ID in an `aicmd` spec such as
`agy/gemini-3.8-flash/low`. `aicmd` passes `gemini-3.8-flash-low` and
`--effort low` to agy. If you supply a model suffix, `aicmd` normalizes it to
the effort in the third field.

## API providers

The OpenAI and Gemini API providers use the official OpenAI Go SDK. Claude
uses Anthropic's native Messages stream because its OpenAI-compatible endpoint
does not return thinking summaries. They can be faster than the CLI providers
because they avoid launching and initializing a full agent for each request.
This is not a latency guarantee: model choice, effort, network conditions, and
service load still matter.

Credentials come only from environment variables:

| Provider | Environment variable |
| --- | --- |
| `openai-api` | `OPENAI_API_KEY` |
| `gemini-api` | `GEMINI_API_KEY` |
| `claude-api` | `ANTHROPIC_API_KEY` |

API keys cannot be stored in `aicmd.toml` or passed through an `aicmd` flag.
For the recommended setup, export your OpenAI API key and select GPT-6 Luna
with reasoning effort set to `none`.

```sh
export OPENAI_API_KEY='your-openai-api-key'
aicmd config set model openai-api/gpt-6-luna/none
```

OpenAI's Responses API receives the selected level as `reasoning.effort`.
Gemini's OpenAI-compatible API maps `reasoning_effort` to its native thinking
level. `aicmd` sends the effort for current Claude models through Anthropic's
`output_config.effort`. The service returns an error when a model does not
support a locally valid level.

With `--verbose`, API providers show the prompt, available thinking summary,
and streamed answer. Gemini requests thought summaries only in verbose mode.
Claude uses adaptive thinking on current models and the minimum 1,024-token
legacy thinking budget on Haiku 4.5 and other 4.5 models when effort is `low`.

Ollama and llama.cpp also use the OpenAI SDK, but connect to local or
self-hosted endpoints and do not require credentials by default. Their URLs
and optional provider-specific API keys are covered in the
[local LLM guide](local-llms.md).

## Clipboard support

Enable clipboard copying with:

```sh
aicmd config set clipboard on
```

`aicmd` uses the first executable it finds in this order:

1. `pbcopy` on macOS;
2. `wl-copy` on Wayland;
3. `xclip` on X11; or
4. `xsel` on X11.

If none is installed, command generation and terminal output still succeed;
the clipboard error is reported separately. Disable copying with
`aicmd config set clipboard off`.
