package migrations

import "embed"

// FS holds all SQL migration files so the API can verify the DB schema version at startup.
//
//go:embed *.sql
var FS embed.FS
