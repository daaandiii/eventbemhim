# A1b: paket platform Go (keputusan default)

Ditulis oleh agen A1b. Kontrak sumber: tugas A1b + docs/spec/plan-delta.md §8.

## Signature yang menyimpang dari ringkasan kontrak (karena siklus impor)

- `audit` tidak boleh mengimpor `db`/`deps` (db -> audit). Maka:
  - `audit.Verify(ctx, q audit.Querier, keys *audit.Keyring) (audit.Result, error)`; `Result{ValidUntilSeq, FirstBrokenSeq, Head{Seq,LastMAC}, CheckpointOK, CheckpointSeq}` + `Valid()`.
  - `audit.RunCheckpointer(ctx, pool *pgxpool.Pool, log *slog.Logger) error` (poll 5 dtk; checkpoint bila >= 50 entri baru atau >= 1 mnt). `audit.Checkpoint(ctx, pool)` untuk sekali jalan.
  - Event keamanan gagal: `d.DB.WriteAuditStandalone(ctx, audit.Entry)` (atau `chain.WriteStandalone(ctx, pool, e)`), tx terpisah.
- `outbox.RunRelay(ctx, pool, log)` adalah stub di `internal/outbox/relay.go`; A2-async menimpa berkas itu dan boleh mengubah signature (lalu memperbarui `internal/workerapp/wire.go`).
- Consumer domain berbentuk fungsi `Consumer(d deps.Deps) mq.Consumer`. Job latar: `RunSweeper/RunAutoClose/RunCleanup/Run(ctx, d deps.Deps) error`.
- `workerapp.RunConsumers` (variabel fungsi) adalah stub runner; A2-async mengganti isinya dengan runner di paket `mq`.
- `deps.Clock` didefinisikan di `deps` (platform belum punya Clock). `deps.Deps.Absensi` dibuat lewat `deps.AbsensiFromEnv` (nil bila env kosong).

## Audit

- Kunci `AUDIT_HMAC_KEY` berformat `kid:hex[,kid:hex]`; tanpa `kid:` diberi kid `k1`; nilai non-hex dipakai sebagai byte mentah; minimal 32 byte. api dan worker menolak start bila kosong/tidak valid.
- Kolom nullable disimpan NULL bila string kosong; canonicalPayload memakai "" untuk NULL. `details_text` = json.Marshal(map) (kunci terurut), nil -> `{}`. `kid` dan `correlation_id` tidak ikut MAC (sesuai §8(3)).
- `uuid` memakai paket stdlib Go 1.27 (`uuid.UUID`); dikirim ke pgx sebagai string dengan cast `::uuid` agar tidak bergantung pada codec [16]byte.
- Log jangkar `audit_append` (seq, action, mac) ditulis SETELAH COMMIT, bukan sebelum.
- InTx dengan entri audit tetapi tanpa Chain mengembalikan `audit.ErrNoChain` (tidak diam-diam hilang).

## db

- `Tx.Audit/Emit/MarkProcessed` memakai ctx milik InTx (request_id, correlation_id, IP diambil saat `Audit` dipanggil).
- `WithAdvisoryLock` = session lock `pg_try_advisory_lock` di koneksi khusus, tidak menunggu; mengembalikan `db.ErrLockNotAcquired` bila dipegang proses lain.

## httpx

- `NewRegistrar(root, guards)`; pola boleh ditulis `/events` atau `/api/v1/events`. Public/HMACTripay/HMACAbsensi default passthrough (verifikasi HMAC di handler). Participant/Admin/OrgMember/Internal wajib punya guard; `Handle` panic bila tidak ada. `CheckPolicies()` (chi.Walk) dipanggil di newRouter dan panic bila ada rute /api/v1 tanpa policy.
- `Decode`: Content-Type harus JSON (kosong diterima), field asing 400, > 1 MiB 413, nilai ganda 400.

## authn

- JWT issuer = audience = PUBLIC_BASE_URL. `Issuer.Parse` -> `(userID, tv, error)`; semua kegagalan = `ErrInvalidToken`.
- `authn.Guards(membership)`: Participant=RequireAuth, Admin=RequireAdmin, OrgMember=RequireOrgMember (URL param `{orgID}`, non-anggota 404; bila membership nil -> 503 fail-closed), Internal=404 di API publik.
- `Authenticate` tanpa header Authorization meneruskan tanpa principal; token tidak valid/tv usang -> 401; loader error lain -> 503.
- Hook `authHooks(d)` di `cmd/api/main.go` mengembalikan (nil, nil) sampai A2-auth mengisi PrincipalLoader dan OrgMembership; selama nil, rute Participant/Admin selalu 401.
- Kunci tunggal (AUTH_CODE_KEY, OAUTH_COOKIE_KEY; di .env 64 hex = 32 byte) diurai dengan `authn.ParseKey(name, value)`.
- OTP: `CodeMAC` atas `user|purpose|code`; `SealCode/OpenCode` AES-256-GCM, kunci = HMAC(AUTH_CODE_KEY, "eventbemhim/auth-code-enc"), AAD = id auth_code. Sealer cookie OAuth: kunci turunan "oauth-cookie", AAD = nama cookie.
