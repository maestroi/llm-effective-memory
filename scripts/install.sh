#!/usr/bin/env bash
# Install project-local agent memory into the current Git repository.
# Safe and idempotent. Does not overwrite existing instruction files;
# it only updates the delimited agent-memory section.
set -euo pipefail

log() { printf 'agent-memory: %s\n' "$*"; }
die() { printf 'agent-memory: %s\n' "$*" >&2; exit 1; }

TARGET="$(git rev-parse --show-toplevel 2>/dev/null)" || die "run this from inside a Git repository"
SOURCE="$(cd "$(dirname "$0")/.." && pwd)"

INSTRUCTIONS=1
MCP_CONFIG=0
SKIP_BUILD=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-instructions) INSTRUCTIONS=0; shift ;;
    --mcp-config) MCP_CONFIG=1; shift ;;
    --skip-build) SKIP_BUILD=1; shift ;;
    -h|--help)
      cat <<'EOF'
Usage: scripts/install.sh [--mcp-config] [--no-instructions] [--skip-build]

Run from the target Git repository (or any subdirectory).

  --mcp-config       also write .mcp.json, .cursor/mcp.json, .codex/config.toml
  --no-instructions  skip AGENTS.md / CLAUDE.md / Cursor rule updates
  --skip-build       use agent-memory / memory-mcp already on PATH
EOF
      exit 0
      ;;
    *) die "unknown flag $1" ;;
  esac
done

BIN=""
if [[ "$SKIP_BUILD" -eq 0 && -f "$SOURCE/go.mod" ]]; then
  mkdir -p "$TARGET/.agent/bin"
  log "building agent-memory into $TARGET/.agent/bin"
  (cd "$SOURCE" && go build -o "$TARGET/.agent/bin/agent-memory" ./cmd/memory-mcp)
  BIN="$TARGET/.agent/bin/agent-memory"
  if command -v go >/dev/null 2>&1; then
    GOBIN="$(go env GOPATH)/bin"
    mkdir -p "$GOBIN"
    cp "$BIN" "$GOBIN/agent-memory"
    cp "$BIN" "$GOBIN/memory-mcp"
    log "installed $GOBIN/agent-memory"
  fi
elif command -v agent-memory >/dev/null 2>&1; then
  BIN="$(command -v agent-memory)"
elif command -v memory-mcp >/dev/null 2>&1; then
  BIN="$(command -v memory-mcp)"
else
  die "agent-memory binary not found; install Go or pass --skip-build after go install"
fi

INIT_ARGS=(init --root "$TARGET")
if [[ "$INSTRUCTIONS" -eq 1 ]]; then
  INIT_ARGS+=(--instructions)
fi
if [[ "$MCP_CONFIG" -eq 1 ]]; then
  INIT_ARGS+=(--mcp-config)
fi

log "initializing $TARGET"
"$BIN" "${INIT_ARGS[@]}"
log "done. Run: $BIN onboard"
log "then paste the prompt into Claude Code, Cursor, or Codex."
