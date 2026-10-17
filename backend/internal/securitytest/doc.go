// Package securitytest berisi tes keamanan lintas paket (OWASP API Security Top 10 2023)
// atas router API lengkap dengan Postgres asli. Semua tes memakai build tag integration dan
// dijalankan lewat scripts/agent/heavy.sh:
//
//	bash scripts/agent/heavy.sh go test -tags integration ./internal/securitytest/
package securitytest
