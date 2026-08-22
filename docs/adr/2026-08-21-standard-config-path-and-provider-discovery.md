# Standard config path and provider discovery

2026-08-21

The config file lives at `$XDG_CONFIG_HOME/aicmd.toml` when that variable is
an absolute path, falling back to `~/.config/aicmd.toml`. The installer and
binary use the same rule. The bespoke `AICMD_CONFIG` override is removed so a
small CLI has one predictable config location built from the standard Unix
config-directory convention.

Provider executables are resolved by name through `PATH`. The
`AICMD_CODEX_BIN`, `AICMD_AGY_BIN`, and `AICMD_CLAUDE_BIN` overrides are
removed; tests prepend fake executables to `PATH` instead. This keeps testing
isolated without making test seams part of the public interface.
