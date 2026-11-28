// Package migrations embarque les scripts SQL dans le binaire de l'API.
package migrations

import "embed"

//go:embed *.up.sql
var FS embed.FS
