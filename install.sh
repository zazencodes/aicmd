#!/bin/sh
# aicmd installer — https://github.com/zazencodes/aicmd
#
#   curl -fsSL https://raw.githubusercontent.com/zazencodes/aicmd/main/install.sh | sh
#
# An authenticated `gh` CLI or GH_TOKEN / GITHUB_TOKEN is also supported.
set -eu

REPO="zazencodes/aicmd"
PREFIX="${PREFIX:-$HOME/.local/bin}"
TOKEN="${GH_TOKEN:-${GITHUB_TOKEN:-}}"

say()  { printf '%s\n' "$*"; }
warn() { printf 'install: warning: %s\n' "$*" >&2; }
die()  { printf 'install: error: %s\n' "$*" >&2; exit 1; }

# curl_get URL — authenticated when a token is available.
curl_get() {
	if [ -n "$TOKEN" ]; then
		curl -fsSL -H "Authorization: Bearer $TOKEN" "$@"
	else
		curl -fsSL "$@"
	fi
}

# --- detect platform ------------------------------------------------------
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$OS" in
	darwin|linux) ;;
	*) die "unsupported OS: $OS" ;;
esac
ARCH=$(uname -m)
case "$ARCH" in
	x86_64|amd64)  ARCH=amd64 ;;
	arm64|aarch64) ARCH=arm64 ;;
	*) die "unsupported architecture: $(uname -m)" ;;
esac
ASSET="aicmd_${OS}_${ARCH}.tar.gz"

# --- resolve latest release ----------------------------------------------
RELEASE_JSON=""
if command -v gh >/dev/null 2>&1; then
	TAG=$(gh release view -R "$REPO" --json tagName -q .tagName) \
		|| die "could not read latest release via gh"
else
	command -v curl >/dev/null 2>&1 || die "curl is required"
	RELEASE_JSON=$(curl_get "https://api.github.com/repos/$REPO/releases/latest") \
		|| die "could not fetch latest release (repo private? install gh or set GH_TOKEN)"
	TAG=$(printf '%s' "$RELEASE_JSON" | tr ',' '\n' | grep '"tag_name"' | head -1 | cut -d'"' -f4)
fi
[ -n "${TAG:-}" ] || die "could not determine latest release tag"
say "installing aicmd $TAG ($OS/$ARCH)"

# --- download -------------------------------------------------------------
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

if command -v gh >/dev/null 2>&1; then
	gh release download -R "$REPO" -p "$ASSET" -p checksums.txt -D "$TMP" --clobber \
		|| die "download failed via gh"
else
	[ -n "$RELEASE_JSON" ] || RELEASE_JSON=$(curl_get "https://api.github.com/repos/$REPO/releases/latest")
	download_asset() {
		name=$1
		id=$(printf '%s' "$RELEASE_JSON" | tr '{}' '\n' \
			| grep "\"name\": *\"$name\"" \
			| grep -o '"id": *[0-9][0-9]*' | head -1 \
			| grep -o '[0-9][0-9]*')
		[ -n "$id" ] || die "asset not found in release $TAG: $name"
		if [ -n "$TOKEN" ]; then
			curl -fsSL -H "Authorization: Bearer $TOKEN" -H "Accept: application/octet-stream" \
				-o "$TMP/$name" "https://api.github.com/repos/$REPO/releases/assets/$id" \
				|| die "download failed: $name"
		else
			curl -fsSL -H "Accept: application/octet-stream" \
				-o "$TMP/$name" "https://api.github.com/repos/$REPO/releases/assets/$id" \
				|| die "download failed: $name"
		fi
	}
	download_asset "$ASSET"
	download_asset checksums.txt
fi

# --- verify checksum ------------------------------------------------------
cd "$TMP"
WANT=$(grep "  $ASSET\$" checksums.txt | awk '{print $1}')
[ -n "$WANT" ] || die "no checksum found for $ASSET in checksums.txt"
if command -v sha256sum >/dev/null 2>&1; then
	GOT=$(sha256sum "$ASSET" | awk '{print $1}')
elif command -v shasum >/dev/null 2>&1; then
	GOT=$(shasum -a 256 "$ASSET" | awk '{print $1}')
else
	warn "no sha256 tool found; skipping checksum verification"
	GOT="$WANT"
fi
[ "$GOT" = "$WANT" ] || die "checksum mismatch for $ASSET"

# --- install --------------------------------------------------------------
tar -xzf "$ASSET" || die "failed to extract $ASSET"
mkdir -p "$PREFIX"
if ! install -m 0755 aicmd "$PREFIX/aicmd" 2>/dev/null; then
	cp aicmd "$PREFIX/aicmd"
	chmod 0755 "$PREFIX/aicmd"
fi
say "installed $PREFIX/aicmd ($TAG)"

# --- default configuration -----------------------------------------------
case "${XDG_CONFIG_HOME:-}" in
	/*) CONFIG_DIR=$XDG_CONFIG_HOME ;;
	*)  CONFIG_DIR=$HOME/.config ;;
esac
CONFIG_FILE=$CONFIG_DIR/aicmd.toml

if [ -e "$CONFIG_FILE" ] || [ -L "$CONFIG_FILE" ]; then
	say "found existing config at $CONFIG_FILE (preserved)"
else
	mkdir -p "$CONFIG_DIR"
	cat <<'EOF' > "$CONFIG_FILE"
# aicmd configuration
# Docs: https://github.com/zazencodes/aicmd/blob/main/docs/configuration.md

# Model spec: provider/model/effort
# Supported providers: codex, agy, claude, openai-api, gemini-api, claude-api,
# ollama, llama
model = "openai-api/gpt-5.6-luna/none"

# Also copy generated commands to the system clipboard
clipboard = false
EOF
	say "created default config at $CONFIG_FILE"
fi

case ":$PATH:" in
	*":$PREFIX:"*) ;;
	*) warn "$PREFIX is not on your PATH" ;;
esac
if ! command -v codex >/dev/null 2>&1 &&
	! command -v agy >/dev/null 2>&1 &&
	! command -v claude >/dev/null 2>&1 &&
	[ -z "${OPENAI_API_KEY:-}${GEMINI_API_KEY:-}${ANTHROPIC_API_KEY:-}" ]; then
	warn "no agent CLI or hosted API key detected — configure a provider before using aicmd"
fi
