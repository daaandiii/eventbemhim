package certificate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// SourceWorker adalah source_system audit untuk penerbitan otomatis.
const SourceWorker = "worker:certificates"

// Official bernilai true bila CERT_OFFICIAL=true (watermark spesimen dimatikan).
func Official() bool { return strings.EqualFold(strings.TrimSpace(os.Getenv("CERT_OFFICIAL")), "true") }

func specimenWatermark() string {
	if Official() {
		return ""
	}
	return WatermarkSpecimen
}

// VerifyURL menyusun tautan verifikasi publik dari PUBLIC_BASE_URL.
func VerifyURL(d deps.Deps, code string) string {
	base := strings.TrimRight(d.Cfg.PublicBaseURL.String(), "/")
	return base + "/verify/" + code
}

// Skip menjelaskan mengapa sertifikat tidak diterbitkan (bukan galat).
type Skip string

// Alasan tidak menerbitkan.
const (
	SkipNone         Skip = ""
	SkipNotFound     Skip = "registration_not_found"
	SkipNotConfirmed Skip = "registration_not_confirmed"
	SkipNotClosed    Skip = "event_not_closed"
	SkipNotAttended  Skip = "not_attended"
	SkipErased       Skip = "user_erased"
)

// issueRow adalah data gabungan untuk menerbitkan satu sertifikat.
type issueRow struct {
	RegID, RegStatus, UserID, EventID, OrgID string
	CertName                                 *string
	FullName                                 string
	Erased                                   bool
	EventTitle, EventStatus, Venue           string
	StartsAt                                 time.Time
	ClosedAt                                 *time.Time
	CertTitle                                *string
	Signatories                              []byte
	OrgCode, OrgName                         string
	Attended                                 bool
	ExistingID                               *string
}

const issueSelect = `SELECT r.id::text, r.status, r.user_id::text, r.event_id::text, r.org_id::text,
	r.certificate_name, u.full_name, u.erased_at IS NOT NULL,
	e.title, e.status, e.venue, e.starts_at, e.closed_at, e.cert_title, e.cert_signatories::text,
	o.short_code, o.name,
	EXISTS (SELECT 1 FROM attendances a WHERE a.registration_id = r.id),
	(SELECT c.id::text FROM certificates c WHERE c.registration_id = r.id)
	FROM registrations r
	JOIN users u ON u.id = r.user_id
	JOIN events e ON e.id = r.event_id
	JOIN organizations o ON o.id = r.org_id
	WHERE r.id = $1::uuid`

func scanIssueRow(row pgx.Row) (*issueRow, error) {
	var x issueRow
	var sig string
	err := row.Scan(&x.RegID, &x.RegStatus, &x.UserID, &x.EventID, &x.OrgID,
		&x.CertName, &x.FullName, &x.Erased,
		&x.EventTitle, &x.EventStatus, &x.Venue, &x.StartsAt, &x.ClosedAt, &x.CertTitle, &sig,
		&x.OrgCode, &x.OrgName, &x.Attended, &x.ExistingID)
	if err != nil {
		return nil, err
	}
	x.Signatories = []byte(sig)
	return &x, nil
}

func (x *issueRow) recipientName() string {
	if x.CertName != nil && strings.TrimSpace(*x.CertName) != "" {
		return strings.Join(strings.Fields(*x.CertName), " ")
	}
	return strings.Join(strings.Fields(x.FullName), " ")
}

func (x *issueRow) title() string {
	if x.CertTitle != nil && strings.TrimSpace(*x.CertTitle) != "" {
		return strings.TrimSpace(*x.CertTitle)
	}
	return DefaultTitle
}

func parseSignatories(raw []byte) []Signatory {
	var out []Signatory
	if len(raw) == 0 || json.Unmarshal(raw, &out) != nil {
		return nil
	}
	if len(out) > 2 {
		out = out[:2]
	}
	for i := range out {
		if out[i].Role == "" {
			out[i].Role = out[i].Title
		}
	}
	return out
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func uuidPtr(s string) *uuid.UUID {
	u, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &u
}

// Issue menerbitkan sertifikat untuk satu registrasi bila syaratnya terpenuhi
// (confirmed, hadir, event closed). Idempoten: sertifikat yang sudah ada
// dikembalikan tanpa menaikkan counter. markConsumer/markID (opsional)
// dicatat ke processed_messages di tx yang sama.
func Issue(ctx context.Context, d deps.Deps, regID uuid.UUID, markConsumer, markID string) (certID string, created bool, skip Skip, err error) {
	now := nowOf(d)
	err = d.DB.InTx(ctx, func(tx *db.Tx) error {
		if markConsumer != "" && markID != "" {
			first, err := tx.MarkProcessed(markConsumer, markID)
			if err != nil {
				return err
			}
			if !first {
				skip = SkipNone
				return nil
			}
		}
		// Kunci registrasi agar penerbit paralel berurutan (UNIQUE(registration_id) sebagai jaring kedua).
		var locked string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM registrations WHERE id = $1::uuid FOR UPDATE`, regID.String()).Scan(&locked); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				skip = SkipNotFound
				return nil
			}
			return err
		}
		x, err := scanIssueRow(tx.QueryRow(ctx, issueSelect, regID.String()))
		if err != nil {
			return err
		}
		switch {
		case x.ExistingID != nil:
			certID = *x.ExistingID
			return nil
		case x.RegStatus != "confirmed":
			skip = SkipNotConfirmed
			return nil
		case x.EventStatus != "closed":
			skip = SkipNotClosed
			return nil
		case !x.Attended:
			skip = SkipNotAttended
			return nil
		case x.Erased:
			skip = SkipErased
			return nil
		}
		closedAt := now
		if x.ClosedAt != nil {
			closedAt = *x.ClosedAt
		}
		year, _ := Period(closedAt)
		var seq int
		if err := tx.QueryRow(ctx, nextSeqSQL, x.OrgID, year).Scan(&seq); err != nil {
			return fmt.Errorf("certificate: counter: %w", err)
		}
		serial := FormatSerial(seq, x.OrgCode, closedAt)
		code, err := NewVerifyCode()
		if err != nil {
			return err
		}
		name := x.recipientName()
		pdf, err := Render(Data{
			Title: x.title(), RecipientName: name, EventTitle: x.EventTitle, OrgName: x.OrgName,
			EventDate: x.StartsAt, Venue: x.Venue, Serial: serial, VerifyURL: VerifyURL(d, code),
			Signatories: parseSignatories(x.Signatories), Watermark: specimenWatermark(), IssuedAt: now,
		})
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO certificates
			(registration_id, event_id, org_id, user_id, serial, verify_code, recipient_name, issued_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8)
			RETURNING id::text`,
			x.RegID, x.EventID, x.OrgID, x.UserID, serial, code, name, now).Scan(&certID); err != nil {
			return fmt.Errorf("certificate: insert: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO certificate_files (certificate_id, version, pdf, sha256, size_bytes)
			VALUES ($1::uuid, 1, $2, $3, $4)`, certID, pdf, sha256Hex(pdf), len(pdf)); err != nil {
			return fmt.Errorf("certificate: insert file: %w", err)
		}
		tx.Audit(audit.Entry{
			ActorType: "system", ActorID: "certificates", SourceSystem: SourceWorker,
			Action: "certificate.issued", EntityType: "certificate", EntityID: certID,
			SubjectUserID: uuidPtr(x.UserID), OrgID: uuidPtr(x.OrgID), EventID: uuidPtr(x.EventID),
			Details: map[string]any{"registration_id": x.RegID, "serial": serial, "version": 1},
		})
		created = true
		return tx.Emit(outbox.Event{Type: outbox.CertificateIssued, AggregateType: "certificate",
			AggregateID: certID, CorrelationID: x.RegID, Payload: map[string]any{"certificate_id": certID}})
	})
	return certID, created, skip, err
}

// nowOf mengembalikan waktu dari d.Clock (time.Now bila nil).
func nowOf(d deps.Deps) time.Time {
	if d.Clock == nil {
		return time.Now()
	}
	return d.Clock.Now()
}
