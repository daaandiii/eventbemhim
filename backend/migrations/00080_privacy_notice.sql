-- 00080_privacy_notice: Pemberitahuan Privasi versi aktif dibuat oleh migrasi,
-- bukan oleh seed demo (BL-01). Tanpa baris ini register email ditolak
-- ("Versi pemberitahuan privasi tidak dikenal") dan pendaftaran event ditolak
-- (NOTICE_VERSION_UNKNOWN). Nilai sama persis dengan auth.NoticeV1 dan baris
-- yang dulu ditulis seed (versi 1.0, sha256 teks kanonik seed), sehingga consent
-- yang sudah ada tetap cocok; effective_at = 17 Oktober 2026 00.00 WIB, sama
-- dengan privacyNotice.date di web/src/config.ts. Baris yang sudah ada (DB demo
-- hasil seed) tidak diubah. Versi berikutnya = migrasi baru (INSERT), bukan
-- UPDATE baris lama.

-- +goose Up
INSERT INTO privacy_notices (version, sha256, effective_at)
VALUES ('1.0', 'e52c572b4eacefced9a214938c160caf120b4db6283f6403ef0e303097c04c69', '2026-10-17 00:00:00+07')
ON CONFLICT (version) DO NOTHING;

-- Consent merujuk versi (FK); teks dan hash versi yang sudah dirujuk tidak boleh
-- diubah atau dihapus oleh role aplikasi. Versi baru tetap bisa ditambah (INSERT).
REVOKE UPDATE, DELETE, TRUNCATE ON privacy_notices FROM eventbem_app;

-- +goose Down
GRANT UPDATE, DELETE ON privacy_notices TO eventbem_app;

DELETE FROM privacy_notices p
WHERE p.version = '1.0'
  AND NOT EXISTS (SELECT 1 FROM consents c WHERE c.notice_version = p.version);
