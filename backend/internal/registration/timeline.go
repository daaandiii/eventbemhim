package registration

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

// actionTitles memetakan aksi audit ke teks UI (Bahasa Indonesia).
var actionTitles = map[string]string{
	"registration.created":                  "Pendaftaran dibuat",
	"registration.confirmed":                "Pendaftaran terkonfirmasi",
	"registration.cancelled":                "Pendaftaran dibatalkan",
	"registration.expired":                  "Pendaftaran kedaluwarsa",
	"registration.refunded":                 "Dana pendaftaran dikembalikan",
	"registration.certificate_name_updated": "Nama di sertifikat diperbarui",
	"consent.granted":                       "Persetujuan privasi diberikan",
	"consent.withdrawn":                     "Persetujuan ditarik",
	"consent.terms_accepted":                "Syarat dan Ketentuan disetujui",
	"payment.created":                       "Tagihan pembayaran dibuat",
	"payment.paid":                          "Pembayaran diterima",
	"payment.expired":                       "Tagihan pembayaran kedaluwarsa",
	"payment.failed":                        "Pembayaran gagal",
	"payment.late_accepted":                 "Pembayaran terlambat diterima",
	"payment.refunded":                      "Pembayaran dikembalikan",
	"refund.created":                        "Kasus pengembalian dana dicatat",
	"refund.completed":                      "Dana sudah dikembalikan",
	"refund.declined":                       "Panitia memutuskan dana tidak dikembalikan",
	"ticket.issued":                         "Tiket terbit",
	"ticket.revoked":                        "Tiket dibatalkan",
	"ticket.voided":                         "Tiket dibatalkan",
	"pass.registered":                       "Tiket siap dipindai di gerbang",
	"pass.synced":                           "Tiket tersinkron ke gerbang",
	"attendance.recorded":                   "Kehadiran tercatat",
	"certificate.issued":                    "Sertifikat terbit",
	"certificate.reissued":                  "Sertifikat diterbitkan ulang",
	"certificate.revoked":                   "Sertifikat dicabut",
	"user.data_exported":                    "Data pribadi diekspor",
	"user.erased":                           "Akun dan data pribadi dihapus",
	"participant360.viewed":                 "Panitia membuka profil peserta",
	"participants.exported":                 "Daftar peserta diekspor",
}

// activityPrefixes adalah aksi yang relevan untuk feed Aktivitas peserta.
var activityPrefixes = []string{"registration.", "consent.", "payment.", "refund.", "ticket.", "pass.", "attendance.", "certificate.", "user."}

// ActionTitle mengembalikan teks UI untuk aksi audit.
func ActionTitle(action string) string {
	if t, ok := actionTitles[action]; ok {
		return t
	}
	return "Aktivitas tercatat"
}

// UISource memetakan source_system audit ke enum UI (core|absensi|tripay|worker).
func UISource(s string) string {
	switch {
	case s == "absensi" || s == "tripay":
		return s
	case strings.HasPrefix(s, "worker"), s == "smtp":
		return "worker"
	}
	return "core"
}

// ActivityItem (skema ActivityItem).
type ActivityItem struct {
	At           time.Time `json:"at"`
	Action       string    `json:"action"`
	Title        string    `json:"title"`
	SubjectType  string    `json:"subject_type,omitempty"`
	SubjectID    string    `json:"subject_id,omitempty"`
	SourceSystem string    `json:"source_system"`
	seq          int64
}

// TimelineItem (skema TimelineItem).
type TimelineItem struct {
	At            time.Time `json:"at"`
	Action        string    `json:"action"`
	Title         string    `json:"title"`
	SourceSystem  string    `json:"source_system"`
	RequestID     *string   `json:"request_id"`
	CorrelationID *string   `json:"correlation_id"`
	AuditSeq      *int64    `json:"audit_seq"`
}

type auditRow struct {
	seq                            int64
	ts                             time.Time
	action, source                 string
	entityType, entityID, rid, cid *string
}

func (h *handler) queryAudit(ctx context.Context, where string, args []any, limit int) ([]auditRow, error) {
	sql := `SELECT seq, ts, action, source_system, entity_type, entity_id, request_id, correlation_id
		FROM audit_log WHERE ` + where + ` ORDER BY seq DESC`
	if limit > 0 {
		sql += " LIMIT " + strconv.Itoa(limit)
	}
	rows, err := h.d.DB.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("audit query: %w", err)
	}
	defer rows.Close()
	var out []auditRow
	for rows.Next() {
		var a auditRow
		if err := rows.Scan(&a.seq, &a.ts, &a.action, &a.source, &a.entityType, &a.entityID, &a.rid, &a.cid); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func relevantForUser(action string) bool {
	if action == "participant360.viewed" {
		return false
	}
	for _, p := range activityPrefixes {
		if strings.HasPrefix(action, p) {
			return true
		}
	}
	return false
}

func toActivity(a auditRow) ActivityItem {
	it := ActivityItem{At: a.ts.UTC(), Action: a.action, Title: ActionTitle(a.action), SourceSystem: UISource(a.source), seq: a.seq}
	if a.entityType != nil {
		it.SubjectType = *a.entityType
	}
	if a.entityID != nil {
		it.SubjectID = *a.entityID
	}
	return it
}

// activityFor membaca timeline audit milik user (filter aksi relevan bila filtered).
func (h *handler) activityFor(ctx context.Context, userID uuid.UUID, beforeSeq int64, limit int, filtered bool) ([]ActivityItem, error) {
	where := "subject_user_id = $1::uuid"
	args := []any{userID.String()}
	if beforeSeq > 0 {
		where += " AND seq < $2"
		args = append(args, beforeSeq)
	}
	fetch := 0
	if limit > 0 {
		fetch = limit * 3
	}
	rows, err := h.queryAudit(ctx, where, args, fetch)
	if err != nil {
		return nil, err
	}
	out := []ActivityItem{}
	for _, a := range rows {
		if filtered && !relevantForUser(a.action) {
			continue
		}
		out = append(out, toActivity(a))
		if limit > 0 && len(out) == limit+1 {
			break
		}
	}
	return out, nil
}

// myActivity: GET /me/activity?cursor&limit (cursor = seq audit).
func (h *handler) myActivity(w http.ResponseWriter, r *http.Request) {
	p, _ := principal(r)
	if p == nil {
		notFound(w, r, "Aktivitas")
		return
	}
	limit, ok := parseLimit(r)
	var before int64
	if c := r.URL.Query().Get("cursor"); c != "" {
		n, err := strconv.ParseInt(c, 10, 64)
		if err != nil || n < 1 {
			ok = false
		}
		before = n
	}
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Parameter cursor atau limit tidak valid.")
		return
	}
	items, err := h.activityFor(r.Context(), p.UserID, before, limit, true)
	if err != nil {
		h.internalError(w, r, "activity", err)
		return
	}
	pg := Pagination{Limit: limit}
	if len(items) > limit {
		c := strconv.FormatInt(items[limit-1].seq, 10)
		pg.NextCursor = &c
		items = items[:limit]
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "pagination": pg})
}
