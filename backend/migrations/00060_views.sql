-- 00060_views: read model perjalanan pendaftaran lintas tabel (docs/PLAN.md §4g, plan-delta P5).
-- stage: pending_payment -> paid -> ticket_issued -> pass_synced -> attended -> certified | expired | cancelled | refunded.

-- +goose Up
CREATE VIEW v_registration_lifecycle AS
SELECT
    r.id                    AS registration_id,
    r.event_id,
    r.org_id,
    r.user_id,
    r.status                AS registration_status,
    r.created_at            AS registered_at,
    r.hold_until,
    r.confirmed_at,
    p.id                    AS payment_id,
    p.status                AS payment_status,
    p.paid_at,
    t.id                    AS ticket_id,
    t.status                AS ticket_status,
    t.issued_at             AS ticket_issued_at,
    t.version               AS ticket_version,
    t.absensi_synced_version,
    (t.id IS NOT NULL AND t.absensi_synced_version >= t.version) AS pass_synced,
    t.pass_registered_at,
    a.id                    AS attendance_id,
    a.scanned_at            AS attended_at,
    a.source                AS attendance_source,
    c.id                    AS certificate_id,
    c.issued_at             AS certificate_issued_at,
    c.revoked_at            AS certificate_revoked_at,
    CASE
        WHEN r.status = 'refunded' THEN 'refunded'
        WHEN r.status = 'expired' THEN 'expired'
        WHEN r.status = 'cancelled' THEN 'cancelled'
        WHEN c.id IS NOT NULL AND c.revoked_at IS NULL THEN 'certified'
        WHEN a.id IS NOT NULL THEN 'attended'
        WHEN t.id IS NOT NULL AND t.status <> 'void' AND t.absensi_synced_version >= t.version THEN 'pass_synced'
        WHEN t.id IS NOT NULL AND t.status <> 'void' THEN 'ticket_issued'
        WHEN r.status = 'confirmed' THEN 'paid'
        ELSE 'pending_payment'
    END                     AS stage
FROM registrations r
LEFT JOIN LATERAL (
    SELECT pp.id, pp.status, pp.paid_at
    FROM payments pp
    WHERE pp.registration_id = r.id
    ORDER BY (pp.id = r.confirmed_payment_id) DESC, pp.created_at DESC
    LIMIT 1
) p ON true
LEFT JOIN tickets t ON t.registration_id = r.id
LEFT JOIN attendances a ON a.ticket_id = t.id
LEFT JOIN certificates c ON c.registration_id = r.id;

-- +goose Down
DROP VIEW v_registration_lifecycle;
