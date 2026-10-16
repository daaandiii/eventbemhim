package certificate

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/absensiclient"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// QueueName adalah nama antrean consumer sertifikat.
const QueueName = "certificates"

// Consumer bereaksi pada event.closed (fan-out certificate.requested per
// peserta hadir), certificate.requested (terbitkan), dan attendance.recorded
// (terbitkan bila event sudah closed). Prefetch 1 (render PDF berat).
func Consumer(d deps.Deps) mq.Consumer {
	return mq.Consumer{
		Queue:    QueueName,
		Bindings: []string{outbox.EventClosed, outbox.CertificateRequested, outbox.AttendanceRecorded},
		Prefetch: 1,
		Handle:   func(ctx context.Context, m mq.Message) error { return handle(ctx, d, m) },
	}
}

func payloadUUID(m mq.Message, key string) (uuid.UUID, error) {
	s, _ := m.Payload[key].(string)
	u, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil(), mq.Permanent(fmt.Errorf("certificate: payload %s.%s tidak valid", m.Type, key))
	}
	return u, nil
}

func logOf(d deps.Deps) *slog.Logger {
	if d.Log == nil {
		return slog.Default()
	}
	return d.Log
}

func handle(ctx context.Context, d deps.Deps, m mq.Message) error {
	switch m.Type {
	case outbox.EventClosed:
		eventID, err := payloadUUID(m, "event_id")
		if err != nil {
			return err
		}
		n, err := FanOut(ctx, d, eventID, m.ID)
		if err != nil {
			return err
		}
		logOf(d).Info("certificate fan-out", slog.String("event_id", eventID.String()), slog.Int("requested", n))
		revokeGates(ctx, d, eventID)
		return nil
	case outbox.CertificateRequested:
		regID, err := payloadUUID(m, "registration_id")
		if err != nil {
			return err
		}
		_, _, skip, err := Issue(ctx, d, regID, QueueName, m.ID)
		if err == nil && skip != SkipNone {
			logOf(d).Info("sertifikat tidak diterbitkan", slog.String("registration_id", regID.String()), slog.String("reason", string(skip)))
		}
		return err
	case outbox.AttendanceRecorded:
		attID, err := payloadUUID(m, "attendance_id")
		if err != nil {
			return err
		}
		var regID, status string
		err = d.DB.Pool.QueryRow(ctx, `SELECT a.registration_id::text, e.status FROM attendances a
			JOIN events e ON e.id = a.event_id WHERE a.id = $1::uuid`, attID.String()).Scan(&regID, &status)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return mq.Permanent(fmt.Errorf("certificate: attendance %s tidak ada", attID))
			}
			return err
		}
		if status != "closed" {
			return nil // diterbitkan saat event.closed
		}
		_, _, _, err = Issue(ctx, d, uuid.MustParse(regID), QueueName, m.ID)
		return err
	}
	return nil
}

// FanOut menulis certificate.requested untuk setiap registrasi confirmed yang
// hadir dan belum bersertifikat. Idempoten lewat processed_messages bila msgID diisi.
func FanOut(ctx context.Context, d deps.Deps, eventID uuid.UUID, msgID string) (int, error) {
	n := 0
	err := d.DB.InTx(ctx, func(tx *db.Tx) error {
		n = 0
		if msgID != "" {
			first, err := tx.MarkProcessed(QueueName, msgID)
			if err != nil || !first {
				return err
			}
		}
		rows, err := tx.Query(ctx, `SELECT r.id::text FROM registrations r
			WHERE r.event_id = $1::uuid AND r.status = 'confirmed'
			AND EXISTS (SELECT 1 FROM attendances a WHERE a.registration_id = r.id)
			AND NOT EXISTS (SELECT 1 FROM certificates c WHERE c.registration_id = r.id)
			ORDER BY r.created_at`, eventID.String())
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			if err := tx.Emit(outbox.Event{Type: outbox.CertificateRequested, AggregateType: "registration",
				AggregateID: id, CorrelationID: id, Payload: map[string]any{"registration_id": id}}); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	return n, err
}

// revokeGates mencabut perangkat gerbang event yang ditutup (best effort;
// kegagalan hanya dicatat, perangkat juga kedaluwarsa sendiri di mitra).
func revokeGates(ctx context.Context, d deps.Deps, eventID uuid.UUID) {
	if d.Absensi == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	list, err := d.Absensi.ListDevices(ctx, absensiclient.ListDevicesParams{EventRef: eventID.String(), Limit: 200})
	if err != nil {
		logOf(d).Warn("cabut gerbang: daftar perangkat gagal", slog.String("event_id", eventID.String()), slog.String("error", err.Error()))
		return
	}
	for _, dev := range list.Items {
		if dev.Status == "revoked" || dev.Status == "expired" {
			continue
		}
		if err := d.Absensi.DeleteDevice(ctx, dev.ID); err != nil && !errors.Is(err, absensiclient.ErrNotFound) {
			logOf(d).Warn("cabut gerbang gagal", slog.String("device_id", dev.ID), slog.String("error", err.Error()))
		}
	}
}
