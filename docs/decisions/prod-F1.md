# Paket F1 (siap produksi): backup, deploy, dokumen operasi, CI

Ditulis oleh agen jalur F1. Sumber: `.agent/backlog/prod-readiness.json` (BL-14, BL-37, BL-73, BL-81), temuan asal OPS-01, L4-07, OPS-07, L4-21, OPS-14, serta keputusan user 17-10 (backup cukup lokal di server, terenkripsi, ada retensi; tujuan luar host opsional tanpa peringatan; Cloudflare SSL Flexible; rotasi kredensial dikerjakan user; tugas kuliah termasuk pengumpulan tidak boleh rusak).

Wilayah berkas: `scripts/ops/**` (baru), `docs/ops/**`, `.github/workflows/**` (`ci.yml` job `ops` + pemicu `workflow_call`; baru: `integration.yml`, `security.yml`, `release.yml`), `.github/dependabot.yml` (baru, diminta eksplisit BL-73), `.env.example` (bagian `[F]`, variabel `BACKUP_*`), dokumen ini.

## BL-14: backup terenkripsi dan uji restore

### Skrip dan kontrak
- `scripts/ops/backup.sh`: `pg_dump -Fc` untuk `eventbem` (kontainer `postgres`, user `postgres`) dan `absensi` (kontainer `absensi-db`, user `absensi`) lewat `docker compose exec -T` ke kontainer yang sudah berjalan, sama dengan pola `scripts/demo/reset.sh`. Baris stdout `BACKUP_SET=<nama>` hanya muncul bila sukses (dipakai `deploy.sh`); semua log ke stderr. Exit 0 sukses/belum jatuh tempo, 1 gagal, 2 konfigurasi salah, 75 backup lain berjalan.
- Validasi sebelum enkripsi: penanda `PGDMP`, `pg_restore --list` di kontainer DB (versi alat = versi server), minimal 10/3 entri `TABLE DATA`, dan data tabel kunci (`users events registrations payments ledger_entries audit_log goose_db_version`; `passes scans goose_db_version`). Arsip DB kosong atau salah ditolak sehingga tidak menipiskan set lama yang baik.
- Set ditulis ke `.partial-<set>` (700) lalu di-rename atomik; dump teks-asli dihapus segera setelah dienkripsi; sisa `.partial-*` (bisa berisi dump teks-asli) dihapus saat backup berikutnya memegang kunci. Isi set: `eventbem.dump.age`, `absensi.dump.age`, `env.age`, `MANIFEST.txt` (tanpa rahasia: waktu UTC/WIB, alasan, commit, image + versi postgres, penerima, ukuran, sha256 isi asli, jumlah entri TOC), `SHA256SUMS`, symlink `latest`.
- Konfigurasi `BACKUP_*` dibaca dari lingkungan lalu `.env` repo hanya per kunci (tidak `source .env`), sehingga satu tempat konfigurasi dan tidak ada kode dari `.env` yang dieksekusi.
- `BACKUP_DIR` wajib absolut, di luar folder repo (dicek fisik dengan `pwd -P`), bukan `$HOME`, bukan induk repo; default `$HOME/eventbemhim-backups` (server: `/home/dandi/eventbemhim-backups`).

### Enkripsi (gagal-tertutup)
- `auto`: age bila terpasang dan `BACKUP_AGE_RECIPIENT`/`BACKUP_AGE_RECIPIENTS_FILE` diisi, lalu gpg simetris AES256 bila `BACKUP_GPG_PASSPHRASE_FILE` diisi. Tanpa keduanya skrip menolak jalan (exit 2). Backup teks-asli hanya lewat `BACKUP_ENCRYPTION=none` yang eksplisit, dan pada mode itu `BACKUP_REMOTE` ditolak.
- age dipilih utama karena kunci publik saja yang ada di server: folder backup yang bocor tidak bisa dibuka tanpa kunci privat yang dipegang dua orang di luar server. Kunci SSH ed25519 juga diterima sebagai penerima.
- Verifikasi pasca-enkripsi: gpg selalu didekripsi ulang dan dicocokkan sha256-nya; age didekripsi ulang hanya bila `BACKUP_AGE_IDENTITY_FILE` ada di mesin (default tidak), selain itu header age diperiksa. Uji restore yang menutup celah ini.
- gpg memakai `GNUPGHOME` sementara berjalur pendek (`OPS_GPG_HOME_BASE`, default `/tmp`; di unit systemd `PrivateTmp=yes`) karena soket gpg-agent gagal bila jalurnya panjang (terbukti saat uji: exit 2 "File name too long"). Agent dimatikan dan folder dihapus di akhir. Berkas passphrase yang bisa dibaca grup/lainnya ditolak.

### Jadwal dan retensi
- Satu timer systemd per jam (menit ke-17, `Persistent=true`) memanggil `backup.sh --if-due`. Skrip membaca DB: masa sibuk = event `published` yang pendaftarannya sedang dibuka, atau event `published`/`closed` dalam jendela 00:00 H-1 sampai 24:00 H+1 zona event. Masa sibuk: jalan bila set terbaru >= 55 menit; di luar itu >= 23,5 jam. DB tidak terbaca = dianggap sibuk. Dipilih daripada dua timer manual agar tidak bergantung pada ingatan operator untuk mengganti mode. Override `BACKUP_SCHEDULE=hourly|daily`.
- Retensi berjalan hanya setelah backup sukses: 3 set terbaru selalu disimpan (backup yang gagal berhari-hari tidak menghapus set baik terakhir), semua set <= 48 jam disimpan, setelah itu satu set per tanggal UTC, set > 14 hari dihapus (sesuai RETENSI.md). Penipisan mencegah 336 set per jam memenuhi disk server bersama.
- Pengaman disk: butuh `BACKUP_MIN_FREE_MB` (1024) + 2x ukuran kedua DB sebelum mulai.
- Kunci: `flock` di Linux, direktori kunci + PID (kunci basi dibersihkan) di macOS. Timer yang bertabrakan keluar 75 (`SuccessExitStatus=75`), `deploy.sh` menunggu dengan `--wait-lock 900`.
- Luar host opsional: `BACKUP_REMOTE=rclone:...|rsync:...`, kosong = lokal tanpa peringatan (keputusan user). Hanya menyalin, tidak menghapus di tujuan (retensi tujuan diatur lifecycle). Kegagalan salinan = exit 1 + ping `/fail`, set lokal tetap utuh.
- Healthchecks opsional: `/start`, sukses, `/fail` + alasan; URL tidak pernah dicetak.
- Unit contoh memakai system unit (`User=dandi`), bukan user unit, agar tidak bergantung pada `loginctl enable-linger`.

### Uji restore
- `scripts/ops/restore-test.sh` memakai project compose terpisah `ebh-restore` (nama lain ditolak, termasuk `eventbemhim` dan `ebh-test`) dari berkas compose sementara: dua kontainer postgres dengan image dari MANIFEST, jaringan internal, tanpa port, volume anonim, `down -v` di akhir. `-p`/`-f` eksplisit, `COMPOSE_FILE`/`COMPOSE_PROJECT_NAME` dibuang, cwd folder kerja tanpa `.env`.
- Role disiapkan persis seperti `db-init`/`absensi-db-init` (NOLOGIN). Role lain sengaja tidak dibuat otomatis: bila dump butuh role baru, restore produksi juga gagal sehingga uji harus gagal.
- Dekripsi dialirkan langsung ke `pg_restore --single-transaction --exit-on-error` (tanpa dump teks-asli di disk), setelah set disalin ke folder kerja agar retensi tidak mengganggu uji.
- Pemeriksaan tanpa kunci HMAC: seq audit tanpa celah, tautan `prev_mac`, genesis, `audit_head` = ekor; hak `eventbem_app` (baca users, tanpa UPDATE audit_log, tanpa DELETE ledger_entries) dan `absensi_app`. Keluaran hanya angka (tanpa data pribadi) dan baris `RTO komponen DB`.
- Kunci privat tidak disimpan di server: uji dijalankan dengan `--identity` sementara (cara A) atau di laptop pemegang kunci (cara B). `--dry-run` tetap memeriksa `SHA256SUMS` tanpa kunci.
- Prosedur restore produksi di `docs/ops/backup.md` bagian 8 menyiapkan DB kosong dengan langkah yang sama seperti uji restore (bukan `--clean`), agar yang dijalankan saat darurat sama dengan yang sudah diuji.

### Verifikasi
- `scripts/ops/tests/run.sh` (bash 3.2 dan 5, tanpa Docker, docker/curl tiruan, repo git tiruan): 106 pemeriksaan lulus termasuk jalur age dan gpg. Dijalankan CI (job `ops`, juga shellcheck).
- `scripts/ops/tests/docker-integration.sh` (lewat `scripts/agent/heavy.sh`, tidak di CI): PostgreSQL 18.6 nyata, migrasi dari git HEAD, skrip init asli; backup lalu restore-test LULUS, SQL masa sibuk/freeze valid di skema nyata, dan penyimpangan hak role terdeteksi. Ditemukan dan diperbaiki saat uji: substitusi perintah berisi tanda kurung di dalam here-doc salah urai di bash 3.2.

## BL-37: deploy dengan backup, smoke test, dan rollback

### Alur
- `scripts/ops/deploy.sh <ref>`: kunci deploy -> repo bersih (`--allow-dirty` untuk pengecualian) + `compose config -q` -> freeze -> `git fetch --tags` -> konfirmasi (`--yes` untuk non-TTY) -> `backup.sh --reason pre-deploy` (wajib sukses; `--skip-backup "<alasan>"` dicatat) -> tag `:prev` -> checkout -> `compose config -q` versi baru -> build -> `up -d --no-build` -> tunggu sehat -> smoke.
- Ref diselesaikan berurutan: `refs/tags/<ref>`, `refs/remotes/origin/<ref>`, lalu ref apa pun (commit). Non-tag diberi peringatan. Ref divalidasi (tanpa `..`, tanpa awalan `-`, karakter terbatas).
- Snapshot `:prev` diambil dari **ID image kontainer yang sedang berjalan** (bukan dari tag `:local`, yang bisa sudah dibangun ulang tanpa di-up), untuk image berawalan `eventbemhim/` (`DEPLOY_IMAGE_PREFIX`). Image pihak ketiga (postgres, rabbitmq) dipin digest sehingga tidak perlu di-snapshot.
- Setelah `up`, ID image kontainer dicocokkan dengan target; service yang belum terganti di-recreate paksa sekali.
- Sehat = semua kontainer project (kecuali one-off) yang `restart != no` berstatus running dan healthy, one-shot exit 0 (one-shot gagal = berhenti seketika), dan service wajib ada (`DEPLOY_REQUIRED_SERVICES`). Status diambil lewat `docker inspect` (label compose), bukan format `compose ps`, agar stabil lintas versi Compose v2.
- Smoke: `/gw-healthz`, `/api/healthz`, `/api/readyz` (404 = rute belum ada, dilewati; rute F2 baru 200 setelah DB ok dan monitor worker berputar, jadi ditunggu sampai `SMOKE_READYZ_WAIT` = 120 detik agar putaran monitor pertama setelah worker baru menyala tidak memicu rollback palsu; 503 yang menetap = rollback), readyz internal api dan absensi lewat `wget` di kontainer gateway (cek DB tanpa mengekspos rute), `/`, `/absensi/`, dan `/metrics` harus 404. URL publik (`SMOKE_PUBLIC_URL`, default `PUBLIC_BASE_URL` non-lokal) hanya peringatan karena kegagalannya bisa berasal dari Cloudflare/nginx host yang tidak terbantu rollback. Tidak ada logika yang bergantung pada `X-Forwarded-Proto` dan tidak ada redirect http->https (keputusan SSL Flexible).

### Rollback
- Gagal sebelum `up` (config, build, Ctrl-C): tag `:local` dikembalikan ke ID semula (build sebagian bisa sudah memindahkan tag) dan commit dikembalikan; stack tidak tersentuh; exit 1.
- Gagal setelah `up` (up, sehat, smoke, atau Ctrl-C): tag `:prev` dipasang ke tag aslinya, commit sebelumnya di-checkout, `up -d --no-build`, tunggu sehat, smoke. Berhasil = exit 3, gagal = exit 4 dengan langkah manual di runbook. Tanpa image sebelumnya (stack belum pernah jalan) = commit dikembalikan, exit 4.
- Skema DB tidak di-rollback (migrasi aditif; `migrate up` versi lama terhadap DB yang lebih baru tidak gagal karena goose v3.29 hanya menolak migrasi hilang di bawah versi maksimal, sudah dicek di sumber `gooseutil.UpVersions`). Bila perlu, restore dari set pra-deploy yang namanya dicatat di state. Restore DB tidak pernah otomatis karena membuang data setelah backup.
- `--rollback` manual: satu langkah ke belakang dari deploy sukses terakhir, dengan backup pra-rollback; ditolak bila status terakhir bukan `ok` agar tidak bolak-balik. Tidak diblokir freeze.
- tee log berjalan sebagai anggota pipeline dengan SIGINT/SIGTERM diabaikan, sehingga rollback setelah Ctrl-C tetap bisa menulis dan log tuntas sebelum skrip selesai. Skrip dibungkus `main "$@"` di baris terakhir agar checkout yang menimpa `deploy.sh` tidak memengaruhi proses berjalan.
- Image `:prev` lama yang tergeser dihapus satu per satu setelah deploy sukses (tanpa prune global, karena server dipakai bersama).

### Freeze
- Otomatis dari DB: event `published`/`closed` dalam 00:00 H-1 sampai 24:00 H+1 zona event; DB tidak terbaca = ditolak (gagal-tertutup). Freeze manual: berkas `~/.local/state/eventbemhim/FREEZE`. Darurat: `--allow-freeze "<alasan>"`, dicatat di riwayat. Masa pendaftaran tidak diblokir (bisa berminggu-minggu) tetapi dicatat sebagai praktik jam sepi di runbook.
- State dan log di `~/.local/state/eventbemhim` (700, di luar repo): log per deploy (50 terakhir per mode), riwayat satu baris, `last-deploy.state`.
- `COMPOSE_FILE` (lingkungan atau `.env`) dihormati; skrip tidak menambah `-f` sendiri sehingga perintah manual dan skrip memakai berkas yang sama.

## BL-73: pemindaian dependensi dan image terjadwal

### Bentuk
- Workflow baru `security.yml` (Senin 06.37 WIB + manual), bukan `schedule` di `ci.yml`. Alasan: perilaku `ci.yml` tidak berubah sama sekali, run mingguan tidak menjadi "run ci terakhir" yang dibaca `make dod` (D4), dan build image + trivy tidak memperlambat setiap push. Menit ganjil karena jadwal tepat jam sering tertunda di GitHub.
- govulncheck: gerbangnya langkah `govulncheck -show verbose ./...` dengan kode keluar asli (gagal hanya bila ada yang terpanggil, sama dengan `ci`). Langkah kedua `-format json` hanya untuk ringkasan semua tingkat (terpanggil, diimpor, hanya modul + versi perbaikan) lewat `security-scan.sh govuln-report`. Gerbang sengaja tidak dihitung ulang dari JSON agar kesalahan parsing tidak membuat gerbang lolos diam-diam.
- npm audit: `--package-lock-only` (tanpa `npm ci`, jadi tidak ada skrip install yang jalan), gerbang sama dengan `ci` (high, produksi, `web`). Ringkasan informatif untuk `web` lengkap, `web/e2e`, `docs/tools`.
- trivy: `aquasecurity/setup-trivy` v0.3.1 dipin SHA (`action.yaml`-nya diperiksa: `actions/cache` dan `actions/checkout` di dalamnya juga dipin SHA, skrip instal dari commit trivy yang dipin) + trivy v0.75.0 (rilis berumur 16 hari). Keduanya terbit setelah insiden rantai pasok Trivy 19-03-2026 (GHSA-69fq-xp46-6x23: trivy 0.69.4 dan tag `trivy-action`/`setup-trivy` dibajak). Tidak memakai `trivy-action`: satu instalasi untuk tujuh image, dan logika gerbang di skrip yang bisa diuji tanpa GitHub.
- `scripts/ops/security-scan.sh images` membangun lima image sendiri persis seperti target compose (`api`, `worker` dari `backend`; `absensi`; `web`; `gateway`) tanpa push, lalu memindai bersama image pihak ketiga ber-digest yang diambil dari `docker-compose.yml`. Hanya temuan yang sudah ada perbaikannya (`--ignore-unfixed`), dihitung unik per (ID, paket).
- Gerbang dibedakan: image sendiri gagal pada HIGH atau CRITICAL (perbaikannya di tangan kita); image pihak ketiga gagal pada CRITICAL, HIGH hanya peringatan (perbaikannya menunggu upstream; merah permanen akan diabaikan orang). Gagal-tertutup: build gagal, trivy gagal, JSON tidak terbaca, atau compose tanpa image ber-digest = merah.
- Pengecualian target `usr/local/bin/gosu` hanya untuk image pihak ketiga (`SCAN_EXEMPT_TARGETS`), tetap dicantumkan sebagai "dikecualikan". Ditemukan saat uji nyata: image postgres resmi membawa gosu Go 1.24.6 (1 CRITICAL + 24 HIGH stdlib) yang membuat setiap run merah. gosu hanya dipakai entrypoint untuk turun hak akses lalu `exec` postgres, tanpa input jaringan; upstream memperlakukannya sebagai positif palsu. Per-CVE lewat `.trivyignore` (dibaca trivy dari akar repo).
- Tidak mengunggah SARIF ke code scanning: repo privat memerlukan GitHub Advanced Security berbayar. Hasil berupa tabel di Summary run + anotasi error/peringatan; run merah memicu email GitHub.
- Skrip yang sama bisa memindai image yang sedang berjalan di server (`SCAN_IMAGE_PREFIX=eventbemhim SCAN_IMAGE_TAG=local ... images --no-build`) bila trivy dipasang di sana; opsional, tidak dipasang agen.

### Dependabot
- Pembaruan versi bulanan, dikelompokkan minor+patch per ekosistem, `cooldown` 7 hari (perlindungan dari versi yang disusupi tepat setelah terbit). Pembaruan keamanan tidak terkena jadwal/cooldown. Bulanan (bukan mingguan) karena setiap PR memakan menit Actions repo privat dan event berjalan; deteksi mingguan sudah ditangani `security.yml`.
- Tidak diusulkan otomatis: major PostgreSQL (butuh pg_upgrade), minor/major RabbitMQ (seri baru butuh feature flag), major Node, minor/major nginx (minor ganjil = mainline). `docs/tools` dan `web/e2e` tanpa pembaruan versi agar pembangunan laporan/slide tugas tidak berubah tanpa sengaja.
- Konstanta image tes integrasi (Go) tidak diperbarui Dependabot; checklist di `docs/ops/ci.md` meminta disamakan dalam PR image compose yang sama.
- Dependabot alerts dan security updates adalah setelan repo; tidak diubah agen (ops_followups).

### Tinjauan hasil (17-10-2026)
- govulncheck `-show verbose`: backend 0 terpanggil, 0 diimpor, 1 modul GO-2026-5932 (`golang.org/x/crypto/openpgp` tidak dirawat, tanpa versi perbaikan, tidak diimpor): tidak ada tindakan. Ini "1 vulnerability in modules you require" di run CI 38997373091. absensi bersih.
- npm audit: `web` 0 (termasuk dev), `web/e2e` 0, `docs/tools` 2 high (`image-size` lewat `pptxgenjs`, DoS saat membaca gambar). Hanya alat lokal yang membaca gambar milik sendiri dan perbaikannya menuntut major `pptxgenjs`; tidak diubah.
- trivy 0.75.0 terhadap image lokal (arm64, dari stack demo): lima image sendiri dan rabbitmq tanpa HIGH/CRITICAL yang bisa diperbaiki; postgres hanya temuan gosu (dikecualikan).

### Verifikasi
- actionlint 1.7.12 + shellcheck 0.10.0 (biner di scratchpad, tidak dipasang): 0 galat untuk keempat workflow; actionlint terbukti menangkap `workflow_call` yang hilang pada salinan uji.
- `dependabot.yml` dicek terhadap skema SchemaStore `dependabot-2.0` (kunci per entri, ekosistem non-beta termasuk `docker-compose`, `cooldown`, pola `time`, zona waktu, `directory` xor `directories`).
- `scripts/ops/tests/run.sh`: 22 cek baru untuk `security-scan.sh` (trivy/npm/docker tiruan: gerbang per jenis, hitung unik, pengecualian gosu hanya pihak ketiga, gagal-tertutup, ringkasan govulncheck/npm). Satu pemindaian nyata trivy atas image lokal memastikan bentuk JSON dan opsi CLI v0.75.0; cache trivy (1,5 GB) dihapus setelahnya.

## BL-81: tes integrasi di CI sebagai syarat tag rilis

### Bentuk
- `integration.yml` terpisah, bukan job di `ci.yml`: (1) D4 `make dod` membaca run `ci.yml` terakhir; suite beberapa menit membuat D4 lebih lama "in_progress", dan kegagalan lingkungan di tes integrasi tidak boleh memerahkan DoD tugas; (2) filter path `backend/**`, `absensi/**` menghemat menit Actions repo privat; (3) bisa dipanggil `release` sebagai reusable workflow. PLAN §8.5 ("tes unit + integrasi") terpenuhi oleh ci + integration.
- Isi per modul (matrix): `go vet -tags integration ./...` (vet di ci tidak menyentuh berkas ber-tag integrasi) lalu `go test -tags integration -count=1 -timeout 25m ./...`; `TESTCONTAINERS_RYUK_DISABLED=true` (runner sekali pakai, satu tarikan Docker Hub lebih sedikit; backend memang mematikannya secara default). Keduanya lulus `go vet -tags integration` pada pohon kerja saat ini.
- Concurrency: push/PR baru membatalkan run lama pada ref yang sama; run manual dan panggilan dari `release` (event `workflow_dispatch`) mendapat grup unik per run sehingga tidak bisa dibatalkan push.

### Syarat tag rilis
- `release.yml` (manual, input `tag`): `check` (format `vMAJOR.MINOR[.PATCH][-akhiran]`, bukan `.lock`, dijalankan dari cabang, tag belum ada lewat `git/ref` yang tepat sasaran) -> `ci` (reusable; `ci.yml` hanya ditambah pemicu `workflow_call`) + `integration` pada `GITHUB_SHA` yang sama -> `tag`: objek tag anotasi lalu ref lewat API. `contents: write` hanya di job `tag`, checkout di job lain tetap tanpa kredensial. Tag sudah ada = API 422 = gagal (tag tidak pernah dipindah).
- Pesan tag memuat `Gerbang-Rilis: lulus`, `Run:`, `Commit: <sha>`, `Cabang:`; ini kontrak dengan `deploy.sh` (didokumentasikan di `docs/ops/ci.md`).
- Penegakan di sisi deploy: `deploy.sh` menolak (exit 5) ref yang bukan tag anotasi berpenanda untuk commit yang sama, termasuk commit, cabang, dan tag manual, sebelum backup atau perubahan apa pun. Darurat: `--allow-unverified "<alasan>"`, tercatat di riwayat (`unverified=`) dan state (`release_gate=`); `--status` menampilkan status gerbang versi berjalan. Tanpa ini tag manual melewati gerbang tanpa ketahuan. Penanda bukan tanda tangan kriptografis: tujuannya mencegah kesalahan, karena pemegang akses tulis repo memang bisa melakukan apa saja.
- Ruleset "Restrict creations" untuk tag tidak dipakai: juga menghalangi tag pengumpulan manual (`v1.0-pengumpulan`) dan membutuhkan bypass untuk GitHub Actions. Yang disarankan hanya restrict updates/deletions (tag rilis tidak dipindah/dihapus).
- Validasi nama mengizinkan `vX.Y-akhiran` agar tag pengumpulan bisa dibuat lewat workflow bila ingin bukti CI; alur pengumpulan manual di `pengumpulan.md` tidak berubah (hanya ditambah butir opsional).
- e2e compose tetap manual (`make e2e`), tidak dibuat workflow: irisan vertikal memanggil sandbox Tripay nyata sehingga butuh kredensial di GitHub secrets, dan kredensial adalah wewenang user.
- Deploy pertama dengan skrip didokumentasikan (`docs/ops/deploy.md` bagian 5): repo server belum memuat `scripts/ops`, jadi skrip dijalankan dari `git archive` tag baru dengan `OPS_REPO_DIR` ke repo yang masih di versi lama. Bila tag baru di-checkout dulu, snapshot `PREV_COMMIT` sudah versi baru dan rollback otomatis kembali ke commit yang salah.

### Verifikasi dan risiko tersisa
- `scripts/ops/tests/run.sh`: tag `v2` di repo tiruan kini berformat workflow release; 14 cek baru gerbang rilis (rencana dry-run, tanpa penanda, tag ringan, cabang, penanda untuk commit lain, dry-run menolak, tidak menyentuh stack, `--allow-unverified` tercatat di riwayat dan state, `--status` untuk versi terverifikasi dan tidak).
- Belum terbukti di GitHub: agen tidak push dan tidak memicu workflow, jadi durasi dan kestabilan tes integrasi di runner `ubuntu-24.04` belum terukur (perkiraan dari artefak lokal: total waktu paket backend sekitar 4 menit di Mac). Risiko: batas tarik image Docker Hub (Re-run failed jobs; bila sering, tambahkan login Docker Hub sebagai secret) dan kuota menit repo privat (jalur darurat `--allow-unverified` setelah `make test-integration` lokal).

## BL-19: runbook hari-H, panduan panitia, SOP gerbang, checklist go-live

### Dokumen
- `docs/ops/hari-h.md`: peran dan tangga eskalasi (tingkat 0 sampai 3 dengan target tanggap), lembar kontak yang diisi **di luar repo** (nama/nomor tidak pernah di-commit), linimasa T-7, T-1, T-2 jam, saat acara, pasca (sampai H+7, termasuk pemusnahan daftar cetak), freeze deploy (otomatis `deploy.sh` + server bersama + `.env` ikut beku + jalur darurat), matriks cadangan 16 situasi, backfill, gangguan pembayaran, lampiran teknis.
- `docs/ops/sop-gerbang.md` + `docs/ops/kartu-gerbang.html` (A4 satu halaman, tanpa skrip/sumber luar, aman dibuka luring): arti tiap layar pemindai sesuai teks absensi/web saat ini, kebijakan MENUNGGU SINYAL, meja bantuan (lupa HP, sudah dipakai, gangguan bayar, pendaftaran di tempat, daftar cetak), masalah perangkat, menutup gerbang.
- `docs/ops/panduan-panitia.md`: siklus event dari draf sampai LPJ untuk panitia non-teknis, tabel ketersediaan fitur panel per 17-10 (server sudah, tombol web menyusul) dengan jalur cadangan per baris, kebijakan uang.
- `docs/ops/manual-steps.md` ditulis ulang menjadi checklist go-live 19 langkah `langkah_user` (urut, siapa, selesai bila, tanggal/oleh), tanpa nilai rahasia, dengan tabel keputusan user 17-10 dan risiko yang diterima.
- `docs/ops/pengumpulan.md` dicek terhadap repo (kunci `identitas.example.json`, target Makefile, skrip `docs/tools`, pola tag `release.yml`, hook `pre-push`); ditambah cara mengaktifkan `core.hooksPath` di clone baru. `docs/laporan` dan `docs/tools` tidak diubah.

### Keputusan
- **Kebijakan MENUNGGU SINYAL bawaan = longgar** (kode terbaca boleh masuk, diperiksa setelah sinkron), mode ketat sebagai pilihan kepala gerbang. Alasan: menahan semua peserta saat sinyal jenuh memacetkan antrean, sedangkan pemakaian ganda tetap terdeteksi setelah sinkron dan dibatasi daftar offline. Kebijakan final tetap keputusan user (langkah 16).
- **Penanggung jawab teknis dan kepala gerbang wajib orang berbeda**: keduanya dibutuhkan bersamaan saat server mati.
- **Fitur yang dirujuk tetapi tombol web-nya belum ada** (BL-17 pencarian, BL-18 unduh/cetak, BL-47, BL-58, dan lain-lain) ditulis apa adanya: dokumen menyebut "menyusul" dan memberi jalur cadangan, bukan berpura-pura tersedia. Endpoint servernya diverifikasi di `backend/api/openapi.yaml` (participants/export, attendances/manual, walkins, manual-payment, refunds decide, payments/mode).
- **`scripts/ops/hari-h.sh` (baru)** mengisi celah itu tanpa menunggu web: `ekspor` (satu panggilan `participants/export?status=confirmed&format=json`, diaudit server, menghasilkan JSON untuk backfill + HTML cetak A4 dengan kolom Centang/Jam/Paraf) dan `hadir` (backfill per nomor baris atau kode tiket lewat `attendances/manual`). Hanya API publik yang sama dengan panel, akun panitia anggota org (otorisasi dan audit server tetap berlaku). Dipilih daripada SQL langsung ke DB karena SQL melewati audit dan sinkron ke mitra absensi.
- Keamanan `hari-h.sh`: sandi dan token tidak pernah di argumen proses (login lewat stdin `--data-binary @-`, header Authorization lewat `curl -K -`), tidak ada berkas berisi token; folder 700, berkas 600; nama peserta tidak dicetak ke terminal; HTML di-escape (`@html`); alasan ditolak bila tampak memuat email atau deretan angka >= 8 (NPM/HP) karena alasan masuk audit. Gagal tertutup: satu nomor/kode yang tidak ada di berkas = tidak ada yang dicatat; tanpa terminal wajib `--yes`. 409 `ALREADY_ATTENDED` dihitung "sudah tercatat" sehingga perintah aman diulang. Token kedaluwarsa (15 menit) diperbarui dengan satu login ulang memakai sandi yang ada di memori proses.
- Jam hadir backfill = jam input: `scanned_at` di `ManualAttendanceCreate` tidak dibaca handler (dan decoder menolak field tak dikenal), jadi skrip tidak mengirimnya; jam masuk sebenarnya tetap di daftar cetak yang diarsipkan sampai dimusnahkan.
- **Klaim hadir susulan** sampai H+3 dengan bukti daftar cetak/lembar catatan, karena HP petugas yang mati sebelum antreannya terkirim membuat peserta yang hadir tercatat tidak hadir (tanpa sertifikat).
- **Penyelarasan**: path `/opt` sudah tidak ada di runbook, pdp-incident, dan deploy (semua `/home/dandi/eventbemhim`). Email: `deploy.md` tabel env kini `MAIL_SMTP_RECIPIENT_ALLOWLIST=*` + `MAIL_SMTP_MAX_SENDS=0` dan peringatan bahwa allowlist kosong = tidak ada email (BL-03). Demo: `runbook.md` bagian seed/demo-reset menjelaskan pagar BL-13 (`DEMO_MODE=true` di `.env` + host demo terverifikasi, `CONFIRM=<hostname>`, cadangan otomatis sebelum DROP) dan stack demo BL-38; `deploy.md` tidak lagi menyuruh seed di produksi dan baris `DEMO_MODE` menjelaskan efeknya (login akun demo ditolak). Cloudflare: `cloudflare.md` bagian 2 dan 6, `deploy.md` bagian 4, dan kepala `nginx-existing.conf.example` kini mengikuti keputusan SSL Flexible (tanpa redirect di origin, Always Use HTTPS + HSTS di edge, urutan aman bila kelak ke Full (strict)); ditambah JS Detections dan Browser Cache TTL (BL-35).

### Verifikasi
- `scripts/ops/tests/hari-h.sh` (31 cek, `curl` tiruan, tanpa jaringan): ekspor dari alamat panel, query yang dipakai, org tersimpan, izin 600/700, escape HTML, konversi WIB (pecahan detik, offset), kolom NPM, nama tidak ke terminal, rahasia tidak di argv; hadir dry-run tanpa login, nomor hilang = tidak ada yang dicatat, validasi alasan (email, NPM, panjang), rentang salah, normalisasi kode, wajib `--yes` tanpa terminal, campuran 201/409/dilewati, galat server parsial = exit 1, login ulang saat 401. Dipanggil dari `run.sh` (job `ops` di ci.yml ikut menjalankannya).
- Belum diuji terhadap server sungguhan (agen dilarang menyentuh server/port 3017). Uji pertama sebaiknya saat gladi (manual-steps langkah 17: "Unduh dan cetak daftar hadir; uji backfill satu baris").

## Dokumen
- Baru (gelombang 2/3): `docs/ops/ci.md` (workflow, membuat rilis, format tag, tes integrasi di CI, pemindaian mingguan + tabel triase + hasil tinjauan, Dependabot + checklist PR, aturan pin action). Diperbarui: `deploy.md` bagian 5 (rilis lewat workflow, gerbang rilis, deploy pertama dengan skrip), `runbook.md` (exit 5 + bagian "Gerbang rilis"), `manual-steps.md` butir 13, `pengumpulan.md` (satu butir opsional bukti CI).
- Baru: `docs/ops/backup.md` (ringkasan, RPO/RTO, persiapan, konfigurasi, jadwal/retensi, uji restore + tabel catatan, restore produksi, operasi rutin, keamanan/PDP, pemecahan masalah).
- `docs/ops/deploy.md`: path server `/home/dandi/eventbemhim` (sebelumnya contoh `/opt`), `core.sshCommand` untuk deploy key, bagian 5 memakai `deploy.sh`, bagian 6 menunjuk backup.md (judul dan anchor dipertahankan karena dirujuk RETENSI.md, pdp-incident.md, manual-steps.md).
- `docs/ops/runbook.md`: bagian baru "Deploy dan rollback" (kode keluar, freeze H-1 sampai H+1, rollback manual, bila rollback gagal); bagian "Backup dan restore" menunjuk backup.md dengan catatan PDP tetap.
- `docs/ops/manual-steps.md` butir 12 dan `docs/ops/pdp-incident.md` (path repo, salin set backup sebagai bukti) diperbarui.

## Di luar wilayah (untuk orkestrator)
- `docs/pdp/RETENSI.md` baris "Backup basis data" masih menyebut "cron contoh"; sebaiknya "timer systemd, docs/ops/backup.md" (bukan wilayah F1).
- (Selesai di gelombang 3) `manual-steps.md` dan `cloudflare.md` sudah mengikuti keputusan SSL Flexible.
- `README.md` baris `make demo-reset DEMO_MODE=true CONFIRM=1`, `docs/PLAN.md` §10.7, dan `docs/MORNING_REPORT.md` baris 73 masih menulis `CONFIRM=1`, yang kini ditolak pagar BL-13; seharusnya `CONFIRM="$(hostname)"` (bukan wilayah F1).
- Target Makefile `backup`, `restore-test`, `deploy` (opsional, Makefile milik A).
