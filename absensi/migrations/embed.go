// Package migrations menyematkan berkas migrasi goose milik DB absensi.
// Migrasi dijalankan oleh layanan absensi sendiri saat start (bukan service migrate core).
package migrations

import "embed"

// FS berisi semua berkas *.sql di akar direktori ini.
//
//go:embed *.sql
var FS embed.FS
