// Package migrations menyimpan file SQL yang di-embed ke binary,
// sehingga proses deploy tidak bergantung pada file eksternal.
package migrations

import "embed"

// FS berisi seluruh file migrasi berurutan (0001_..., 0002_...).
//
//go:embed *.sql
var FS embed.FS
