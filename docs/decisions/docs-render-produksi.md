# Render ulang laporan dan slide: kondisi akhir siap produksi (17-10-2026 malam)

Agen dokumen. Tidak commit; berkas bersama (PROGRESS, DECISIONS) tidak disentuh.

## Metrik
- Artefak segar: `make test` (vitest diulang sekali lewat `make test-web` karena satu uji timing gagal saat beban `test-integration` paralel; lulus 3/3 saat diulang sendiri), `make test-integration` (heavy.sh), `vertical-slice.sh` 20/20, Playwright `--project=chrome` lalu `--project=report-shots` (gambar).
- `TestSecurity_RBACCancelViaPatch` gagal di run utama karena berkas uji dan `events.go` berubah (commit `e96ad77`) saat suite berjalan; diulang pada `e96ad77` lalu lulus dan dicatat sebagai `go-test-integration-rerun-backend.json` (mekanisme flaky yang sudah ada).
- `metrics.json` dibaca dari salinan bersih `docs/laporan/build/artifacts-final/` (tanpa berkas `go-test-integration-security-*` lama dari pagi) lewat `ARTIFACTS_DIR=... make report-metrics`.
- `metrics.mjs` menambah `playwright_skipped`, `tests_skipped_all`, `tests_failed_all`: satu uji a11y khusus HP sengaja dilewati di project desktop dan tetap masuk total; tanpa metrik ini "938 dari 939" terbaca sebagai kegagalan. Tabel 4.3 dan K3 menyebutnya.

## Naskah
- Regex ID klaim di `check-claims` diperluas ke sufiks `[a-z]` (K-FR02d, K-NFR01d, K-NFR01e).
- `constants.json` `gateway_port`: pola cek diganti ke `GATEWAY_PORT:-(\d+)` (compose kini memakai variabel port).
- Klaim baru: K-FR02c, K-FR02d, K-FR04b, K-NFR01d, K-NFR01e, K-NFR03b, K-NFR05b, K-NFR07b. Risiko baru R9 (tanpa *refund*); R6 menjadi ketergantungan Tripay + IP *whitelist*; mitigasi Rencana R1 dan R7 kini Terimplementasi.
- Anggaran 19 halaman dijaga dengan memadatkan sel tabel dan menghapus beberapa mitigasi Rencana minor (R5 "kunci MAC di brankas", R2 "pelatihan panitia", R6 "adaptor Midtrans/Xendit" tetap disebut di 3.3).
- Render PDF tetap lewat Chrome/Playwright (pipeline yang ada; otomasi Word tidak tersedia, lihat DECISIONS "Render PDF laporan").
- Berkas lama `Tugas_Kelompok3_Gate3Integrators.*` dipindah ke `final/arsip-pra-produksi/`; paket anggota bernama pendek (Dandi, Eka, ... Tomi) dihapus karena digantikan paket bernama lengkap dari `build:paket`.
