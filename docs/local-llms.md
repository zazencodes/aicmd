# Local LLMs

`aicmd` supports local models served by Ollama or llama.cpp. Both providers
use the OpenAI-compatible Chat Completions API through the same official
OpenAI Go SDK as the hosted API providers. `aicmd` connects to an existing
server; it does not install a runtime, download a model, or start a server.

## Ollama

Ollama is the simplest default for running and managing several local models.
Install Ollama and start its server if it is not already running.

```sh
ollama serve
```

In another terminal, pull Gemma 4 and select it by its Ollama name.

```sh
ollama pull gemma4:e2b
aicmd -m ollama/gemma4:e2b/none list files larger than 1 GB
aicmd config set model ollama/gemma4:e2b/none
```

The built-in endpoint is `http://127.0.0.1:11434/v1/`. Ollama's compatible
API accepts `none`, `low`, `medium`, and `high` reasoning effort values. Exact
support still depends on the selected model.

## llama.cpp

For a broadly accessible starting point, have llama.cpp download and serve
Gemma 4 E2B with a short API alias.

```sh
llama-server \
  -hf ggml-org/gemma-4-E2B-it-GGUF:Q4_0 \
  --alias gemma-4-e2b-it
```

The default server exposes its compatible API at
`http://127.0.0.1:8080/v1/`. The middle field in the aicmd model spec must
match the alias passed to `llama-server`:

```sh
aicmd -m llama/gemma-4-e2b-it/none find directories using the most disk space
aicmd config set model llama/gemma-4-e2b-it/none
```

Without `--alias`, llama.cpp uses the GGUF file path as its API model ID. File
paths and Hugging Face repository IDs contain `/`, which conflicts with
aicmd's `provider/model/effort` syntax. Always give models used by aicmd a
slash-free alias.

For a stronger but substantially more demanding coding model, GLM-4.7-Flash
is also available from llama.cpp's GGUF collection:

```sh
llama-server \
  -hf ggml-org/GLM-4.7-Flash-GGUF:Q4_K_M \
  --alias glm-4.7-flash

aicmd -m llama/glm-4.7-flash/none list files larger than 1 GB
```

The `llama` provider accepts only `none` as its effort value. Reasoning
controls vary by model and chat template in llama.cpp, so `aicmd` does not
send a `reasoning_effort` field to this provider.

## Custom endpoints

Override each provider independently in `~/.config/aicmd.toml`:

```toml
[ollama]
local_url = "http://ollama.internal:11434/v1/"

[llama]
local_url = "https://llama.internal/v1/"
```

The same settings can be managed from the CLI:

```sh
aicmd config set ollama.local_url http://ollama.internal:11434/v1/
aicmd config get ollama.local_url
aicmd config set llama.local_url https://llama.internal/v1/
```

The URL must begin with `http://` or `https://` and should include the `/v1/`
path exposed by the server. A model override changes only the model spec; it
does not change the configured endpoint.

## Authentication

Localhost servers normally require no authentication. If a proxy or remote
deployment requires a bearer token, export the variable belonging to that
provider:

```sh
export OLLAMA_API_KEY=...
export LLAMA_API_KEY=...
```

Credentials cannot be stored in `aicmd.toml` or passed through an `aicmd`
flag. When the variable is absent, `aicmd` sends a harmless placeholder bearer
value because OpenAI-compatible clients and servers commonly expect the
header even when they do not validate it.

Keep unauthenticated servers bound to loopback. If a server is reachable over
a network, put authentication and transport security in front of it and use
an `https://` endpoint.

## Troubleshooting

If `aicmd` cannot connect, first call the models endpoint directly:

```sh
curl http://127.0.0.1:11434/v1/models
curl http://127.0.0.1:8080/v1/models
```

A connection refusal usually means the runtime is not running or is listening
on a different address. A model-not-found response means the server is
reachable but the middle field of the model spec does not match a loaded or
installed model. Use `aicmd --verbose` to see the effective model, prompt, and
streamed provider output.
