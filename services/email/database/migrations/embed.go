package migrations

import "embed"

// FS contains versioned SQL migrations for the Email Service.
//
//go:embed *.sql
var FS embed.FS
