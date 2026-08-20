# Tag-triggered releases and a curl-pipe installer

2026-08-20

Releases are deliberately boring: pushing a `v*` tag runs one GitHub Actions
job (only `actions/checkout` and `actions/setup-go`, no third-party release
tooling, no GoReleaser) that builds the four `darwin/linux × amd64/arm64`
targets, packages each as `aicmd_<os>_<arch>.tar.gz`, generates
`checksums.txt`, and creates the GitHub release. `install.sh` resolves the
latest release, verifies SHA-256 against `checksums.txt`, and installs to
`${PREFIX:-$HOME/.local/bin}`.

The repo started private by choice, and the installer is built so flipping it
public later requires no code changes: while private it authenticates with
`gh` or `GH_TOKEN`/`GITHUB_TOKEN` against the assets API; once public, the
anonymous `curl` path works unchanged. Keep releases asset-compatible with
what `install.sh` expects (asset names, `checksums.txt` format) or version
them together.
