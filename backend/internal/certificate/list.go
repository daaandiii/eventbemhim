package certificate

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

// EventCertificate (skema EventCertificate) adalah satu baris daftar sertifikat
// event di panel (BL-50). Tanpa verify_code dan email; nama hanya untuk koreksi.
type EventCertificate struct {
	ID             string     `json:"id"`
	RegistrationID string     `json:"registration_id"`
	UserID         string     `json:"user_id"`
	Serial         string     `json:"serial"`
	RecipientName  *string    `json:"recipient_name"` // null bila data peserta dihapus
	AccountName    *string    `json:"account_name"`   // nama akun peserta, null bila dihapus
	Status         string     `json:"status"`         // valid | revoked | unavailable
	CurrentVersion int        `json:"current_version"`
	NameNeedsCheck bool       `json:"name_needs_check"`
	IssuedAt       time.Time  `json:"issued_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	PDFURL         string     `json:"pdf_url"`
}

// listPagination (skema Pagination).
type listPagination struct {
	NextCursor *string `json:"next_cursor"`
	Limit      int     `json:"limit"`
	Total      *int    `json:"total"`
}

var eventCertSelect = `SELECT c.id::text, c.registration_id::text, c.user_id::text, c.serial,
	CASE WHEN c.erased_at IS NULL THEN c.recipient_name END,
	CASE WHEN c.erased_at IS NULL AND u.erased_at IS NULL THEN u.full_name END,
	c.erased_at IS NOT NULL, c.current_version,
	(c.erased_at IS NULL AND ` + NameNeedsCheckSQL("c.recipient_name") + `),
	c.issued_at, c.revoked_at, c.updated_at
	FROM certificates c JOIN users u ON u.id = c.user_id`

func scanEventCertificate(row pgx.Row) (EventCertificate, error) {
	var c EventCertificate
	var erased bool
	if err := row.Scan(&c.ID, &c.RegistrationID, &c.UserID, &c.Serial, &c.RecipientName, &c.AccountName,
		&erased, &c.CurrentVersion, &c.NameNeedsCheck, &c.IssuedAt, &c.RevokedAt, &c.UpdatedAt); err != nil {
		return EventCertificate{}, err
	}
	c.IssuedAt, c.UpdatedAt = c.IssuedAt.UTC(), c.UpdatedAt.UTC()
	if c.RevokedAt != nil {
		t := c.RevokedAt.UTC()
		c.RevokedAt = &t
	}
	switch {
	case erased:
		c.Status = "unavailable"
	case c.RevokedAt != nil:
		c.Status = "revoked"
	default:
		c.Status = "valid"
	}
	c.PDFURL = httpx.Prefix + "/certificates/" + c.ID + "/pdf"
	return c, nil
}

// loadEventCertificate membaca satu sertifikat milik org (org lain: ErrNoRows).
func loadEventCertificate(ctx context.Context, q querier, orgID, certID uuid.UUID) (EventCertificate, error) {
	return scanEventCertificate(q.QueryRow(ctx, eventCertSelect+` WHERE c.id = $1::uuid AND c.org_id = $2::uuid`,
		certID.String(), orgID.String()))
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func parseOffsetCursor(s string) (int, bool) {
	if s == "" {
		return 0, true
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || !strings.HasPrefix(string(raw), "o:") {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimPrefix(string(raw), "o:"))
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func offsetCursor(n int) *string {
	s := base64.RawURLEncoding.EncodeToString([]byte("o:" + strconv.Itoa(n)))
	return &s
}

// listEvent: GET /orgs/{orgID}/events/{eventId}/certificates?needs_check&q&cursor&limit.
// needs_check=true hanya menampilkan nama yang perlu dicek (aksi panel:
// perbaiki nama lalu terbitkan ulang lewat /reissue dengan recipient_name).
func (h *handler) listEvent(w http.ResponseWriter, r *http.Request) {
	orgID, ok1 := pathUUID(r, authn.OrgParam)
	eventID, ok2 := pathUUID(r, "eventId")
	if !ok1 || !ok2 {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	q := r.URL.Query()
	limit := 50
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 200 {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_LIMIT", "Parameter limit harus 1 sampai 200.")
			return
		}
		limit = n
	}
	off, ok := parseOffsetCursor(q.Get("cursor"))
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_CURSOR", "Cursor tidak valid.")
		return
	}
	needsCheck := false
	switch q.Get("needs_check") {
	case "", "false", "0":
	case "true", "1":
		needsCheck = true
	default:
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Parameter needs_check harus true atau false.")
		return
	}
	search := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(search) > 100 {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Kata kunci terlalu panjang.")
		return
	}
	ctx := r.Context()
	var exists bool
	var total, flagged int
	err := h.d.DB.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM events WHERE id = $1::uuid AND org_id = $2::uuid),
		(SELECT count(*) FROM certificates c WHERE c.event_id = $1::uuid AND c.org_id = $2::uuid),
		(SELECT count(*) FROM certificates c WHERE c.event_id = $1::uuid AND c.org_id = $2::uuid
			AND c.erased_at IS NULL AND `+NameNeedsCheckSQL("c.recipient_name")+`)`,
		eventID.String(), orgID.String()).Scan(&exists, &total, &flagged)
	if err != nil {
		h.internalError(w, r, "list certificates", err)
		return
	}
	if !exists {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	args := []any{eventID.String(), orgID.String()}
	where := []string{"c.event_id = $1::uuid", "c.org_id = $2::uuid"}
	if needsCheck {
		where = append(where, "c.erased_at IS NULL", NameNeedsCheckSQL("c.recipient_name"))
	}
	if search != "" {
		args = append(args, "%"+escapeLike(search)+"%")
		n := "$" + strconv.Itoa(len(args))
		where = append(where, "c.erased_at IS NULL AND (c.recipient_name ILIKE "+n+" OR (u.erased_at IS NULL AND u.full_name ILIKE "+n+"))")
	}
	rows, err := h.d.DB.Pool.Query(ctx, eventCertSelect+" WHERE "+strings.Join(where, " AND ")+
		" ORDER BY c.issued_at, c.id LIMIT "+strconv.Itoa(limit+1)+" OFFSET "+strconv.Itoa(off), args...)
	if err != nil {
		h.internalError(w, r, "list certificates", err)
		return
	}
	defer rows.Close()
	items := make([]EventCertificate, 0, limit)
	pg := listPagination{Limit: limit}
	for rows.Next() {
		if len(items) == limit {
			pg.NextCursor = offsetCursor(off + limit)
			break
		}
		c, err := scanEventCertificate(rows)
		if err != nil {
			h.internalError(w, r, "list certificates scan", err)
			return
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		h.internalError(w, r, "list certificates rows", err)
		return
	}
	// total_count dan needs_check_count dihitung atas semua sertifikat event (tanpa filter).
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "pagination": pg,
		"total_count": total, "needs_check_count": flagged})
}
