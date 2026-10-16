# Architecture Decision Records (ADR)

Setiap ADR memakai format **Konteks, Keputusan, Alternatif, Konsekuensi** dan istilah materi kuliah P1–P5 ([glosarium](../architecture/glossary.md)). Keputusan kecil lain dicatat di `docs/DECISIONS.md`.

| No | Judul | Status | Pola/istilah dosen |
|---|---|---|---|
| [0001](0001-monolith-first-dan-mitra-terpisah.md) | Monolith-first modular untuk sistem inti, mitra absensi sebagai sistem terpisah | Diterima | Monolith vs SOA vs Microservices, bounded context, Strangler Fig, L1/L2, koreografi |
| [0002](0002-payment-gateway-tripay.md) | Payment gateway Tripay (sandbox) di balik `payment.Provider` | Diterima | Branch by Abstraction, Parallel Run, ACL |
| [0003](0003-waktu-dan-zona.md) | Waktu disimpan UTC, ditampilkan per zona event (default WIB) | Diterima | Data Architecture: standar data, konsistensi |
| [0004](0004-audit-trail-rantai-hmac.md) | Audit trail lintas sistem berbentuk rantai HMAC (tamper-evident) | Diterima | Audit trail (Wajib 2), least privilege |

Dasar penurunan bounded context: [decomposition.md](../architecture/decomposition.md).
