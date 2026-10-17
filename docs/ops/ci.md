# CI, rilis, dan pemindaian keamanan

Dokumen ini menjelaskan workflow GitHub Actions, cara membuat tag rilis yang boleh di-deploy, dan cara menindaklanjuti pemindaian keamanan mingguan. Deploy ke server ada di [deploy.md](deploy.md), backup di [backup.md](backup.md).

| Workflow | Pemicu | Isi | Bila gagal |
|---|---|---|---|
| `ci.yml` | push ke `main` dan PR (kecuali `docs/**`), manual, dipanggil `release` | `go mod verify`, `go vet`, tes unit, govulncheck (backend, absensi); `npm ci`, `npm audit`, build, vitest (web); skrip ops; gitleaks seluruh riwayat | perbaiki sebelum rilis; `make dod` membaca run terakhir workflow ini |
| `integration.yml` | push ke `main` dan PR yang mengubah `backend/**` atau `absensi/**`, manual, dipanggil `release` | `go vet -tags integration` + `go test -tags integration -count=1 ./...` dengan PostgreSQL dan RabbitMQ sungguhan (testcontainers) | regresi migrasi, SQL, transaksi, atau alur pembayaran |
| `security.yml` | Senin 06.37 WIB, manual | govulncheck, npm audit, trivy untuk image kontainer | ada CVE baru, lihat bagian 3 |
| `release.yml` | manual dengan nama tag | `ci` + `integration` pada commit yang sama, lalu tag anotasi | tag tidak dibuat |
| `dependabot.yml` | bulanan | PR pembaruan versi (Go, npm, action, image) | lihat bagian 4 |

Semua action dipin ke SHA commit dengan komentar versi, izin token default `contents: read`, dan e2e compose (`make e2e`) tetap dijalankan manual karena memerlukan kredensial sandbox Tripay dan `.env` lengkap.

## 1. Membuat rilis

Deploy produksi hanya menerima tag yang dibuat workflow `release`. Workflow ini menjalankan seluruh `ci` dan `integration` pada commit yang akan di-tag, lalu membuat tag anotasi bila keduanya lulus.

```bash
gh workflow run release.yml --ref main -f tag=v1.4.0   # atau: Actions → release → Run workflow
gh run watch                                            # pantau; perkiraan 10 sampai 15 menit
git fetch --tags && git cat-file -p v1.4.0              # cek pesan tag (lihat format di bawah)
```

Lalu deploy di server: `scripts/ops/deploy.sh v1.4.0` ([deploy.md bagian 5](deploy.md#5-update-versi)).

Aturan:
- Nama tag `vMAJOR.MINOR[.PATCH][-akhiran]`, misalnya `v1.4.0` atau `v1.4.1-hotfix.1`. Workflow menolak nama yang salah format atau tag yang sudah ada. Tag rilis tidak pernah dipindah; perbaikan memakai nomor baru.
- Jalankan dari cabang `main`. Dari cabang lain tetap bisa, tetapi run diberi peringatan dan cabangnya tercatat di pesan tag.
- Bila satu job gagal karena gangguan lingkungan (misalnya batas tarik image Docker Hub), pakai **Re-run failed jobs** pada run yang sama. Job `tag` baru berjalan setelah `ci` dan `integration` lulus.
- Commit yang di-tag adalah ujung cabang saat workflow dimulai (`GITHUB_SHA`), bukan saat job terakhir selesai. Push baru selama rilis berjalan tidak ikut.

Format pesan tag ini adalah kontrak dengan `deploy.sh`, jadi jangan diubah sepihak:

```
Rilis v1.4.0

Gerbang-Rilis: lulus
Run: https://github.com/daaandiii/eventbemhim/actions/runs/<id>
Commit: <sha commit 40 karakter>
Cabang: main
Diperiksa: ci (go, web, ops, gitleaks) + integration (backend, absensi)
```

`deploy.sh` menolak deploy (exit 5) bila ref bukan tag anotasi yang memuat `Gerbang-Rilis: lulus` dan `Commit:` yang sama dengan commit tag itu. Penolakan juga berlaku untuk commit, cabang, dan tag manual. Penanda ini bukan tanda tangan kriptografis; fungsinya mencegah kode yang belum teruji ikut ter-deploy tanpa sengaja. Untuk keadaan darurat, misalnya kuota Actions habis atau GitHub sedang gangguan, jalankan dulu `make test-integration` di Mac lalu `scripts/ops/deploy.sh <ref> --allow-unverified "<alasan>"`. Alasannya tercatat di riwayat deploy dan `last-deploy.state`.

Tag pengumpulan tugas (`v1.0-pengumpulan`, [pengumpulan.md](pengumpulan.md)) bukan tag deploy dan tetap boleh dibuat manual. Bila ingin bukti CI untuk dosen, buat tag itu lewat workflow ini (`-f tag=v1.0-pengumpulan` lolos validasi nama) atau jalankan `gh workflow run integration.yml --ref v1.0-pengumpulan` setelah tag didorong.

Pengerasan opsional: Settings → Rules → Rulesets → **New tag ruleset**, target `v*`, aktifkan *Restrict updates* dan *Restrict deletions* agar tag rilis tidak bisa dipindah atau dihapus. Jangan aktifkan *Restrict creations* karena workflow `release` membuat tag dengan `GITHUB_TOKEN`.

## 2. Tes integrasi di CI

- Isi: semua berkas `*_integration_test.go` (migrasi, SQL dan transaksi, alur pembayaran dan registrasi, outbox/RabbitMQ, keamanan `TestSecurity_*`) ditambah tes unit, untuk `backend` dan `absensi`, di runner `ubuntu-24.04` yang sudah memiliki Docker.
- Image tes sama dengan image compose dan dipin digest: `backend/internal/testutil/postgres.go`, `absensi/internal/testpg/testpg.go`, serta konstanta `rabbitImage` di `backend/internal/{mq,notify,ops}` dan `backend/internal/stream/feed_integration_test.go`. Ryuk dimatikan di CI karena runner sekali pakai, sehingga tarikan image dari Docker Hub lebih sedikit.
- Menjalankan lokal: `make test-integration` (lewat kunci `scripts/agent/heavy.sh`).
- Kuota: repo ini privat, jadi menit Actions terbatas (paket Free 2.000 menit per bulan). `integration` hanya jalan bila kode Go berubah, dan push baru membatalkan run lama pada cabang yang sama. Pantau pemakaiannya di Settings → Billing. Bila kuota habis, semua workflow termasuk `release` berhenti sampai bulan berikutnya; pakai jalur darurat di bagian 1.

## 3. Pemindaian mingguan

`security.yml` berjalan setiap Senin 06.37 WIB (dan manual: Actions → security → Run workflow). Hasilnya ada di halaman **Summary** run; bila gagal, GitHub mengirim email ke pengubah terakhir jadwal workflow.

| Job | Gerbang (gagal bila) | Informasi tambahan di Summary |
|---|---|---|
| govulncheck (backend, absensi) | ada kerentanan yang **terpanggil** | semua temuan termasuk paket yang diimpor tanpa terpanggil dan modul yang hanya dibutuhkan, beserta versi perbaikan |
| npm audit | `high` atau lebih di dependensi produksi `web` | jumlah per tingkat untuk `web` (termasuk dev), `web/e2e`, `docs/tools` |
| trivy (image) | image sendiri (`api`, `worker`, `absensi`, `web`, `gateway`, dibangun dari Dockerfile tanpa push): HIGH atau CRITICAL yang sudah ada perbaikannya. Image pihak ketiga ber-digest di `docker-compose.yml` (`postgres`, `rabbitmq`): CRITICAL | tabel per image, rincian CVE, HIGH pihak ketiga sebagai peringatan |

Logika trivy ada di [`scripts/ops/security-scan.sh`](../../scripts/ops/security-scan.sh) (diuji `scripts/ops/tests/run.sh`). Skrip yang sama bisa memindai image yang sedang berjalan di server bila trivy terpasang di sana (opsional): `SCAN_IMAGE_PREFIX=eventbemhim SCAN_IMAGE_TAG=local scripts/ops/security-scan.sh images --no-build`.

Tindak lanjut bila run gagal:

| Temuan | Tindakan |
|---|---|
| govulncheck: **TERPANGGIL** | Naikkan modul ke versi perbaikan (`go get <modul>@<versi> && go mod tidy`), atau naikkan Go bila temuannya di stdlib: `toolchain` di `go.mod`, image `golang` di Dockerfile, dan `go-version` di workflow. Lalu PR, CI hijau, rilis, deploy. |
| npm audit high (produksi) | `npm audit fix` atau naikkan paket langsung di `web`, lalu PR seperti biasa. |
| trivy image sendiri | Biasanya image dasar (alpine/distroless/nginx) atau stdlib Go di biner. Gabungkan PR Dependabot `docker` yang memperbarui digest, atau naikkan versi Go, lalu rilis dan deploy. |
| trivy pihak ketiga CRITICAL | Naikkan tag/digest di `docker-compose.yml` (PR Dependabot `docker-compose`) dan samakan konstanta image tes di bagian 2 dalam PR yang sama, agar `integration` menguji versi yang sama. |
| Positif palsu yang sudah dinilai | `.trivyignore` di akar repo: satu ID CVE per baris dengan komentar alasan, penilai, dan tanggal tinjau ulang. |

Pengecualian bawaan: temuan pada `usr/local/bin/gosu` di image pihak ketiga tidak ikut gerbang (`SCAN_EXEMPT_TARGETS`) tetapi tetap dicantumkan sebagai "dikecualikan". gosu di image postgres resmi hanya dipakai entrypoint saat kontainer mulai untuk turun hak akses, lalu digantikan proses postgres lewat `exec` tanpa pernah menerima input jaringan. Karena itu CVE pustaka standar Go di dalamnya tidak terjangkau; pengelola gosu dan image resmi Docker memperlakukannya sebagai positif palsu dan baru membangun ulang bila govulncheck menemukan jalur yang terpanggil. Pengecualian ini tidak berlaku untuk image sendiri.

Hasil tinjauan awal (17-10-2026, sebelum workflow pertama jalan):
- govulncheck `-show verbose`: backend 0 terpanggil, 0 diimpor, 1 modul: **GO-2026-5932** (`golang.org/x/crypto/openpgp` tidak dirawat, tanpa versi perbaikan). Paket itu tidak diimpor kode mana pun, jadi tidak ada tindakan. Jangan pernah mengimpor `golang.org/x/crypto/openpgp`. absensi: tidak ada temuan.
- npm audit: `web` 0 (termasuk dev), `web/e2e` 0, `docs/tools` 2 high (`image-size` lewat `pptxgenjs`, DoS saat membaca gambar). `docs/tools` hanya alat lokal pembangun slide dari gambar milik sendiri, dan perbaikannya menuntut `pptxgenjs` versi major lain, jadi tidak diubah agar pembangunan slide tugas tetap stabil.
- trivy 0.75.0 terhadap image lokal (arm64): kelima image sendiri dan rabbitmq tanpa HIGH/CRITICAL yang bisa diperbaiki; postgres 1 CRITICAL + 24 HIGH, semuanya stdlib Go 1.24.6 di gosu (dikecualikan, lihat di atas).

## 4. Dependabot

`.github/dependabot.yml` membuka PR pembaruan **versi** sebulan sekali (tanggal 1, 07.00 WIB) untuk modul Go (`backend`, `absensi`), npm (`web`), action, image dasar di Dockerfile, dan image di `docker-compose.yml`. Minor dan patch dikelompokkan per ekosistem, dan versi baru baru diusulkan 7 hari setelah terbit (`cooldown`) sebagai perlindungan dari paket yang disusupi segera setelah rilis. Major PostgreSQL, seri baru RabbitMQ, major Node, dan minor nginx (seri mainline) tidak diusulkan; naikkan manual setelah diuji. `docs/tools` dan `web/e2e` sengaja tidak diberi pembaruan versi.

Pembaruan **keamanan** tidak menunggu jadwal. Aktifkan sekali (perlu hak admin repo):
- Settings → Advanced Security (atau Code security): **Dependency graph**, **Dependabot alerts**, **Dependabot security updates**; atau
- `gh api -X PUT repos/daaandiii/eventbemhim/vulnerability-alerts` lalu `gh api -X PUT repos/daaandiii/eventbemhim/automated-security-fixes`.

Checklist sebelum menggabungkan PR Dependabot:
1. `ci` hijau; untuk PR Go juga `integration`.
2. Untuk major, baca catatan rilisnya.
3. Jangan menggabungkan saat freeze H-1 sampai H+1 event; rilis dan deploy di jam sepi.
4. PR image `postgres` atau `rabbitmq` di compose: samakan konstanta image tes (bagian 2) di PR yang sama.
5. PR yang menaikkan Go di Dockerfile: samakan `go-version` di workflow dan `toolchain` di `go.mod`.

## 5. Menambah atau menaikkan action

- Pin ke SHA commit, bukan tag: `gh api repos/<pemilik>/<repo>/git/ref/tags/<tag>`. Bila `object.type` = `tag`, ambil commitnya dengan `gh api repos/<pemilik>/<repo>/git/tags/<sha>`. Tulis versinya sebagai komentar (`@<sha> # vX.Y.Z`).
- Pilih rilis yang sudah berumur minimal 2 minggu, baca `action.yml`-nya, dan pastikan action lain yang dipanggilnya juga dipin SHA. Ini relevan karena tag `aquasecurity/trivy-action` dan `setup-trivy` pernah dibajak pada 19 Maret 2026 ([GHSA-69fq-xp46-6x23](https://github.com/advisories/GHSA-69fq-xp46-6x23)); yang dipakai di sini `setup-trivy` v0.3.1 dan trivy v0.75.0, keduanya terbit setelah perbaikan.
- Versi trivy di `security.yml` (`version: v0.75.0`) tidak diperbarui Dependabot; naikkan manual dengan aturan yang sama.
- Setiap perubahan workflow diperiksa dengan [actionlint](https://github.com/rhysd/actionlint) sebelum di-commit.
