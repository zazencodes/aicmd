# Local OpenAI-compatible providers

2026-08-22

`aicmd` supports Ollama and llama.cpp as explicit providers over their
OpenAI-compatible Chat Completions endpoints. Explicit provider names preserve
clear model specs and allow independent defaults, credentials, and future
provider behavior while sharing the existing official OpenAI Go SDK transport.
The providers connect to already-running servers and never install runtimes,
download models, or manage server processes.

Ollama defaults to `http://127.0.0.1:11434/v1/` and llama.cpp defaults to
`http://127.0.0.1:8080/v1/`. Provider-scoped `[ollama]` and `[llama]`
`local_url` settings may override them. Credentials remain outside the config
file in optional `OLLAMA_API_KEY` and `LLAMA_API_KEY` environment variables.
Ollama receives its supported reasoning effort field; llama.cpp accepts only
the `none` effort in `aicmd` because reasoning controls are not portable across
its models and templates.
