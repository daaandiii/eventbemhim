-- Penyesuaian skema scans dengan kontrak api/openapi.yaml (M5, agen B1).
--   * entry_method mengikuti enum kontrak: qr (kamera), short_code (kode pendek
--     diketik di gerbang), manual (check-in dari panel core). Nilai lama
--     'camera' dipetakan ke 'qr'.
--   * device_id boleh NULL hanya untuk check-in manual dari panel core
--     (POST passes/{ticket_ref}/checkin), yang tidak lewat perangkat.
--   * device_label menyimpan label perangkat (atau label petugas panel) saat
--     scan terjadi, untuk pesan DUPLIKAT dan payload webhook.

-- +goose Up
ALTER TABLE scans DROP CONSTRAINT scans_entry_method_chk;
UPDATE scans SET entry_method = 'qr' WHERE entry_method = 'camera';
ALTER TABLE scans ADD CONSTRAINT scans_entry_method_chk CHECK (entry_method IN ('qr', 'short_code', 'manual'));
ALTER TABLE scans ALTER COLUMN device_id DROP NOT NULL;
ALTER TABLE scans ADD CONSTRAINT scans_device_or_manual_chk CHECK (device_id IS NOT NULL OR entry_method = 'manual');
ALTER TABLE scans ADD COLUMN device_label text NOT NULL DEFAULT '';
CREATE INDEX scans_device_received_idx ON scans (device_id, received_at DESC) WHERE device_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS scans_device_received_idx;
ALTER TABLE scans DROP COLUMN IF EXISTS device_label;
ALTER TABLE scans DROP CONSTRAINT IF EXISTS scans_device_or_manual_chk;
DELETE FROM webhook_deliveries WHERE scan_id IN (SELECT id FROM scans WHERE device_id IS NULL);
DELETE FROM scans WHERE device_id IS NULL;
ALTER TABLE scans ALTER COLUMN device_id SET NOT NULL;
ALTER TABLE scans DROP CONSTRAINT scans_entry_method_chk;
UPDATE scans SET entry_method = 'camera' WHERE entry_method IN ('qr', 'short_code');
ALTER TABLE scans ADD CONSTRAINT scans_entry_method_chk CHECK (entry_method IN ('camera', 'manual'));
