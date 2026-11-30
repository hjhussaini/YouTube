package migration

import "embed"

// Files contains the auth-server SQL migrations.
//
//go:embed *.sql
var Files embed.FS
