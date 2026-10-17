# BL-60: Peran panitia per organisasi (RBAC) dan kelola anggota oleh ketua

## Model

- `org_members.role` (migrasi `00130_org_member_roles.sql`): `ketua | bendahara | sekretaris | gerbang | anggota`,
  NOT NULL DEFAULT `'anggota'`, CHECK.
- **Backfill: semua anggota yang sudah ada dijadikan `ketua`.** Alasan: sebelum BL-60 semua anggota punya hak
  penuh; menurunkan mereka ke `anggota` akan memutus akses produksi/demo (kas, gerbang, tutup event) saat
  migrasi dijalankan. Ketua lalu menurunkan peran anggota lain lewat halaman Anggota. Anggota baru setelah
  migrasi default `anggota` (least privilege).
- Admin efektif (role admin + email di ADMIN_EMAILS) tetap boleh semuanya di semua org. Akses admin non-anggota
  tetap diaudit `admin.cross_org_access` seperti sebelumnya. Admin yang juga anggota melewati pemeriksaan peran.

## Penegakan

- Rute panel org didaftarkan lewat `httpx.Registrar.HandleOrg(method, pattern, httpx.OrgRole(...), h)`.
  `Handle(..., httpx.OrgMember, ...)` panic, sehingga rute org tanpa himpunan peran tidak bisa didaftarkan.
- Urutan: guard keanggotaan (`authn.RequireOrgMember`, non-anggota 404 agar org tidak bocor) lalu pemeriksaan
  peran (peran tidak cukup 403 `FORBIDDEN_ROLE`, problem+json berbahasa Indonesia).
- `Registrar.CheckPolicies` (chi.Walk) gagal bila ada rute di bawah `/api/v1/orgs/{orgID}` yang bukan policy
  OrgMember dengan himpunan peran tidak kosong. Tes `TestOrgRoleMatrix` (cmd/api) mencocokkan seluruh rute org
  dengan tabel di bawah dan dengan `x-org-roles` di `openapi.yaml`.

## Matriks

K = ketua, B = bendahara, S = sekretaris, G = gerbang, A = anggota. Semua = K B S G A.

Prinsip: semua tampilan baca (GET JSON) terbuka untuk semua peran ("anggota minimal hak baca"); tulis, ekspor
berkas, dan dokumen keuangan dibatasi sesuai tugas. Pengecualian baca: antrean tinjauan pembayaran dan kuitansi
(berisi bukti transfer) hanya K+B; log audit org hanya K (pengawasan).

| Kelompok | Rute | Peran |
|---|---|---|
| Lihat | GET events, GET event, GET event cancel (info), GET event close (info), GET contact, GET poster, GET participants, GET participants/{userId}/360, GET dashboard, GET registrations/{id}/emails, GET announcements, GET ledger, GET ledger/reconciliation, GET refunds, GET finance-summary, GET certificates, GET gates, GET gates/scans, GET attendance-summary, POST stream/ticket, GET members | Semua |
| Kelola event | POST events, PATCH event, PUT/DELETE poster, PUT contact, POST certificate/preview, POST certificates/{id}/reissue | K S |
| Komunikasi | POST announcements, POST announcements/preview, POST registrations/{id}/emails/ticket/resend | K S |
| Ekspor peserta | GET participants/export | K S |
| Kas | POST ledger/sponsor, ledger/expense, ledger/payout, ledger/{id}/reverse; GET ledger/export; GET payments/export; POST refunds/{id}/mark-completed, refunds/{id}/decide; GET payments/review; POST payments/{id}/review; POST registrations/{id}/manual-payment; GET payments/{id}/receipt | K B |
| Gerbang | POST gates, DELETE gates/{deviceID}, POST gates/resync, POST attendances/manual | K G |
| Meja registrasi | POST walkins (mendaftarkan peserta di pintu; event berbayar mencatat pembayaran tunai) | K G B |
| Ketua | POST events/{id}/close, POST events/{id}/cancel, GET audit, POST members, PATCH members/{userId}, DELETE members/{userId} | K |

Admin efektif: semua rute.

## API anggota

- `GET /api/v1/orgs/{orgId}/members` (semua peran): `{items: OrgMember[], pagination}`; OrgMember kini membawa `role`.
- `POST /api/v1/orgs/{orgId}/members` (K) `{email, role}`: akun harus ada, belum dihapus, dan email terverifikasi
  (422 `USER_NOT_ELIGIBLE`), 409 `ALREADY_MEMBER`, 422 `INVALID_ROLE`. Audit `org.member_added` `{role}`.
- `PATCH /api/v1/orgs/{orgId}/members/{userId}` (K) `{role}`: 200 OrgMember. Audit `org.member_role_changed`
  `{from, to}` (tanpa audit bila tidak berubah). 404 bila bukan anggota.
- `DELETE /api/v1/orgs/{orgId}/members/{userId}` (K): 204. Audit `org.member_removed` `{role}`.
- Org tidak boleh tanpa ketua: menurunkan atau mengeluarkan ketua terakhir = 409 `LAST_KETUA`. Baris organisasi
  dikunci `FOR UPDATE` agar dua ketua tidak saling menurunkan bersamaan.
- `GET /api/v1/me`: `memberships[].role`.
- Endpoint admin `/admin/orgs/{orgId}/members`: `role` di respons; POST menerima `role` opsional (bawaan `ketua`
  bila org belum punya ketua, selain itu `anggota`); DELETE menolak 409 `LAST_KETUA` bila masih ada anggota lain
  tetapi tidak ada ketua tersisa (mengeluarkan anggota terakhir tetap boleh; admin dapat menambah ulang).

## Seed

Panitia demo menjadi ketua. Ditambah satu akun demo per peran lain di org demo pertama:
`bendahara@example.com`, `sekretaris@example.com`, `gerbang@example.com`, `anggota@example.com` (sandi DEMO_PASSWORD).

## Web

- Peran dari `me.memberships[].role`; admin efektif diperlakukan boleh semua. Peta izin di
  `web/src/features/panel/roles.ts` (cermin tabel di atas).
- Aksi yang tidak diizinkan disembunyikan atau dinonaktifkan dengan penjelasan; 403 `FORBIDDEN_ROLE` tetap
  ditangani dengan salinan yang jelas.
- Halaman "Anggota" (`/panel/:orgId/anggota`): ketua menambah, mengubah peran, mengeluarkan; peran lain melihat.
