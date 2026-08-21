# claude provider strips ANTHROPIC_API_KEY

2026-08-21

Reverses the "documented in README, not worked around in code" footgun
line in `2026-08-21-agy-and-claude-providers.md`.

Claude Code has two auth sources: the OAuth login (`claude auth login`,
the user's claude.ai subscription) and the `ANTHROPIC_API_KEY` environment
variable. The env var wins when set — by Anthropic's design, so CI can use
metered keys. Since aicmd's children inherit the shell environment, a user
who exports the variable for other tooling gets silently rerouted from
their subscription to that key's billing identity; a dead key fails every
run with `Credit balance is too low`, which looks like an aicmd bug.

aicmd's premise is piggybacking on each provider CLI's *own* auth — never
API keys. So the claude provider deletes `ANTHROPIC_API_KEY` from the
child's environment, and claude always falls back to its OAuth login. If a
metered-key mode is ever wanted, it should arrive as an explicit opt-in
(e.g. a config key), not as ambient env leakage.
