package migrations

import "embed"

// Files contains the database migrations used by both production and tests.
//
//go:embed *.sql
var Files embed.FS
