# Native Anthropic stream for thinking logs

The `claude-api` provider uses Anthropic's native Messages streaming endpoint
instead of its OpenAI compatibility layer. Anthropic documents that the
compatibility layer does not return thinking output, while the native stream
exposes summarized `thinking_delta` events needed by `-x`. The implementation
uses only the Go standard library, keeps prompts in the HTTP request body, and
continues to pass answer text through `cleanCommand` without executing it.

Current Claude models use adaptive thinking and `output_config.effort`.
Haiku 4.5 and other 4.5 model IDs use legacy extended thinking; their effort
levels map to bounded budgets below `max_tokens`, starting at the API's minimum
1,024-token budget for `low`.
