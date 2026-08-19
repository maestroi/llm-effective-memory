#!/usr/bin/env bash
# Download the latest GitHub release binary onto PATH.
# Usage: scripts/install-github.sh [vX.Y.Z]
set -euo pipefail

REPO="${REPO:-maestroi/llm-effective-memory}"
PREFIX="${PREFIX:-}"
if [[ -z "$PREFIX" ]]; then
  if command -v go >/dev/null 2>&1; then
    PREFIX="$(go env GOPATH)/bin"
  else
    PREFIX="$HOME/.local/bin"
  fi
fi

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch="$(uname -m)"
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "unsupported arch: $arch" >&2; exit 1 ;;
esac
case "$os" in
  darwin|linux) ;;
  *) echo "unsupported os: $os" >&2; exit 1 ;;
esac

asset="agent-memory_${os}_${arch}.tar.gz"
if [[ "${1:-}" == v* ]]; then
  url="https://github.com/${REPO}/releases/download/${1}/${asset}"
else
  url="https://github.com/${REPO}/releases/latest/download/${asset}"
fi

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT
echo "downloading $url"
curl -fsSL "$url" -o "${tmpdir}/${asset}"
tar -C "$tmpdir" -xzf "${tmpdir}/${asset}"
mkdir -p "$PREFIX"
install -m 755 "${tmpdir}/agent-memory" "${PREFIX}/agent-memory"
cp "${PREFIX}/agent-memory" "${PREFIX}/memory-mcp"
echo "installed ${PREFIX}/agent-memory"
"${PREFIX}/agent-memory" version
echo "init a project with:  agent-memory init --instructions --mcp-config"
