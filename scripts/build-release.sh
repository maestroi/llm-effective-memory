#!/usr/bin/env bash
# Cross-compile agent-memory archives into dist/.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
LDFLAGS="-s -w -X github.com/maestroi/llm-effective-memory/internal/mcp.Version=${VERSION}"
OUT="${OUT:-$ROOT/dist}"

rm -rf "$OUT"
mkdir -p "$OUT"

targets=(
  darwin/arm64
  darwin/amd64
  linux/amd64
  linux/arm64
  windows/amd64
)

for target in "${targets[@]}"; do
  goos="${target%/*}"
  goarch="${target#*/}"
  ext=""
  [[ "$goos" == windows ]] && ext=".exe"
  name="agent-memory_${goos}_${goarch}"
  work="$OUT/tmp/${name}"
  mkdir -p "$work"
  echo "building ${name} (${VERSION})"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -trimpath -ldflags "$LDFLAGS" -o "${work}/agent-memory${ext}" ./cmd/memory-mcp
  tar -C "$work" -czf "${OUT}/${name}.tar.gz" "agent-memory${ext}"
done

rm -rf "$OUT/tmp"

(
  cd "$OUT"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum *.tar.gz > checksums.txt
  else
    shasum -a 256 *.tar.gz > checksums.txt
  fi
)

echo "wrote $OUT (version ${VERSION})"
ls -1 "$OUT"
