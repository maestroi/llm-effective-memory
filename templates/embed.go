package templates

import _ "embed"

//go:embed AGENTS.md.snippet
var Agents string

//go:embed CLAUDE.md.snippet
var Claude string

//go:embed cursor-memory.mdc
var Cursor string
