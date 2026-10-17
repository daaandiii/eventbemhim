-- 00103_announcements: pengumuman panitia ke peserta satu event dan promosi lintas event untuk
-- pemberi consent promotion (BL-59). Subjek dan isi ditulis panitia sebagai teks polos dan hanya
-- disimpan di sini: tidak masuk audit, outbox, maupun log. recipient_count = penerima hasil
-- fan-out worker. email_log.announcement_id mengaitkan email ke pengumuman untuk statistik
-- kiriman (nullable tanpa FK, sama seperti registration_id).
-- Aman untuk DB produksi berisi data: tabel baru (FK ke events/users divalidasi seketika karena
-- tabel kosong), kolom email_log nullable tanpa default (hanya katalog), indeks parsial kecil,
-- lock_timeout mencegah antre lama di belakang tx lain.

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE announcements (
    id              uuid        PRIMARY KEY,
    org_id          uuid        NOT NULL,
    event_id        uuid        NOT NULL,
    audience        text        NOT NULL CHECK (audience IN ('confirmed', 'attended', 'promotion')),
    subject         text        NOT NULL CHECK (char_length(subject) BETWEEN 3 AND 120),
    body            text        NOT NULL CHECK (char_length(body) BETWEEN 10 AND 3000),
    recipient_count int         NOT NULL DEFAULT 0 CHECK (recipient_count >= 0),
    created_by      uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    fanned_out_at   timestamptz,
    FOREIGN KEY (event_id, org_id) REFERENCES events (id, org_id) ON DELETE RESTRICT
);

-- Daftar dan batas 3 pengumuman per event per 24 jam.
CREATE INDEX announcements_event_created_idx ON announcements (event_id, created_at DESC);

ALTER TABLE email_log ADD COLUMN IF NOT EXISTS announcement_id uuid;
-- Statistik kiriman per pengumuman.
CREATE INDEX IF NOT EXISTS email_log_announcement_idx ON email_log (announcement_id, status)
    WHERE announcement_id IS NOT NULL;

-- +goose Down
SET LOCAL lock_timeout = '5s';

DROP INDEX IF EXISTS email_log_announcement_idx;
ALTER TABLE email_log DROP COLUMN IF EXISTS announcement_id;
DROP TABLE IF EXISTS announcements;
