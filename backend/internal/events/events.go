// Package events: katalog event publik dan CRUD event panitia per org
// (docs/PLAN.md §4b, §6). Pemilik: agen A2-events. Kursi diambil lewat
// sub-paket seats (dipakai juga paket registration dan payment).
package events

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // validasi timezone tanpa bergantung tzdata image
	"unicode/utf8"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/events/contact"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/payment"
	"github.com/daaandiii/eventbemhim/backend/internal/registration/journey"
	"github.com/daaandiii/eventbemhim/backend/internal/registration/regview"
)

// Register mendaftarkan rute event publik dan panel.
func Register(r *httpx.Registrar, d deps.Deps) {
	h := newHandler(d)
	r.Handle(http.MethodGet, "/events", httpx.Public, h.listPublic)
	r.Handle(http.MethodGet, "/events/{slug}", httpx.Public, h.getPublic)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/events", httpx.AllRoles, h.listOrg)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/events", httpx.OrgRole(httpx.RoleKetua, httpx.RoleSekretaris), h.create)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/events/{eventId}", httpx.AllRoles, h.getOrg)
	r.HandleOrg(http.MethodPatch, "/orgs/{orgID}/events/{eventId}", httpx.OrgRole(httpx.RoleKetua, httpx.RoleSekretaris), h.update)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/events/{eventId}/cancel", httpx.AllRoles, h.cancelInfo)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/events/{eventId}/cancel", httpx.OrgRole(httpx.RoleKetua), h.cancel)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/contact", httpx.AllRoles, h.getOrgContact)
	r.HandleOrg(http.MethodPut, "/orgs/{orgID}/contact", httpx.OrgRole(httpx.RoleKetua, httpx.RoleSekretaris), h.putOrgContact)
	// Poster dan pratinjau tautan per event (BL-51).
	r.Handle(http.MethodGet, "/events/{slug}/og", httpx.Public, h.ogPageHandler)
	r.Handle(http.MethodGet, "/posters/{posterId}", httpx.Public, h.publicPoster(false))
	r.Handle(http.MethodGet, "/posters/{posterId}/og", httpx.Public, h.publicPoster(true))
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/events/{eventId}/poster", httpx.AllRoles, h.panelPoster)
	r.HandleOrg(http.MethodPut, "/orgs/{orgID}/events/{eventId}/poster", httpx.OrgRole(httpx.RoleKetua, httpx.RoleSekretaris), posterUploadLimit(h.uploadPoster))
	r.HandleOrg(http.MethodDelete, "/orgs/{orgID}/events/{eventId}/poster", httpx.OrgRole(httpx.RoleKetua, httpx.RoleSekretaris), h.deletePoster)
}

type handler struct {
	d          deps.Deps
	slugCol    bool   // kolom events.slug ada (migrasi menyusul)
	summaryCol bool   // kolom events.summary ada
	prices     pricer // validasi harga milik paket pembayaran (nil: batas bawah saja)
}

func newHandler(d deps.Deps) *handler {
	h := &handler{d: d}
	if h.d.Clock == nil {
		h.d.Clock = deps.SystemClock{}
	}
	if h.d.Log == nil {
		h.d.Log = slog.Default()
	}
	h.prices = payment.NewService(h.d)
	if d.DB != nil && d.DB.Pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		rows, err := d.DB.Pool.Query(ctx, `SELECT column_name FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = 'events' AND column_name IN ('slug', 'summary')`)
		if err == nil {
			for rows.Next() {
				var c string
				if rows.Scan(&c) == nil {
					h.slugCol = h.slugCol || c == "slug"
					h.summaryCol = h.summaryCol || c == "summary"
				}
			}
			rows.Close()
		}
		if h.slugCol {
			regview.SlugSQL = "COALESCE(e.slug::text, e.id::text)"
		}
	}
	return h
}

// OrgRef (skema OrgRef).
type OrgRef struct {
	ID        string `json:"id"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	ShortCode string `json:"short_code,omitempty"`
}

// Signatory (skema Signatory).
type Signatory struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

// EventSummary (skema EventSummary).
type EventSummary struct {
	ID                   string     `json:"id"`
	Org                  OrgRef     `json:"org"`
	Slug                 string     `json:"slug"`
	Title                string     `json:"title"`
	Summary              *string    `json:"summary"`
	Description          *string    `json:"description"`
	Venue                *string    `json:"venue"`
	Status               string     `json:"status"`
	StartsAt             time.Time  `json:"starts_at"`
	EndsAt               time.Time  `json:"ends_at"`
	Timezone             string     `json:"timezone"`
	RegistrationOpensAt  *time.Time `json:"registration_opens_at"`
	RegistrationClosesAt *time.Time `json:"registration_closes_at"`
	Capacity             int        `json:"capacity"`
	SeatsTaken           int        `json:"seats_taken"`
	SeatsAvailable       int        `json:"seats_available"`
	PriceIDR             int64      `json:"price_idr"`
	IsFree               bool       `json:"is_free"`
	// IsDemo: event dibuat akun demo (users.is_demo pembuat); UI memberi label "Data demo".
	IsDemo bool `json:"is_demo"`
	// Poster hasil enkode ulang (BL-51); null bila belum ada.
	Poster *Poster `json:"poster"`
}

// ViewerState (skema ViewerState).
type ViewerState struct {
	RegistrationID *string          `json:"registration_id"`
	Journey        *journey.Journey `json:"journey"`
}

// Event (skema Event).
type Event struct {
	EventSummary
	CloseGraceMinutes int          `json:"close_grace_minutes"`
	CertTitle         string       `json:"cert_title"`
	CertSignatories   []Signatory  `json:"cert_signatories"`
	RequiresNPM       bool         `json:"requires_npm"`
	AllowMinors       bool         `json:"allow_minors"`
	Version           int          `json:"version"`
	CreatedAt         time.Time    `json:"created_at"`
	UpdatedAt         time.Time    `json:"updated_at"`
	ClosedAt          *time.Time   `json:"closed_at"`
	Viewer            *ViewerState `json:"viewer"`
	// Terisi setelah event dibatalkan (BL-25). Alasan ditulis panitia untuk
	// peserta; null untuk event yang dibatalkan tanpa alasan (alur lama).
	CancelledAt  *time.Time `json:"cancelled_at"`
	CancelReason *string    `json:"cancel_reason"`

	// Narahubung milik event (kosong = memakai kontak org); Contact adalah
	// hasil gabungan event → org yang ditampilkan ke peserta (BL-29).
	ContactName     *string          `json:"contact_name"`
	ContactWhatsApp *string          `json:"contact_whatsapp"`
	ContactEmail    *string          `json:"contact_email"`
	GroupLink       *string          `json:"group_link"`
	Contact         *contact.Contact `json:"contact"`
	// Warnings hanya terisi pada respons buat/ubah event (non-blocking).
	Warnings []Warning `json:"warnings,omitempty"`
}

// DefaultCertTitle dipakai bila cert_title kosong.
const DefaultCertTitle = "Sertifikat Peserta"

// row adalah baris events lengkap (baca + tulis).
type row struct {
	ID, OrgID         string
	Slug              string
	Title             string
	Summary           *string
	Description       string
	Venue             string
	Status            string
	StartsAt, EndsAt  time.Time
	Timezone          string
	RegOpens          *time.Time
	RegCloses         *time.Time
	Capacity          int
	PriceIDR          int64
	GraceMin          int
	CertTitle         *string
	Signatories       []Signatory
	RequiresNPM       bool
	AllowMinors       bool
	Version           int
	CreatedAt         time.Time
	UpdatedAt         time.Time
	ClosedAt          *time.Time
	CancelledAt       *time.Time
	CancelReason      *string
	Org               OrgRef
	Taken             int
	PublishedAtWasSet bool
	IsDemo            bool
	SlugSet           bool           // kolom events.slug terisi (bukan cadangan id)
	Contact           contact.Fields // kontak milik event
	OrgContact        contact.Fields // kontak cadangan org
	Poster            *Poster        // nil bila belum ada poster
}

func (h *handler) selectSQL() string {
	slug := "e.id::text"
	if h.slugCol {
		slug = "COALESCE(e.slug::text, e.id::text)"
	}
	summary := "NULL::text"
	if h.summaryCol {
		summary = "e.summary"
	}
	slugSet := "false"
	if h.slugCol {
		slugSet = "e.slug IS NOT NULL"
	}
	return `SELECT e.id::text, e.org_id::text, ` + slug + `, e.title, ` + summary + `, e.description, e.venue, e.status,
	e.starts_at, e.ends_at, e.timezone, e.registration_opens_at, e.registration_closes_at, e.capacity, e.price_idr,
	(EXTRACT(EPOCH FROM e.close_grace) / 60)::int, e.cert_title, e.cert_signatories::text, e.requires_npm, e.allow_minors,
	e.version, e.created_at, e.updated_at, e.closed_at, e.cancelled_at, e.cancel_reason, e.published_at IS NOT NULL,
	o.id::text, o.slug::text, o.name, o.short_code,
	(SELECT count(*) FROM registrations rr WHERE rr.event_id = e.id AND rr.status IN ('pending_payment', 'confirmed'))::int,
	COALESCE((SELECT u.is_demo FROM users u WHERE u.id = e.created_by), false),
	` + slugSet + `, ` + contact.Columns("e", "o") + `, ` + posterColumns + `
FROM events e JOIN organizations o ON o.id = e.org_id LEFT JOIN event_posters ep ON ep.event_id = e.id`
}

func scanRow(rows pgx.Row) (row, error) {
	var e row
	var sig string
	var ps posterScan
	dest := []any{&e.ID, &e.OrgID, &e.Slug, &e.Title, &e.Summary, &e.Description, &e.Venue, &e.Status,
		&e.StartsAt, &e.EndsAt, &e.Timezone, &e.RegOpens, &e.RegCloses, &e.Capacity, &e.PriceIDR,
		&e.GraceMin, &e.CertTitle, &sig, &e.RequiresNPM, &e.AllowMinors,
		&e.Version, &e.CreatedAt, &e.UpdatedAt, &e.ClosedAt, &e.CancelledAt, &e.CancelReason, &e.PublishedAtWasSet,
		&e.Org.ID, &e.Org.Slug, &e.Org.Name, &e.Org.ShortCode, &e.Taken, &e.IsDemo, &e.SlugSet}
	dest = append(dest, contact.Dest(&e.Contact, &e.OrgContact)...)
	if err := rows.Scan(append(dest, ps.dest()...)...); err != nil {
		return row{}, err
	}
	e.Poster = ps.poster()
	_ = json.Unmarshal([]byte(sig), &e.Signatories)
	if e.Signatories == nil {
		e.Signatories = []Signatory{}
	}
	return e, nil
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func utcp(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}

func (e row) summary() EventSummary {
	avail := e.Capacity - e.Taken
	if avail < 0 {
		avail = 0
	}
	return EventSummary{
		ID: e.ID, Org: e.Org, Slug: e.Slug, Title: e.Title, Summary: e.Summary,
		Description: nonEmpty(e.Description), Venue: nonEmpty(e.Venue), Status: e.Status,
		StartsAt: e.StartsAt.UTC(), EndsAt: e.EndsAt.UTC(), Timezone: e.Timezone,
		RegistrationOpensAt: utcp(e.RegOpens), RegistrationClosesAt: utcp(e.RegCloses),
		Capacity: e.Capacity, SeatsTaken: e.Taken, SeatsAvailable: avail, PriceIDR: e.PriceIDR, IsFree: e.PriceIDR == 0,
		IsDemo: e.IsDemo, Poster: e.Poster,
	}
}

func (e row) full() Event {
	ct := DefaultCertTitle
	if e.CertTitle != nil && *e.CertTitle != "" {
		ct = *e.CertTitle
	}
	return Event{
		EventSummary: e.summary(), CloseGraceMinutes: e.GraceMin, CertTitle: ct, CertSignatories: e.Signatories,
		RequiresNPM: e.RequiresNPM, AllowMinors: e.AllowMinors, Version: e.Version,
		CreatedAt: e.CreatedAt.UTC(), UpdatedAt: e.UpdatedAt.UTC(), ClosedAt: utcp(e.ClosedAt),
		CancelledAt: utcp(e.CancelledAt), CancelReason: e.CancelReason,
		ContactName: e.Contact.Name, ContactWhatsApp: e.Contact.WhatsApp, ContactEmail: e.Contact.Email,
		GroupLink: e.Contact.GroupLink, Contact: contact.Resolve(e.Contact, e.OrgContact),
	}
}

// Pagination (skema Pagination).
type Pagination struct {
	NextCursor *string `json:"next_cursor"`
	Limit      int     `json:"limit"`
	Total      *int    `json:"total"`
}

func parseLimit(r *http.Request) (int, bool) {
	s := r.URL.Query().Get("limit")
	if s == "" {
		return 50, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 200 {
		return 0, false
	}
	return n, true
}

func parseOffset(s string) (int, bool) {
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

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (h *handler) internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	h.d.Log.ErrorContext(r.Context(), "events: "+op, "err", err)
	httpx.Problem(w, r, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan. Silakan coba lagi.")
}

// listPublic: GET /events?q&org&when&cursor&limit (hanya event terbit).
func (h *handler) listPublic(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, ok := parseLimit(r)
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_LIMIT", "Parameter limit harus 1 sampai 200.")
		return
	}
	off, ok := parseOffset(q.Get("cursor"))
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_CURSOR", "Cursor tidak valid.")
		return
	}
	when := q.Get("when")
	if when == "" {
		when = "upcoming"
	}
	now := h.d.Clock.Now()
	var where []string
	var args []any
	arg := func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }
	order := "e.starts_at ASC, e.id ASC"
	switch when {
	case "upcoming":
		where = append(where, "e.status = 'published'", "e.ends_at > "+arg(now))
	case "past":
		where = append(where, "e.status IN ('published', 'closed')", "e.ends_at <= "+arg(now))
		order = "e.starts_at DESC, e.id DESC"
	case "all":
		where = append(where, "e.status IN ('published', 'closed')")
		order = "e.starts_at DESC, e.id DESC"
	default:
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_WHEN", "Parameter when harus upcoming, past, atau all.")
		return
	}
	if s := strings.TrimSpace(q.Get("q")); s != "" {
		if utf8.RuneCountInString(s) > 100 {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Kata kunci terlalu panjang.")
			return
		}
		where = append(where, "e.title ILIKE "+arg("%"+escapeLike(s)+"%"))
	}
	if s := strings.TrimSpace(q.Get("org")); s != "" {
		where = append(where, "o.slug = "+arg(s))
	}
	sql := h.selectSQL() + " WHERE " + strings.Join(where, " AND ") + " ORDER BY " + order +
		" LIMIT " + strconv.Itoa(limit+1) + " OFFSET " + strconv.Itoa(off)
	items, err := h.queryRows(r.Context(), sql, args...)
	if err != nil {
		h.internalError(w, r, "list public", err)
		return
	}
	out := make([]EventSummary, 0, len(items))
	pg := Pagination{Limit: limit}
	for i, e := range items {
		if i == limit {
			pg.NextCursor = offsetCursor(off + limit)
			break
		}
		out = append(out, e.summary())
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out, "pagination": pg})
}

func (h *handler) queryRows(ctx context.Context, sql string, args ...any) ([]row, error) {
	rows, err := h.d.DB.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		e, err := scanRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// getPublic: GET /events/{slug}; draft, termasuk draft yang dibatalkan sebelum
// pernah terbit, tidak terlihat publik. Bearer opsional mengisi viewer
// (journey pengguna untuk CTA).
func (h *handler) getPublic(w http.ResponseWriter, r *http.Request) {
	ref := chi.URLParam(r, "slug")
	cond, arg, ok := h.refCond(ref)
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	e, err := scanRow(h.d.DB.Pool.QueryRow(r.Context(), h.selectSQL()+" WHERE "+cond+" AND "+publicVisibleSQL, arg))
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	if err != nil {
		h.internalError(w, r, "get public", err)
		return
	}
	out := e.full()
	if p, ok := authn.PrincipalFrom(r.Context()); ok {
		eid, _ := uuid.Parse(e.ID)
		items, err := regview.Load(r.Context(), h.d.DB.Pool, regview.Filter{UserID: &p.UserID, EventID: &eid, Limit: 1},
			h.d.Clock.Now(), h.d.Cfg.PublicBaseURL.String())
		if err != nil {
			h.internalError(w, r, "viewer", err)
			return
		}
		vs := &ViewerState{}
		if len(items) == 1 {
			id := items[0].ID
			j := items[0].Journey
			vs.RegistrationID, vs.Journey = &id, &j
		}
		out.Viewer = vs
	}
	httpx.JSON(w, http.StatusOK, out)
}

var slugRe = regexp.MustCompile(`^[a-z0-9-]{3,80}$`)

// refCond memetakan {slug} ke kondisi SQL: UUID → id; selain itu slug (bila kolom ada).
func (h *handler) refCond(ref string) (string, any, bool) {
	if id, err := uuid.Parse(ref); err == nil {
		return "e.id = $1::uuid", id.String(), true
	}
	if h.slugCol && slugRe.MatchString(ref) {
		return "e.slug = $1", ref, true
	}
	return "", nil, false
}

func orgIDFrom(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, authn.OrgParam))
	return id, err == nil
}

// listOrg: GET /orgs/{orgID}/events?status&cursor&limit.
func (h *handler) listOrg(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgIDFrom(r)
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	limit, ok := parseLimit(r)
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_LIMIT", "Parameter limit harus 1 sampai 200.")
		return
	}
	off, ok := parseOffset(r.URL.Query().Get("cursor"))
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_CURSOR", "Cursor tidak valid.")
		return
	}
	args := []any{orgID.String()}
	sql := h.selectSQL() + " WHERE e.org_id = $1::uuid"
	if st := r.URL.Query().Get("status"); st != "" {
		switch st {
		case "draft", "published", "closed", "cancelled":
		default:
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_STATUS", "Status tidak dikenal.")
			return
		}
		args = append(args, st)
		sql += " AND e.status = $2"
	}
	sql += " ORDER BY e.starts_at DESC, e.id DESC LIMIT " + strconv.Itoa(limit+1) + " OFFSET " + strconv.Itoa(off)
	items, err := h.queryRows(r.Context(), sql, args...)
	if err != nil {
		h.internalError(w, r, "list org", err)
		return
	}
	out := make([]Event, 0, len(items))
	pg := Pagination{Limit: limit}
	for i, e := range items {
		if i == limit {
			pg.NextCursor = offsetCursor(off + limit)
			break
		}
		out = append(out, e.full())
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out, "pagination": pg})
}

// loadOrgEvent membaca event milik org (lain org → ErrNoRows → 404).
func (h *handler) loadOrgEvent(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, orgID, eventID uuid.UUID, forUpdate bool) (row, error) {
	sql := h.selectSQL() + " WHERE e.id = $1::uuid AND e.org_id = $2::uuid"
	if forUpdate {
		sql += " FOR UPDATE OF e"
	}
	return scanRow(q.QueryRow(ctx, sql, eventID.String(), orgID.String()))
}

func (h *handler) getOrg(w http.ResponseWriter, r *http.Request) {
	orgID, ok1 := orgIDFrom(r)
	eventID, err := uuid.Parse(chi.URLParam(r, "eventId"))
	if !ok1 || err != nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	e, err := h.loadOrgEvent(r.Context(), h.d.DB.Pool, orgID, eventID, false)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	if err != nil {
		h.internalError(w, r, "get org", err)
		return
	}
	httpx.JSON(w, http.StatusOK, e.full())
}

// createReq (skema EventCreate).
type createReq struct {
	Slug                 string      `json:"slug"`
	Title                string      `json:"title"`
	Summary              *string     `json:"summary"`
	Description          *string     `json:"description"`
	Venue                *string     `json:"venue"`
	StartsAt             *time.Time  `json:"starts_at"`
	EndsAt               *time.Time  `json:"ends_at"`
	Timezone             string      `json:"timezone"`
	RegistrationOpensAt  *time.Time  `json:"registration_opens_at"`
	RegistrationClosesAt *time.Time  `json:"registration_closes_at"`
	Capacity             *int        `json:"capacity"`
	PriceIDR             *int64      `json:"price_idr"`
	CloseGraceMinutes    *int        `json:"close_grace_minutes"`
	CertTitle            *string     `json:"cert_title"`
	CertSignatories      []Signatory `json:"cert_signatories"`
	RequiresNPM          bool        `json:"requires_npm"`
	AllowMinors          bool        `json:"allow_minors"`
	ContactName          *string     `json:"contact_name"`
	ContactWhatsApp      *string     `json:"contact_whatsapp"`
	ContactEmail         *string     `json:"contact_email"`
	GroupLink            *string     `json:"group_link"`
}

// fieldError adalah galat validasi 422.
type fieldError struct{ code, detail string }

func (e *fieldError) Error() string { return e.code }

func invalid(code, detail string) error { return &fieldError{code, detail} }

// validate memeriksa baris event hasil create/merge.
func validate(e *row) error {
	e.Title = strings.TrimSpace(e.Title)
	if n := utf8.RuneCountInString(e.Title); n < 1 || n > 160 {
		return invalid("INVALID_TITLE", "Judul wajib diisi, maksimal 160 karakter.")
	}
	if e.Summary != nil && utf8.RuneCountInString(*e.Summary) > 280 {
		return invalid("INVALID_SUMMARY", "Ringkasan maksimal 280 karakter.")
	}
	if utf8.RuneCountInString(e.Description) > 20000 {
		return invalid("INVALID_DESCRIPTION", "Deskripsi terlalu panjang.")
	}
	if utf8.RuneCountInString(e.Venue) > 200 {
		return invalid("INVALID_VENUE", "Lokasi maksimal 200 karakter.")
	}
	if e.StartsAt.IsZero() || e.EndsAt.IsZero() {
		return invalid("INVALID_SCHEDULE", "Waktu mulai dan selesai wajib diisi.")
	}
	if !e.EndsAt.After(e.StartsAt) {
		return invalid("INVALID_SCHEDULE", "Waktu selesai harus setelah waktu mulai.")
	}
	if e.Timezone == "" {
		e.Timezone = "Asia/Jakarta"
	}
	if _, err := time.LoadLocation(e.Timezone); err != nil || len(e.Timezone) > 64 {
		return invalid("INVALID_TIMEZONE", "Zona waktu tidak dikenal.")
	}
	if e.RegOpens != nil && e.RegCloses != nil && !e.RegCloses.After(*e.RegOpens) {
		return invalid("INVALID_REGISTRATION_WINDOW", "Penutupan pendaftaran harus setelah pembukaan.")
	}
	if e.RegCloses != nil && e.RegCloses.After(e.EndsAt) {
		return invalid("INVALID_REGISTRATION_WINDOW", "Pendaftaran harus ditutup paling lambat saat event selesai.")
	}
	if e.Capacity < 1 || e.Capacity > 100000 {
		return invalid("INVALID_CAPACITY", "Kapasitas harus 1 sampai 100.000.")
	}
	if e.PriceIDR < 0 || e.PriceIDR > 100_000_000 {
		return invalid("INVALID_PRICE", "Harga tidak valid.")
	}
	if e.GraceMin < 0 || e.GraceMin > 1440 {
		return invalid("INVALID_CLOSE_GRACE", "Masa tenggang penutupan harus 0 sampai 1440 menit.")
	}
	if e.CertTitle != nil && utf8.RuneCountInString(*e.CertTitle) > 80 {
		return invalid("INVALID_CERT_TITLE", "Judul sertifikat maksimal 80 karakter.")
	}
	if len(e.Signatories) > 2 {
		return invalid("INVALID_SIGNATORIES", "Penandatangan maksimal 2 orang.")
	}
	for i := range e.Signatories {
		s := &e.Signatories[i]
		s.Name, s.Title = strings.TrimSpace(s.Name), strings.TrimSpace(s.Title)
		if s.Name == "" || s.Title == "" || utf8.RuneCountInString(s.Name) > 80 || utf8.RuneCountInString(s.Title) > 80 {
			return invalid("INVALID_SIGNATORIES", "Nama dan jabatan penandatangan wajib diisi, maksimal 80 karakter.")
		}
	}
	return normalizeContact(&e.Contact)
}

func (h *handler) principal(r *http.Request) (*authn.Principal, string) {
	p, _ := authn.PrincipalFrom(r.Context())
	if p == nil {
		return nil, "user"
	}
	if p.IsAdmin {
		return p, "admin"
	}
	return p, "user"
}

func (h *handler) writeFieldErr(w http.ResponseWriter, r *http.Request, err error) bool {
	var fe *fieldError
	if errors.As(err, &fe) {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, fe.code, fe.detail)
		return true
	}
	return false
}

// create: POST /orgs/{orgID}/events (status draft).
func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgIDFrom(r)
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	var req createReq
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	if !slugRe.MatchString(req.Slug) {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_SLUG", "Slug hanya huruf kecil, angka, dan tanda hubung (3 sampai 80 karakter).")
		return
	}
	if req.Capacity == nil || req.PriceIDR == nil || req.StartsAt == nil || req.EndsAt == nil {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "MISSING_FIELDS", "Judul, jadwal, kapasitas, dan harga wajib diisi.")
		return
	}
	e := row{Slug: req.Slug, Title: req.Title, Summary: req.Summary, StartsAt: req.StartsAt.UTC(), EndsAt: req.EndsAt.UTC(),
		Timezone: req.Timezone, RegOpens: utcp(req.RegistrationOpensAt), RegCloses: utcp(req.RegistrationClosesAt),
		Capacity: *req.Capacity, PriceIDR: *req.PriceIDR, GraceMin: 120, CertTitle: req.CertTitle,
		Signatories: req.CertSignatories, RequiresNPM: req.RequiresNPM, AllowMinors: req.AllowMinors,
		Contact: contact.Fields{Name: req.ContactName, WhatsApp: req.ContactWhatsApp, Email: req.ContactEmail, GroupLink: req.GroupLink}}
	if req.Description != nil {
		e.Description = *req.Description
	}
	if req.Venue != nil {
		e.Venue = strings.TrimSpace(*req.Venue)
	}
	if req.CloseGraceMinutes != nil {
		e.GraceMin = *req.CloseGraceMinutes
	}
	if e.Signatories == nil {
		e.Signatories = []Signatory{}
	}
	if err := validate(&e); err != nil {
		if !h.writeFieldErr(w, r, err) {
			h.internalError(w, r, "validate", err)
		}
		return
	}
	if err := h.checkNewPrice(r.Context(), e.PriceIDR); err != nil {
		h.writeFieldErr(w, r, err)
		return
	}
	p, actorType := h.principal(r)
	if p == nil {
		httpx.Problem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Silakan masuk terlebih dahulu.")
		return
	}
	eventID := uuid.NewV7()
	sig, _ := json.Marshal(e.Signatories)
	err := h.d.DB.InTx(r.Context(), func(tx *db.Tx) error {
		cols := `id, org_id, title, description, venue, starts_at, ends_at, timezone, registration_opens_at,
			registration_closes_at, capacity, price_idr, close_grace, cert_title, cert_signatories, requires_npm, allow_minors, created_by,
			contact_name, contact_whatsapp, contact_email, group_link`
		vals := `$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, make_interval(mins => $13), $14, $15::jsonb, $16, $17, $18::uuid,
			$19, $20, $21, $22`
		args := []any{eventID.String(), orgID.String(), e.Title, e.Description, e.Venue, e.StartsAt, e.EndsAt, e.Timezone,
			e.RegOpens, e.RegCloses, e.Capacity, e.PriceIDR, e.GraceMin, e.CertTitle, string(sig), e.RequiresNPM, e.AllowMinors, p.UserID.String(),
			e.Contact.Name, e.Contact.WhatsApp, e.Contact.Email, e.Contact.GroupLink}
		if h.slugCol {
			cols += ", slug"
			args = append(args, e.Slug)
			vals += ", $" + strconv.Itoa(len(args))
		}
		if h.summaryCol {
			cols += ", summary"
			args = append(args, e.Summary)
			vals += ", $" + strconv.Itoa(len(args))
		}
		if _, err := tx.Exec(r.Context(), "INSERT INTO events ("+cols+") VALUES ("+vals+")", args...); err != nil {
			return err
		}
		oid := orgID
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "panel",
			Action: "event.created", EntityType: "event", EntityID: eventID.String(), OrgID: &oid, EventID: &eventID,
			Details: map[string]any{"capacity": e.Capacity, "price_idr": e.PriceIDR, "status": "draft"}})
		return nil
	})
	if err != nil {
		if isUnique(err) {
			httpx.Problem(w, r, http.StatusConflict, "SLUG_TAKEN", "Slug sudah dipakai event lain.")
			return
		}
		h.internalError(w, r, "create", err)
		return
	}
	out, err := h.loadOrgEvent(r.Context(), h.d.DB.Pool, orgID, eventID, false)
	if err != nil {
		h.internalError(w, r, "reload", err)
		return
	}
	res := out.full()
	res.Warnings = priceWarnings(out.PriceIDR)
	httpx.JSON(w, http.StatusCreated, res)
}

// optString membedakan field absen (Set=false) dari null.
type optString struct {
	Set bool
	Val *string
}

func (o *optString) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Val = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	o.Val = &s
	return nil
}

// optTime membedakan field absen dari null.
type optTime struct {
	Set bool
	Val *time.Time
}

func (o *optTime) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Val = nil
		return nil
	}
	var t time.Time
	if err := json.Unmarshal(b, &t); err != nil {
		return err
	}
	t = t.UTC()
	o.Val = &t
	return nil
}

// updateReq (skema EventUpdate).
type updateReq struct {
	Slug                 *string      `json:"slug"`
	Title                *string      `json:"title"`
	Summary              optString    `json:"summary"`
	Description          optString    `json:"description"`
	Venue                optString    `json:"venue"`
	StartsAt             *time.Time   `json:"starts_at"`
	EndsAt               *time.Time   `json:"ends_at"`
	Timezone             *string      `json:"timezone"`
	RegistrationOpensAt  optTime      `json:"registration_opens_at"`
	RegistrationClosesAt optTime      `json:"registration_closes_at"`
	Capacity             *int         `json:"capacity"`
	PriceIDR             *int64       `json:"price_idr"`
	CloseGraceMinutes    *int         `json:"close_grace_minutes"`
	CertTitle            *string      `json:"cert_title"`
	CertSignatories      *[]Signatory `json:"cert_signatories"`
	RequiresNPM          *bool        `json:"requires_npm"`
	AllowMinors          *bool        `json:"allow_minors"`
	Status               *string      `json:"status"`
	Version              int          `json:"version"`
	ContactName          optString    `json:"contact_name"`
	ContactWhatsApp      optString    `json:"contact_whatsapp"`
	ContactEmail         optString    `json:"contact_email"`
	GroupLink            optString    `json:"group_link"`
}

var errVersion = errors.New("version conflict")

type conflictError struct{ code, detail string }

func (e *conflictError) Error() string { return e.code }

// update: PATCH /orgs/{orgID}/events/{eventId} dengan versi optimistik.
// Transisi: draft→published, draft/published→cancelled. Pembatalan lewat PATCH
// adalah alur lama tanpa alasan: hanya bila belum ada peserta terkonfirmasi
// (efeknya sama dengan POST .../cancel). Pembatalan dengan peserta terkonfirmasi
// wajib lewat POST .../cancel beralasan.
// Setelah terbit: slug terkunci; jadwal/lokasi yang berubah mengemisi outbox
// event.rescheduled / event.venue_changed {event_id, version}; jendela pass
// yang bergeser menaikkan versi tiket; respons membawa warnings.
func (h *handler) update(w http.ResponseWriter, r *http.Request) {
	orgID, ok1 := orgIDFrom(r)
	eventID, err := uuid.Parse(chi.URLParam(r, "eventId"))
	if !ok1 || err != nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	var req updateReq
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	if req.Version < 1 {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "VERSION_REQUIRED", "Versi event wajib dikirim.")
		return
	}
	if req.Slug != nil && !slugRe.MatchString(*req.Slug) {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_SLUG", "Slug hanya huruf kecil, angka, dan tanda hubung (3 sampai 80 karakter).")
		return
	}
	newStatus := ""
	if req.Status != nil {
		newStatus = *req.Status
		switch newStatus {
		case "draft", "published", "cancelled":
		default:
			httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_STATUS", "Status tidak valid. Gunakan endpoint tutup untuk menutup event.")
			return
		}
	}
	// Pembatalan lewat PATCH setara POST .../cancel: hanya ketua (atau admin), walau
	// rute PATCH juga terbuka untuk sekretaris (BL-60, paritas jalur saudara).
	if newStatus == "cancelled" {
		if a, ok := httpx.OrgAccessFrom(r.Context()); !ok || !(a.Admin || (a.Member && a.Role == httpx.RoleKetua)) {
			httpx.Problem(w, r, http.StatusForbidden, "FORBIDDEN_ROLE", "Hanya ketua organisasi yang dapat membatalkan event.")
			return
		}
	}
	p, actorType := h.principal(r)
	if p == nil {
		httpx.Problem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Silakan masuk terlebih dahulu.")
		return
	}
	// Harga divalidasi sebelum tx (bisa memuat kanal Tripay); hasilnya dipakai
	// hanya bila harga memang berubah.
	var priceErr error
	if req.PriceIDR != nil {
		priceErr = h.checkNewPrice(r.Context(), *req.PriceIDR)
	}
	// Jendela pass gerbang = starts_at - 3 jam s.d. ends_at + close_grace (absensisync).
	windowChange := req.StartsAt != nil || req.EndsAt != nil || req.CloseGraceMinutes != nil
	cancelling := newStatus == "cancelled"
	var (
		live          bool      // event tetap published sebelum dan sesudah perubahan
		ticketsBumped int64     // tiket yang versinya dinaikkan (pass disinkron ulang)
		untilChanged  bool      // akhir jendela gerbang bergeser
		newUntil      time.Time // akhir jendela gerbang yang baru
	)
	txFn := func(tx *db.Tx) error {
		ctx := r.Context()
		live, ticketsBumped, untilChanged, newUntil = false, 0, false, time.Time{} // tx bisa diulang
		// Urutan kunci baku: registrations → payments → tickets → events (sama dengan
		// callback PAID: lockReg → lockPayment → events). Pembatalan mengunci cakupan
		// yang sama dengan POST .../cancel; event org lain ditolak sebelum mengunci.
		var scope *cancelScope
		if cancelling {
			if err := ownsEvent(ctx, tx, orgID, eventID); err != nil {
				return err
			}
			var err error
			if scope, err = lockCancelScope(ctx, tx, eventID.String()); err != nil {
				return err
			}
		}
		if windowChange {
			if _, err := tx.Exec(ctx, `SELECT id FROM tickets WHERE event_id = $1::uuid ORDER BY id FOR UPDATE`, eventID.String()); err != nil {
				return err
			}
		}
		cur, err := h.loadOrgEvent(ctx, tx, orgID, eventID, true)
		if err != nil {
			return err
		}
		if cur.Version != req.Version {
			return errVersion
		}
		if cur.Status == "closed" || cur.Status == "cancelled" {
			return &conflictError{"EVENT_LOCKED", "Event yang sudah ditutup atau dibatalkan tidak dapat diubah."}
		}
		// Slug terkunci setelah terbit: tautan yang sudah dibagikan tidak boleh mati.
		// Event lama tanpa slug (URL memakai id) boleh diberi slug; tautan id tetap jalan.
		if req.Slug != nil && *req.Slug != cur.Slug && cur.PublishedAtWasSet && cur.SlugSet {
			return &conflictError{"SLUG_LOCKED", "Slug tidak dapat diubah setelah event dipublikasikan karena tautan yang sudah dibagikan akan berhenti berfungsi."}
		}
		next := cur
		changed := []string{}
		set := func(name string, cond bool) {
			if cond {
				changed = append(changed, name)
			}
		}
		if req.Slug != nil {
			set("slug", *req.Slug != cur.Slug)
			next.Slug = *req.Slug
		}
		if req.Title != nil {
			set("title", *req.Title != cur.Title)
			next.Title = *req.Title
		}
		if req.Summary.Set {
			set("summary", true)
			next.Summary = req.Summary.Val
		}
		if req.Description.Set {
			set("description", true)
			next.Description = ""
			if req.Description.Val != nil {
				next.Description = *req.Description.Val
			}
		}
		if req.Venue.Set {
			set("venue", true)
			next.Venue = ""
			if req.Venue.Val != nil {
				next.Venue = strings.TrimSpace(*req.Venue.Val)
			}
		}
		if req.StartsAt != nil {
			set("starts_at", !req.StartsAt.Equal(cur.StartsAt))
			next.StartsAt = req.StartsAt.UTC()
		}
		if req.EndsAt != nil {
			set("ends_at", !req.EndsAt.Equal(cur.EndsAt))
			next.EndsAt = req.EndsAt.UTC()
		}
		if req.Timezone != nil {
			set("timezone", *req.Timezone != cur.Timezone)
			next.Timezone = *req.Timezone
		}
		if req.RegistrationOpensAt.Set {
			set("registration_opens_at", true)
			next.RegOpens = req.RegistrationOpensAt.Val
		}
		if req.RegistrationClosesAt.Set {
			set("registration_closes_at", true)
			next.RegCloses = req.RegistrationClosesAt.Val
		}
		if req.Capacity != nil {
			set("capacity", *req.Capacity != cur.Capacity)
			next.Capacity = *req.Capacity
		}
		if req.PriceIDR != nil {
			set("price_idr", *req.PriceIDR != cur.PriceIDR)
			next.PriceIDR = *req.PriceIDR
		}
		if req.CloseGraceMinutes != nil {
			set("close_grace", *req.CloseGraceMinutes != cur.GraceMin)
			next.GraceMin = *req.CloseGraceMinutes
		}
		if req.CertTitle != nil {
			set("cert_title", true)
			next.CertTitle = req.CertTitle
		}
		if req.CertSignatories != nil {
			set("cert_signatories", true)
			next.Signatories = *req.CertSignatories
			if next.Signatories == nil {
				next.Signatories = []Signatory{}
			}
		}
		if req.RequiresNPM != nil {
			set("requires_npm", *req.RequiresNPM != cur.RequiresNPM)
			next.RequiresNPM = *req.RequiresNPM
		}
		if req.AllowMinors != nil {
			set("allow_minors", *req.AllowMinors != cur.AllowMinors)
			next.AllowMinors = *req.AllowMinors
		}
		for _, c := range []struct {
			in  optString
			dst **string
		}{
			{req.ContactName, &next.Contact.Name}, {req.ContactWhatsApp, &next.Contact.WhatsApp},
			{req.ContactEmail, &next.Contact.Email}, {req.GroupLink, &next.Contact.GroupLink},
		} {
			if c.in.Set {
				*c.dst = c.in.Val
			}
		}
		if err := validate(&next); err != nil {
			return err
		}
		changed = append(changed, contactChanges(cur.Contact, next.Contact)...)
		if next.PriceIDR != cur.PriceIDR && priceErr != nil {
			return priceErr
		}
		if next.Capacity < cur.Taken {
			return &conflictError{"CAPACITY_BELOW_TAKEN", fmt.Sprintf("Kapasitas tidak boleh kurang dari kursi terpakai (%d).", cur.Taken)}
		}
		if next.PriceIDR != cur.PriceIDR && cur.Taken > 0 {
			return &conflictError{"PRICE_LOCKED", "Harga tidak dapat diubah karena sudah ada pendaftar aktif."}
		}
		action := "event.updated"
		var cancelSum CancelSummary
		if newStatus != "" && newStatus != cur.Status {
			switch {
			case cur.Status == "draft" && newStatus == "published":
				action = "event.published"
				next.Status = "published"
			case cancelling && (cur.Status == "draft" || cur.Status == "published"):
				// Alur lama tanpa alasan (web lama): hanya bila belum ada peserta
				// terkonfirmasi. Registrasi menunggu bayar ikut batal, attempt aktifnya
				// superseded, dan PAID tanpa refund (anomali) tetap dicatat sebagai refund.
				if err := scope.verify(ctx, tx, eventID.String()); err != nil {
					return err
				}
				if scope.count("confirmed") > 0 {
					return &conflictError{"EVENT_HAS_CONFIRMED", "Event sudah punya peserta terkonfirmasi. Batalkan lewat dialog " +
						"Batalkan event dengan alasan pembatalan agar peserta diberi tahu dan pembayaran dicatat sebagai pengecualian pengembalian dana."}
				}
				if cancelSum, err = applyCancel(ctx, tx, scope, orgID, eventID, cancelActor{UserID: p.UserID.String(), IsAdmin: p.IsAdmin}); err != nil {
					return err
				}
				action = "event.cancelled"
				next.Status = "cancelled"
			default:
				return &conflictError{"INVALID_TRANSITION", "Perubahan status ini tidak diizinkan."}
			}
		}
		sig, _ := json.Marshal(next.Signatories)
		args := []any{eventID.String(), orgID.String(), next.Title, next.Description, next.Venue, next.StartsAt, next.EndsAt,
			next.Timezone, next.RegOpens, next.RegCloses, next.Capacity, next.PriceIDR, next.GraceMin, next.CertTitle,
			string(sig), next.RequiresNPM, next.AllowMinors, next.Status,
			next.Contact.Name, next.Contact.WhatsApp, next.Contact.Email, next.Contact.GroupLink}
		extra := ""
		if h.slugCol && req.Slug != nil {
			args = append(args, next.Slug)
			extra += ", slug = $" + strconv.Itoa(len(args))
		}
		if h.summaryCol && req.Summary.Set {
			args = append(args, next.Summary)
			extra += ", summary = $" + strconv.Itoa(len(args))
		}
		var newVersion int
		if err := tx.QueryRow(ctx, `UPDATE events SET title = $3, description = $4, venue = $5, starts_at = $6, ends_at = $7,
			timezone = $8, registration_opens_at = $9, registration_closes_at = $10, capacity = $11, price_idr = $12,
			close_grace = make_interval(mins => $13), cert_title = $14, cert_signatories = $15::jsonb, requires_npm = $16,
			allow_minors = $17, status = $18,
			published_at = CASE WHEN $18 = 'published' AND published_at IS NULL THEN now() ELSE published_at END,
			cancelled_at = CASE WHEN $18 = 'cancelled' THEN now() ELSE cancelled_at END,
			contact_name = $19, contact_whatsapp = $20, contact_email = $21, group_link = $22,
			version = version + 1, updated_at = now()`+extra+`
			WHERE id = $1::uuid AND org_id = $2::uuid RETURNING version`, args...).Scan(&newVersion); err != nil {
			return err
		}
		curUntil, nextUntil := gateWindowUntil(cur.EndsAt, cur.GraceMin), gateWindowUntil(next.EndsAt, next.GraceMin)
		if !next.StartsAt.Equal(cur.StartsAt) || !nextUntil.Equal(curUntil) {
			// Jendela pass berubah: naikkan versi tiket agar sweeper absensi-sync
			// mengirim ulang pass (PUT berversi) dengan valid_from/valid_until baru.
			tag, err := tx.Exec(ctx, `UPDATE tickets SET version = version + 1, updated_at = now()
				WHERE event_id = $1::uuid AND status <> 'void'`, eventID.String())
			if err != nil {
				return err
			}
			ticketsBumped = tag.RowsAffected()
		}
		live = cur.Status == "published" && next.Status == "published"
		untilChanged, newUntil = !nextUntil.Equal(curUntil), nextUntil
		// Outbox untuk notifikasi peserta (consumer milik jalur notifikasi). Payload
		// membawa versi event agar consumer bisa dedupe per versi.
		evID := eventID.String()
		var emitted []string
		emit := func(typ string, payload map[string]any) error {
			emitted = append(emitted, typ)
			return tx.Emit(outbox.Event{Type: typ, AggregateType: "event", AggregateID: evID, CorrelationID: evID, Payload: payload})
		}
		if live && (minuteChanged(cur.StartsAt, next.StartsAt) || minuteChanged(cur.EndsAt, next.EndsAt)) {
			if err := emit(outbox.EventRescheduled, map[string]any{"event_id": evID, "version": newVersion}); err != nil {
				return err
			}
		}
		if live && next.Venue != cur.Venue {
			if err := emit(outbox.EventVenueChanged, map[string]any{"event_id": evID, "version": newVersion}); err != nil {
				return err
			}
		}
		if action == "event.cancelled" {
			if err := emit(outbox.EventCancelled, map[string]any{"event_id": evID}); err != nil {
				return err
			}
		}
		oid := orgID
		details := map[string]any{"fields": changed, "from_version": cur.Version}
		if action == "event.cancelled" {
			for k, v := range cancelSum.auditDetails() {
				details[k] = v
			}
			details["from_status"] = cur.Status
		}
		if ticketsBumped > 0 {
			details["tickets_resync"] = ticketsBumped
		}
		if len(emitted) > 0 {
			details["outbox"] = emitted
		}
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "panel",
			Action: action, EntityType: "event", EntityID: eventID.String(), OrgID: &oid, EventID: &eventID, Details: details})
		return nil
	}
	if cancelling {
		err = retryCancel(func() error { return h.d.DB.InTx(r.Context(), txFn) })
	} else {
		err = h.d.DB.InTx(r.Context(), txFn)
	}
	if err != nil {
		var ce *conflictError
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		case errors.Is(err, errVersion):
			httpx.Problem(w, r, http.StatusConflict, "VERSION_CONFLICT", "Event sudah diubah orang lain. Muat ulang lalu coba lagi.")
		case errors.As(err, &ce):
			httpx.Problem(w, r, http.StatusConflict, ce.code, ce.detail)
		case isUnique(err):
			httpx.Problem(w, r, http.StatusConflict, "SLUG_TAKEN", "Slug sudah dipakai event lain.")
		case cancelling && (errors.Is(err, errCancelStale) || isDeadlock(err)):
			httpx.Problem(w, r, http.StatusConflict, "CANCEL_BUSY", cancelBusyDetail)
		default:
			if !h.writeFieldErr(w, r, err) {
				h.internalError(w, r, "update", err)
			}
		}
		return
	}
	out, err := h.loadOrgEvent(r.Context(), h.d.DB.Pool, orgID, eventID, false)
	if err != nil {
		h.internalError(w, r, "reload", err)
		return
	}
	res := out.full()
	res.Warnings = priceWarnings(out.PriceIDR)
	if live && ticketsBumped > 0 {
		res.Warnings = append(res.Warnings, Warning{WarnTicketWindowsResync, "Jadwal pemindaian berubah: masa berlaku " +
			strconv.FormatInt(ticketsBumped, 10) + " tiket di gerbang diperbarui otomatis dalam beberapa menit."})
	}
	if live && untilChanged {
		res.Warnings = append(res.Warnings, h.gateWarnings(r.Context(), eventID.String(), newUntil)...)
	}
	httpx.JSON(w, http.StatusOK, res)
}
