# Requirements

`aicmd` needs a supported operating system and one source of model inference.
Inference can come from an authenticated agent CLI, a hosted API, or a local
LLM server. Only the option you choose needs to be installed or configured.

## Platform

Prebuilt releases support macOS and Linux on amd64 and arm64.

On macOS, `aicmd` can place the generated command directly at the shell prompt.
On modern Linux systems, the kernel may disable the ioctl used for automatic
prompt insertion. When it is unavailable, command generation still works and
`aicmd` prints the command instead. See [Platform support](portability.md) for
the full behavior and Linux setting.

Windows is not currently supported.

## Inference options

Choose one of the following. The model is selected with the shared
`provider/model/effort` format described in the
[configuration guide](configuration.md#model-specs).

### Agent CLI

This route reuses an agent CLI and its existing authenticated session. Install
and sign in to at least one supported CLI, and ensure its executable is on
`PATH`:

| Provider | Requirement |
| --- | --- |
| `codex` | [Codex CLI](https://github.com/openai/codex), authenticated with `codex login` |
| `agy` | Google Antigravity CLI (`agy`), installed and authenticated |
| `claude` | Claude Code, authenticated with `claude auth login` |

For example:

```sh
aicmd -m codex/gpt-6.2-sol/low list the ten largest files
```

CLI inference is useful when the CLI is already part of a subscription or
workflow. It does launch the agent process for every request, so a direct API
can have lower startup latency.

### Hosted API

This route does not require a provider CLI. It requires network access and the
environment variable for the selected service:

| Provider | Requirement |
| --- | --- |
| `openai-api` | `OPENAI_API_KEY` |
| `gemini-api` | `GEMINI_API_KEY` |
| `claude-api` | `ANTHROPIC_API_KEY` |

The recommended setup uses `OPENAI_API_KEY` with GPT-6 Luna and reasoning
effort set to `none`.

```sh
export OPENAI_API_KEY='your-openai-api-key'
aicmd config set model openai-api/gpt-6-luna/none
aicmd list the ten largest files
```

API use is billed by the provider. Keys are read only from the environment;
`aicmd` does not accept them in its config file or flags.

### Local or self-hosted LLM

This route requires an already-running OpenAI-compatible server and a model
capable enough to reliably return a single shell command. `aicmd` connects to
the server but does not install a runtime, download a model, or start it.

| Provider | Default endpoint | Requirement |
| --- | --- | --- |
| `ollama` | `http://127.0.0.1:11434/v1/` | Ollama running with the selected model installed |
| `llama` | `http://127.0.0.1:8080/v1/` | `llama-server` running with a slash-free model alias |

With Ollama running, pull Gemma 4 and use it for a request.

```sh
ollama pull gemma4:e2b
aicmd -m ollama/gemma4:e2b/none list the ten largest files
```

Local inference avoids hosted API charges, but speed and command quality depend
on the model and hardware. Remote endpoints and optional bearer tokens are also
supported. See [Local LLMs](local-llms.md) for setup, model aliases, endpoint
overrides, and authentication.

## Building from source

Building `aicmd` requires Go 1.24. Runtime installations from a prebuilt release
do not require Go.
