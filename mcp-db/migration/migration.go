package migration

import "embed"

// Files contains the mcp-db SQL migrations.
//
//go:embed *.sql
var Files embed.FS
