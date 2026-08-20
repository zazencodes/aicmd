# Zero dependencies: Go stdlib only

2026-08-20

`aicmd` uses only the Go standard library, and that is a hard constraint, not
a preference. The binary is installed via `curl | sh` onto arbitrary
machines, so every dependency is supply-chain surface and upgrade churn for
no user-visible gain. Two consequences worth knowing before reaching for a
module: terminal interaction (`TIOCSTI`, `TIOCGETA`) is done with raw
`syscall` ioctls rather than `x/term`, and the config file is parsed with a
hand-rolled minimal TOML subset (`key = value`, quoted strings, booleans,
`#` comments) rather than a TOML library — the schema is two keys, so a full
parser would be pure weight. If a future need genuinely exceeds the stdlib,
record it here before adding the dependency.
