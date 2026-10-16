# Keputusan agen laporan M10a (draf awal)

Tanggal: 2026-10-17, sekitar 04:24-04:40 WIB. Ruang tulis: docs/laporan/** dan berkas ini saja.

1. **FR/NFR ditaruh di dalam 2.2** sebagai subjudul level 3 "Kebutuhan terukur". Ini mengikuti PLAN.md v2 final §10.4 (plan-delta §10b sempat menulis 2.3). Format dosen untuk Bab 2 hanya menyebut current state dan pain points, dan judul subbab wajib persis seperti dosen. TOC tetap level 1-2.
2. **Tanpa subbab 1.3 Metodologi.** Peta TOGAF ADM cukup satu kalimat di 1.1 agar Bab I tetap 1 halaman dan judul sesuai format dosen.
3. **referensi.json berisi 14 kandidat** (9 daring + materi P1-P5) ditambah 1 cadangan (RabbitMQ DLX, sudah terverifikasi). Semua URL dibuka langsung pada 2026-10-17. Yang sengaja tidak dimasukkan: Strangler Fig dari martinfowler.com (tidak ada di daftar tugas; P4 sudah memuat Strangler Fig).
   - OWASP: `url` diisi target pengalihan 308 (api-security.owasp.org); URL asal disimpan di `url_asal`.
   - NIST CSF 2.0: `url` = halaman abstrak CSRC (kutipan abstrak); kutipan enam fungsi diambil dari PDF (`url_pendukung`, diekstrak dengan pdftotext).
   - TOGAF: tahun 2022 diambil dari siaran pers peluncuran 10th Edition (25 April 2022).
   - Sumber web tanpa tanggal terbit: `tahun: null`, ditulis "t.t." plus tanggal akses.
   - Materi kuliah: `url: null`, tahun 2026 (semester 2026/2027), penerbit "Bahan ajar ... UNIPI". Kepanjangan nama UNIPI tidak ditulis karena tidak ada di sumber terverifikasi.
4. **Langkah BPMN as-is dan RACI yang tidak disebut dokumen tugas** diberi tanda "asumsi" dan `[[ISI: wawancara]]`. Tidak ada angka statistik yang dikarang.
5. **Nilai konfigurasi di draf memakai `{{c.*}}`** (short_code_len, access_token_ttl_min, webhook_tolerance_min, rabbit_delivery_limit, unverified_retention_days, gateway_port). constants.json tidak dibuat di sini (di luar tugas M10a); daftar kunci dan acuan PLAN.md ada di outline.md §4. Nama kunci `{{m.*}}` masih usulan dan perlu diselaraskan dengan generator metrics.json.
6. **Penugasan diagram G3.x (usulan):** G3.1 high-level, G3.2 context map + ACL, G3.3 sequence alur utama, G3.4 BPMN to-be, G4.1 roadmap, Lampiran = topologi deployment. Agen diagram boleh mengubahnya, lalu outline.md disesuaikan.
7. **identitas.example.json** memuat nama anggota seperti di PLAN.md §2. Semua NPM ditulis "[NPM]", termasuk ketua; tanggal "[[ISI]]". Nama dosen ditulis "Nana Supiana, S.Kom., M.Kom." sesuai EYD.
8. **Penanda gambar di draf**: `<!-- GAMBAR Gx.y: path -->` diikuti baris judul. Generator M10b perlu mengenali atau mengganti penanda ini.
9. **Panjang draf**: Bab I sekitar 335 token kata termasuk judul dan sitasi (sasaran ±300). Bab II sekitar 970 kata (sekitar 680 di dalam tabel) dengan 6 tabel dan 1 gambar, sehingga kemungkinan melebihi 3 halaman setelah dirender. Bila `check-report` memberi peringatan, M10b dapat meringkas Tabel 2.2 atau 2.3 terlebih dahulu.
10. **Tanda pisah**: draf tidak memakai tanda pisah dalam kalimat. Tanda pisah hanya muncul di dalam kutipan verbatim NIST yang ada di referensi.json.
11. **`graphify update .` tidak dijalankan**: perubahan hanya dokumen, bukan kode, dan graphify-out/ bukan direktori milik agen ini.
12. Humanizer, stop-slop, dan alat anti-deteksi tidak dipakai.
