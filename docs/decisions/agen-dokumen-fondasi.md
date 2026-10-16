# Keputusan agen dokumen fondasi (M0)

Agen ini menulis `docs/KETENTUAN_DOSEN.md`, `docs/adr/0001–0004`, `docs/architecture/{decomposition,glossary}.md`, dan `docs/ops/{deploy,manual-steps,cloudflare,runbook}.md` + `docs/ops/nginx-existing.conf.example`. Default yang diambil tanpa bertanya ke user:

1. **Kutipan dosen:** sumber `~/.eventbemhim/dosen/tugas.txt` (dicatat hash SHA-256 di dokumen). Teks tidak diubah, termasuk kata "pemeran" pada kriteria Presentasi (diberi catatan penyalin) dan "NIM" pada format laporan (keputusan user NPM ditulis di catatan prioritas, bukan dengan menyunting kutipan). Tabel 6 tema dan contoh tema luar tidak disalin; hanya baris K3 sesuai tugas.
2. **ADR:** format Konteks, Keputusan, Alternatif, Konsekuensi, ditambah baris status/tanggal/terkait. Domain status pembayaran disalin dari PLAN §4b agar ADR-0002 tidak menyimpang dari kode.
3. **Decomposition:** iterasi langkah 5 ditulis sebagai "varian yang diuji lalu diperbaiki" (bukan klaim riwayat), agar tidak menjadi klaim faktual palsu di laporan. Kolom "Domain EA" adalah pemetaan agen, bukan dari PLAN.
4. **Glosarium:** ACL ditandai sebagai istilah DDD karena tidak ditemukan di slide P1–P5; CQRS/MDM/SSO dijelaskan karena muncul di kriteria penilaian.
5. **nginx existing:** HSTS sengaja tidak dipasang di nginx (ditaruh di Cloudflare) agar "HSTS di satu tempat"; `map $connection_upgrade` memakai `''` (bukan `close`) supaya keepalive upstream tetap berfungsi; daftar IP Cloudflare ditulis dari publikasi Cloudflare yang diketahui, dengan instruksi memperbarui dari cloudflare.com/ips.
6. **Backup:** `pg_dump -Fc` lewat `docker compose exec -T` memakai superuser `postgres` (core) dan `absensi` (mitra) melalui socket lokal kontainer; retensi contoh 14 hari.
7. **Cloudflare Tunnel:** dijalankan foreground dengan nama tunnel dan file config sendiri (`eventbemhim`), tanpa memasang service, karena ada tunnel lain yang berjalan di Mac dan sistem Mac tidak boleh diubah.
8. **Runbook:** health `/readyz` tidak diuji lewat gateway (rute `/` jatuh ke SPA yang selalu 200); kesiapan DB diuji dengan `pg_isready`. Perilaku `db-init`/`rabbit-init` saat password berubah belum terverifikasi, jadi runbook memberi langkah cek + jalur manual.
9. **Tautan:** dokumen milik agen lain yang mungkin belum ada (`docs/ops/pengumpulan.md`, `docs/laporan/identitas.local.json`, `.env.example`, `Makefile`) ditulis sebagai teks kode, bukan tautan, agar tidak ada tautan rusak.
