# agent-memory

Shared, project-local memory for coding agents (Claude Code, Cursor, Codex, and anything else that speaks MCP).

Agents forget across sessions and duplicate expensive investigation. This repository gives them a small SQLite database of durable project knowledge — decisions, constraints, handoffs — without stuffing history into every prompt.

**Shared memory should be retrieved selectively. It should not be automatically injected into every agent prompt.**

## What this solves

- Multiple agents working in the same repo can leave durable notes for each other.
- A later session can search for a retry policy, an integration quirk, or yesterday's handoff instead of rediscovering it.
- Search returns compact summaries. The agent fetches a full record only when a hit matters.
- Task claims are a lightweight "I am in this file" signal, not a lock service.

## What this does not try to solve

- It is not a vector database, embedding pipeline, or "AI memory platform."
- It does not store conversation history, chain-of-thought, or source code.
- It is not a project manager, issue tracker, or orchestration layer.
- It does not talk to the network. There is no account, UI, or cloud service.
- Global cross-repo memory is a possible later addition (`~/.agent-memory/global.db`) and is unused in v1.

Repository state and explicit user instructions always beat memory.

## Architecture

```text
agent  --MCP stdio-->  agent-memory mcp
                           |
                           v
                    <repo>/.agent/memory.db
                    SQLite WAL + FTS5
```

- One Go binary: MCP server + tiny CLI.
- One database per git repository, resolved from the process working directory (or `AGENT_MEMORY_ROOT`).
- Schema is split: `memories`, `decisions`, `handoffs`, `tasks`, plus one FTS5 index.
- `memory_search` is the only search API. A later semantic backend could sit behind that name without changing tools.

Dependencies: the official MCP Go SDK and a CGO-free SQLite driver. Nothing else.

## Installation

### Run it on this machine (now)

From this repo:

```bash
make install
agent-memory version
```

That copies `agent-memory` (and `memory-mcp`) to `~/go/bin`, which is already on a typical Go PATH.

Then, in any project you want memory for:

```bash
cd /path/to/your/project
agent-memory init --instructions --mcp-config
```

### GitHub Release binaries

CI builds archives on every `vX.Y.Z` tag (`darwin`/`linux`/`windows`, `amd64`/`arm64`). You can also run the **release** workflow from the Actions tab without a tag and download the `agent-memory` artifact.

After the first tagged release exists:

```bash
# macOS Apple Silicon / Linux, installs into ~/go/bin
./scripts/install-github.sh

# or a specific version
./scripts/install-github.sh v0.1.0
```

Manual download:

```bash
# example: macOS arm64
curl -fsSL https://github.com/maestroi/llm-effective-memory/releases/latest/download/agent-memory_darwin_arm64.tar.gz | tar -xz
install -m 755 agent-memory "$(go env GOPATH)/bin/agent-memory"
```

Publish a release (after the repo is pushed):

```bash
git tag v0.1.0
git push origin v0.1.0
```

### From source / `go install`

```bash
go install github.com/maestroi/llm-effective-memory/cmd/memory-mcp@latest
cp "$(go env GOPATH)/bin/memory-mcp" "$(go env GOPATH)/bin/agent-memory"
```

Or install into a **target** git project from this tree (builds a local copy under `.agent/bin` as well):

```bash
/path/to/llm-effective-memory/scripts/install.sh --mcp-config
```

Optional flags:

```bash
scripts/install.sh --mcp-config        # also write client MCP config files
scripts/install.sh --no-instructions   # skip AGENTS.md / CLAUDE.md / Cursor rule
```

`init` is idempotent. Instruction files are patched only inside:

```html
<!-- agent-memory:start -->
...
<!-- agent-memory:end -->
```

Existing `AGENTS.md`, `CLAUDE.md`, and `.cursor/rules` content is left alone.

## Configuring Claude Code

Project scope (committed with the repo) — `.mcp.json`:

```json
{
  "mcpServers": {
    "agent-memory": {
      "command": "agent-memory",
      "args": ["mcp"]
    }
  }
}
```

Or:

```bash
claude mcp add agent-memory --scope project -- agent-memory mcp
```

Keep `AGENTS.md` (canonical policy) and the shorter `CLAUDE.md` snippet. Claude Code reads both.

## Configuring Cursor

Project scope — `.cursor/mcp.json`:

```json
{
  "mcpServers": {
    "agent-memory": {
      "command": "agent-memory",
      "args": ["mcp"]
    }
  }
}
```

The installer can write `.cursor/rules/shared-memory.mdc` (`alwaysApply: true`) with the same policy as `AGENTS.md`.

If `agent-memory` is not on PATH, point `command` at `.agent/bin/agent-memory` (created by `scripts/install.sh`).

## Configuring Codex

User or project `config.toml` (`~/.codex/config.toml` or `.codex/config.toml` in a trusted project):

```toml
[mcp_servers.agent-memory]
command = "agent-memory"
args = ["mcp"]
```

Or:

```bash
codex mcp add agent-memory -- agent-memory mcp
```

Codex picks up `AGENTS.md` as project instructions.

## Onboarding an existing repo

1. Install as above so `.agent/memory.db` exists and MCP is configured.
2. Print the prompt:

   ```bash
   agent-memory onboard
   ```

3. Paste it into Claude Code, Cursor, or Codex and let that agent inspect the repo **selectively**.

The prompt tells the agent not to read every file. Large repositories should be onboarded incrementally:

```text
Onboard the authentication subsystem into project memory.
Onboard the deployment/Ansible architecture into project memory.
```

Memory is supposed to get better as agents work, not from a perfect first index.

## MCP tool reference

Do not expose SQL. Tools are intentionally narrow.

| Tool | Use when |
|---|---|
| `memory_search` | Prior history may affect this task. Narrow query. Default `limit` 5, max 20. Summaries only. |
| `memory_get` | A search hit (or known id) is actually relevant. |
| `memory_add` | You have a durable fact/constraint/convention/discovery. |
| `decision_add` | A decision was adopted. |
| `decision_get` | You need the full decision + reason. |
| `decision_supersede` | A previous decision is being replaced. History is kept. |
| `handoff_add` | Substantial work ended; leave a concise handoff. |
| `handoff_latest` | Continue work another agent started. |
| `task_claim` | Substantial edits to shared paths. Advisory, expires in 8h. |
| `task_release` | Finish or abandon a claim. |
| `task_list_active` | Concurrent agents might be touching the same code. |

`memory_search` `types` may be memory types (`architecture`, `constraint`, `convention`, `discovery`, `workaround`, `integration`, `operational`, `fact`) and/or `decision` / `handoff`.

Search hits look like:

```json
{
  "id": "dec_1",
  "type": "decision",
  "title": "Retry policy",
  "summary": "Retry transport errors and HTTP 5xx only",
  "source_path": "internal/provider/retry.go",
  "source_commit": "abc123"
}
```

Full `details` / `reason` fields are not included in search results.

If a record has `source_commit` and `source_path`, `memory_get` may set `potentially_stale: true` when that file has changed since the stored commit.

## Database location

```text
<project>/.agent/memory.db
```

Override:

```text
AGENT_MEMORY_ROOT=/path/to/repo
AGENT_MEMORY_DB=/path/to/custom.db
```

The DB is gitignored. WAL sidecars (`.db-wal`, `.db-shm`) are gitignored too.

A future global DB could live at `~/.agent-memory/global.db`. v1 never opens it.

## How to reset memory

```bash
rm -f .agent/memory.db .agent/memory.db-wal .agent/memory.db-shm
agent-memory init
```

Instruction files are not deleted. Re-onboard if you still want seed knowledge.

## How to inspect or export memory

```bash
sqlite3 .agent/memory.db
```

```sql
SELECT id, type, title, summary FROM memories;
SELECT id, topic, decision, superseded_by FROM decisions;
SELECT id, agent, task, status, summary FROM handoffs;
SELECT id, agent, task, status, paths, expires_at FROM tasks WHERE status = 'active';
SELECT * FROM search_fts WHERE search_fts MATCH 'retry';
```

CLI:

```bash
agent-memory status
agent-memory search "retry handling"
```

## Memory best practices

Store things a future agent would otherwise have to rediscover:

- architectural decisions and the reason
- non-obvious constraints and vendor quirks
- useful investigation results and known blockers
- project conventions
- references to files and commits
- concise handoffs

Do not store:

- entire conversations or reasoning traces
- raw logs, generated code, or debug dumps
- source already in the repo
- file-by-file summaries
- trivial implementation detail
- speculation that was never adopted

When searching, use a specific query and a small limit, then `memory_get` on the one or two hits that matter. Do not search before every edit.

If memory disagrees with the tree, trust the tree, and consider superseding or ignoring the stale record.

## CLI

```bash
agent-memory mcp
agent-memory init [--instructions] [--mcp-config] [--root PATH]
agent-memory status
agent-memory search "retry handling"
agent-memory onboard
```

## Development

```bash
make test
make vet
make smoke
make dist     # cross-compiled archives in dist/
```

GitHub Actions:

- `.github/workflows/ci.yml` — `go test` / `go vet` on push and pull request
- `.github/workflows/release.yml` — archives on `vX.Y.Z` tags (and downloadable artifacts from **workflow_dispatch**)

Go 1.24+ (the SQLite driver may auto-download a newer toolchain).
