// Package migrations holds the database schema as numbered SQL files in
// versions/, and embeds them so the migrate command also works where only its
// binary is deployed.
package migrations

import "embed"

// FS holds the versions folder.
//
//go:embed versions/*.sql
var FS embed.FS
