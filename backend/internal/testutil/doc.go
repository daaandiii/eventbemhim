// Package testutil berisi harness tes integrasi backend: Postgres sekali pakai lewat
// testcontainers-go (role dan database seperti deploy/db-init.sh, semua migrasi diterapkan
// sebagai eventbem_owner). Fungsi yang butuh Docker hanya dikompilasi dengan build tag
// integration dan dijalankan lewat scripts/agent/heavy.sh.
package testutil
