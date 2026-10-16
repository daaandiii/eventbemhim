# EventBEMHIM

Prototipe integrasi sistem **Event BEM/HIM: Pendaftaran, Tiket, dan Absensi QR**. Tugas kelompok MK Arsitektur dan Integrasi Sistem (Kelompok 3), Prodi Teknologi Informasi, Universitas Insan Pembangunan Indonesia.

> Status: dalam pengembangan. Rencana lengkap ada di [`docs/PLAN.md`](docs/PLAN.md), progres di [`docs/PROGRESS.md`](docs/PROGRESS.md).

## Gambaran singkat

- **Layanan inti** (Go): API + worker, PostgreSQL, RabbitMQ (outbox, retry, DLQ), audit trail tamper-evident.
- **Sistem mitra** (Go, DB terpisah): absensi QR dengan UI pemindai untuk petugas gerbang.
- **Payment gateway**: Tripay (mode sandbox).
- **Dashboard web** (React + Vite + TypeScript): peserta, panitia, admin.
- Semua berjalan lewat `docker compose`, hanya **satu port (3017)** yang dibuka untuk dipasang di belakang reverse proxy.

Petunjuk menjalankan akan dilengkapi setelah milestone fondasi selesai.
