package migrations

import "embed"

// SQL contains numbered schema migrations applied in lexical order.
//
//go:embed *.sql
var SQL embed.FS
