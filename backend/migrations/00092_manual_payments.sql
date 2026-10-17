-- 00092_manual_payments: pembayaran manual dicatat panitia (tunai/transfer, BL-47), penanda
-- mode sandbox per pembayaran (bukti pembayaran BL-46), dan akun tamu pendaftaran di tempat.
-- payments.sandbox: mode Tripay saat attempt dibuat. NULL = baris lama; sebelum paket ini semua
-- pembayaran online memakai sandbox, jadi NULL dibaca sebagai sandbox (gagal-tertutup: bukti
-- bayar baris lama tidak pernah tampil sebagai bukti sah). Pembayaran manual selalu false.
-- Aman untuk DB produksi berisi data: kolom nullable tanpa default (hanya katalog), tabel baru,
-- CHECK users superset nilai lama, lock_timeout mencegah antre lama.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE payments ADD COLUMN sandbox boolean;

-- Rincian pembayaran manual (payments.provider = 'manual'). proof = nomor kuitansi atau
-- referensi bukti transfer; note = catatan panitia. Keduanya teks bebas panitia: tidak
-- pernah masuk audit, outbox, maupun log.
CREATE TABLE manual_payments (
    payment_id  uuid        PRIMARY KEY REFERENCES payments (id) ON DELETE RESTRICT,
    channel     text        NOT NULL CHECK (channel IN ('cash', 'transfer')),
    proof       text        NOT NULL CHECK (char_length(btrim(proof)) BETWEEN 3 AND 100),
    note        text        NOT NULL CHECK (char_length(btrim(note)) BETWEEN 1 AND 500),
    -- Pencatat (panitia); sengaja tanpa FK, sama seperti aktor audit.
    recorded_by uuid,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- Catatan pembayaran manual tidak boleh dihapus role aplikasi. UPDATE tetap ada agar alur
-- penghapusan data pribadi bisa menyamarkan catatan.
REVOKE DELETE, TRUNCATE ON manual_payments FROM eventbem_app;

-- Akun tamu (walkin): tanpa sandi dan belum terverifikasi sampai peserta mengklaimnya lewat
-- atur ulang sandi (OTP ke email). Pembersih akun belum terverifikasi hanya menyasar
-- created_via = 'password', jadi akun tamu yang punya pendaftaran tidak ikut terhapus.
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_created_via_check;
ALTER TABLE users ADD CONSTRAINT users_created_via_check
    CHECK (created_via IN ('password', 'google', 'seed', 'admin', 'walkin'));

-- +goose Down
SET LOCAL lock_timeout = '5s';

UPDATE users SET created_via = 'admin' WHERE created_via = 'walkin';
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_created_via_check;
ALTER TABLE users ADD CONSTRAINT users_created_via_check
    CHECK (created_via IN ('password', 'google', 'seed', 'admin'));

DROP TABLE IF EXISTS manual_payments;
ALTER TABLE payments DROP COLUMN IF EXISTS sandbox;
