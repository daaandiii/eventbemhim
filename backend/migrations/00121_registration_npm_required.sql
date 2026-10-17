-- 00121_registration_npm_required: bukti per pendaftaran bahwa event mewajibkan NPM saat
-- pendaftaran dibuat (BL-18, jalur E1). Ekspor daftar peserta hanya membawa users.npm untuk
-- pendaftaran bertanda ini, sehingga requires_npm yang dinyalakan setelah ada pendaftar tidak
-- membuka NPM yang tidak pernah diberikan untuk event itu. Paket registration mengisinya saat
-- POST /events/{eventId}/registrations dari baris event yang sudah dikunci (NPM sudah dicek).
--
-- Aman untuk DB produksi berisi data: ADD COLUMN dengan default konstan hanya mengubah katalog
-- (tanpa rewrite tabel), dan lock_timeout mencegah antre lama di belakang transaksi lain.
--
-- Backfill pendaftaran lama dibuat konservatif (gagal-tertutup): true hanya bila event kini
-- requires_npm DAN audit tidak mencatat perubahan requires_npm (details.fields pada audit event)
-- setelah audit registration.created pendaftaran itu. Pendaftaran dan PATCH event sama-sama
-- mengunci baris event lalu menulis audit tepat sebelum COMMIT, jadi urutan seq audit sama dengan
-- urutan keduanya. Pendaftaran tanpa audit registration.created (data seed/impor) tetap false.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE registrations
    ADD COLUMN npm_required boolean NOT NULL DEFAULT false;

UPDATE registrations r
SET npm_required = true
FROM events e
WHERE e.id = r.event_id
  AND e.requires_npm
  AND EXISTS (
      SELECT 1 FROM audit_log ra
      WHERE ra.entity_type = 'registration' AND ra.entity_id = r.id::text
        AND ra.action = 'registration.created'
        AND NOT EXISTS (
            SELECT 1 FROM audit_log ea
            WHERE ea.entity_type = 'event' AND ea.entity_id = e.id::text
              AND ea.seq > ra.seq
              AND ea.details -> 'fields' @> '["requires_npm"]'));

-- +goose Down
SET LOCAL lock_timeout = '5s';

ALTER TABLE registrations
    DROP COLUMN IF EXISTS npm_required;
