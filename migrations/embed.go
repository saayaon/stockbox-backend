// Package migrations embeds the SQL schema migrations so the binary can apply them itself.
package migrations

import "embed"

// FS holds every *.sql file in this directory. Files are applied in name order.
//
//go:embed *.sql
var FS embed.FS
