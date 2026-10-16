# Diagram draw.io Eventbemhim

Sumber diagram laporan dan slide. Berkas `.drawio` berisi mxfile XML tidak terkompresi dan bisa dibuka langsung di draw.io; PNG di `png/` dipakai bersama oleh laporan dan slide.

| Kode | Berkas | Gambar | Subbab | Isi |
|---|---|---|---|---|
| G2.1 | `G2.1.drawio` | Gambar 2.1 | 2.1 | BPMN *as-is*: Google Form, transfer manual, WhatsApp, silo data per pihak |
| G3.1 | `G3.1.drawio` | Gambar 3.1 | 3.1 | *Blueprint* empat domain EA + lapisan + level integrasi L1–L4 |
| G3.2 | `G3.2.drawio` | Gambar 3.2 | 3.2 | *Context map* *bounded context* + ACL Tripay dan absensi |
| G3.3 | `G3.3.drawio` | Gambar 3.3 | 3.4 | *Sequence* bayar → tiket → pindai → hadir → sertifikat (api, *worker*, RabbitMQ, absensi, Tripay) |
| G3.4 | `G3.4.drawio` | Gambar 3.4 | 3.5 | Topologi *deployment* compose: jaringan `edge`, `core`, `partner`, `absensi_db`, `egress`; satu port publik; Cloudflare → nginx *existing* |
| G4.1 | `G4.1.drawio` | Gambar 4.1 | 4.1 | *Roadmap* lima fase P3 + TOGAF Fase F + Strangler Fig/Parallel Run |
| L.1 | `L.1.drawio` | Gambar L.1 | Lampiran | ERD ringkas DB `eventbem` dan DB `absensi` |

## Aturan ukuran huruf

Ukuran huruf di kanvas × (397 / lebar kanvas px) ≥ 8 pt (PLAN.md §10.4). Semua diagram memakai lebar kanvas sekitar 1.000 px (termasuk border ekspor) dan huruf minimum 21 px, sehingga huruf terkecil sekitar 8,3 pt saat gambar dicetak selebar teks (14 cm); pada lebar 16 cm hasilnya lebih besar lagi.

## Membangkitkan ulang, merender, dan memvalidasi

Dari root repo:

```sh
python3 docs/diagrams/tools/gen_diagrams.py            # tulis ulang .drawio + cek huruf
python3 docs/diagrams/tools/gen_diagrams.py --check    # cek huruf saja
for n in G2.1 G3.1 G3.2 G3.3 G3.4 G4.1 L.1; do
  drawio -x -f png -s 2 -b 16 -e -o docs/diagrams/png/$n.png docs/diagrams/$n.drawio
done
xmllint --noout --schema docs/diagrams/tools/mxfile.xsd docs/diagrams/*.drawio
```

`gen_diagrams.py` hanya memakai pustaka standar Python. Bila `.drawio` disunting manual di draw.io, pindahkan perubahan ke skrip sebelum menjalankannya lagi agar suntingan tidak tertimpa. `mxfile.xsd` adalah skema minimal buatan sendiri (bukan skema resmi draw.io) untuk memastikan berkas tidak terkompresi dan strukturnya utuh.
