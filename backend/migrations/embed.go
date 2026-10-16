// Package migrations menyimpan migrasi SQL core (goose) yang di-embed ke biner api.
package migrations

import "embed"

// FS berisi semua berkas migrasi *.sql di direktori ini.
//
//go:embed *.sql
var FS embed.FS
