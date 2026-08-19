Onboard this repository into shared project memory.

Inspect the repository enough to identify durable information that future
agents would otherwise have to rediscover.

Store only:

- high-level architecture and major components
- important entry points
- build/test/deploy commands
- non-obvious conventions
- external services and integration boundaries
- important schemas/APIs/interfaces
- operational constraints
- known workarounds visible in the repository
- architectural decisions that can be inferred with high confidence

Do not store:

- file-by-file summaries
- obvious implementation details
- generated code
- dependency lists unless operationally significant
- source code copies
- raw logs
- speculative conclusions

Prefer references to repository paths over copying their contents.

Use the current source commit SHA when available (`git rev-parse HEAD`).
Set `source_type` to `onboarding` and `confidence` to `high` only when the
repository itself makes the fact obvious.

If something is uncertain, do not store it as fact.

Do not attempt to summarize the entire codebase into memory.

For large repositories, prioritize major architecture and boundaries first.
Incremental onboarding is expected. Later prompts such as "onboard the
authentication subsystem" or "onboard the deployment/Ansible architecture"
should add memory for that area only.

Create a final concise repository handoff covering:

- what this project does
- major components
- how to build/run/test it
- important integration boundaries
- important conventions
- areas that future agents should inspect before making significant changes

Use MCP tools:

- `memory_add` for durable knowledge
- `decision_add` for explicit decisions
- `handoff_add` for the final onboarding handoff

Do not call `memory_search` during a first onboarding of an empty database
unless you need to avoid duplicating records you just wrote.
