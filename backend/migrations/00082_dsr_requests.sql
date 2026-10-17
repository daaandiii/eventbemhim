-- 00082_dsr_requests: permintaan hak subjek data (UU PDP Pasal 5-14) yang masuk di luar
-- fitur mandiri, mis. lewat email ke pengendali (BL-80). Admin mencatat permintaan,
-- memantau tenggat 3 x 24 jam, lalu mengekspor atau menghapus data atas nama subjek
-- lewat endpoint admin yang diaudit. Tabel baru, aman untuk DB produksi berisi data.

-- +goose Up
CREATE TABLE dsr_requests (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- NULL bila akun subjek terhapus permanen (pembersihan akun belum terverifikasi).
    user_id     uuid        REFERENCES users (id) ON DELETE SET NULL,
    kind        text        NOT NULL CHECK (kind IN ('access', 'rectification', 'erasure', 'restriction',
                                                     'consent_withdrawal', 'objection', 'other')),
    status      text        NOT NULL DEFAULT 'received'
                            CHECK (status IN ('received', 'in_progress', 'completed', 'rejected')),
    received_at timestamptz NOT NULL,
    -- Tenggat = received_at + 72 jam (diisi aplikasi).
    due_at      timestamptz NOT NULL CHECK (due_at > received_at),
    -- Catatan admin (langkah tindak lanjut, alasan penolakan). Jangan memuat data
    -- pribadi yang tidak perlu; tidak pernah disalin ke audit atau outbox.
    note        text        CHECK (note IS NULL OR char_length(note) BETWEEN 1 AND 1000),
    created_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
    handled_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
    resolved_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT dsr_requests_resolved_check CHECK ((status IN ('completed', 'rejected')) = (resolved_at IS NOT NULL)),
    CONSTRAINT dsr_requests_rejected_note_check CHECK (status <> 'rejected' OR note IS NOT NULL)
);

CREATE INDEX dsr_requests_open_due_idx ON dsr_requests (due_at) WHERE status IN ('received', 'in_progress');
CREATE INDEX dsr_requests_created_idx ON dsr_requests (created_at DESC, id DESC);
CREATE INDEX dsr_requests_user_idx ON dsr_requests (user_id);

-- Bukti penanganan permintaan tidak boleh dihapus oleh aplikasi.
REVOKE DELETE, TRUNCATE ON dsr_requests FROM eventbem_app;

-- +goose Down
DROP TABLE IF EXISTS dsr_requests;
