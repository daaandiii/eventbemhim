package registration

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/registration/journey"
	"github.com/daaandiii/eventbemhim/backend/internal/registration/regview"
)

func orgParam(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, authn.OrgParam))
	return id, err == nil
}

// ParticipantRow (skema ParticipantRow); email selalu dimasking.
type ParticipantRow struct {
	RegistrationID  string          `json:"registration_id"`
	UserID          string          `json:"user_id"`
	FullName        string          `json:"full_name"`
	EmailMasked     string          `json:"email_masked"`
	Status          string          `json:"status"`
	Journey         journey.Journey `json:"journey"`
	CertificateName *string         `json:"certificate_name"`
	CheckedInAt     *time.Time      `json:"checked_in_at"`
	RegisteredAt    time.Time       `json:"registered_at"`
}

// participants: GET /orgs/{orgID}/events/{eventId}/participants?status&attendance&q&cursor&limit.
// Filter dan pencarian (nama/email, atau kode tiket utuh) dijalankan di server
// sebelum paginasi, jadi tidak terbatas pada halaman pertama.
func (h *handler) participants(w http.ResponseWriter, r *http.Request) {
	orgID, ok1 := orgParam(r)
	eventID, ok2 := pathUUID(r, "eventId")
	if !ok1 || !ok2 {
		notFound(w, r, "Event")
		return
	}
	var exists bool
	if err := h.d.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM events WHERE id = $1::uuid AND org_id = $2::uuid)`,
		eventID.String(), orgID.String()).Scan(&exists); err != nil {
		h.internalError(w, r, "participants", err)
		return
	}
	if !exists {
		notFound(w, r, "Event")
		return
	}
	limit, ok := parseLimit(r)
	status := r.URL.Query().Get("status")
	attendance := r.URL.Query().Get("attendance")
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	cur, err := regview.DecodeCursor(r.URL.Query().Get("cursor"))
	if !ok || err != nil || !validRegStatus(status) || !regview.ValidAttendance(attendance) || utf8.RuneCountInString(q) > 100 {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Parameter pencarian tidak valid.")
		return
	}
	items, err := regview.Load(r.Context(), h.d.DB.Pool, regview.Filter{EventID: &eventID, OrgID: &orgID, Status: status,
		Query: q, Attendance: attendance, After: cur, Limit: limit + 1}, h.now(), h.baseURL)
	if err != nil {
		h.internalError(w, r, "participants", err)
		return
	}
	out := make([]ParticipantRow, 0, len(items))
	pg := Pagination{Limit: limit}
	for i, it := range items {
		if i == limit {
			c := regview.Cursor{At: items[i-1].CreatedAt, ID: items[i-1].ID}.Encode()
			pg.NextCursor = &c
			break
		}
		row := ParticipantRow{RegistrationID: it.ID, UserID: it.UserID, FullName: it.FullName, EmailMasked: regview.MaskEmail(it.Email),
			Status: it.Status, Journey: it.Journey, CertificateName: it.CertificateName, RegisteredAt: it.CreatedAt}
		if it.Attendance != nil {
			t := it.Attendance.ScannedAt
			row.CheckedInAt = &t
		}
		out = append(out, row)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out, "pagination": pg})
}

// P360User adalah kartu identitas di view 360 (dimasking).
type P360User struct {
	ID          string  `json:"id"`
	FullName    string  `json:"full_name"`
	EmailMasked string  `json:"email_masked"`
	NPMMasked   *string `json:"npm_masked"`
}

// P360Registration (skema Participant360Registration).
type P360Registration struct {
	Registration regview.Registration `json:"registration"`
	Payments     []regview.Payment    `json:"payments"`
	Attendance   *regview.Attendance  `json:"attendance"`
}

// Participant360 (skema Participant360).
type Participant360 struct {
	User          P360User           `json:"user"`
	Registrations []P360Registration `json:"registrations"`
	Timeline      []TimelineItem     `json:"timeline"`
	GeneratedAt   time.Time          `json:"generated_at"`
}

// participant360: GET /orgs/{orgID}/participants/{userId}/360. Read model DB
// core (tanpa panggilan mitra); hanya peserta event org ini; setiap pembukaan diaudit.
func (h *handler) participant360(w http.ResponseWriter, r *http.Request) {
	orgID, ok1 := orgParam(r)
	userID, ok2 := pathUUID(r, "userId")
	p, actorType := principal(r)
	if !ok1 || !ok2 || p == nil {
		notFound(w, r, "Peserta")
		return
	}
	ctx := r.Context()
	items, err := regview.Load(ctx, h.d.DB.Pool, regview.Filter{UserID: &userID, OrgID: &orgID}, h.now(), h.baseURL)
	if err != nil {
		h.internalError(w, r, "360", err)
		return
	}
	if len(items) == 0 {
		notFound(w, r, "Peserta")
		return
	}
	out := Participant360{
		User:          P360User{ID: userID.String(), FullName: items[0].FullName, EmailMasked: regview.MaskEmail(items[0].Email), NPMMasked: regview.MaskNPM(items[0].NPM)},
		Registrations: make([]P360Registration, 0, len(items)),
		Timeline:      []TimelineItem{},
		GeneratedAt:   h.now().UTC(),
	}
	regIDs := make([]string, 0, len(items))
	for _, it := range items {
		regIDs = append(regIDs, it.ID)
		pays, err := h.paymentsFor(ctx, it.ID)
		if err != nil {
			h.internalError(w, r, "360 payments", err)
			return
		}
		out.Registrations = append(out.Registrations, P360Registration{Registration: it.Registration, Payments: pays, Attendance: it.Attendance})
	}
	rows, err := h.queryAudit(ctx, `subject_user_id = $1::uuid AND (org_id = $2::uuid
			OR event_id IN (SELECT id FROM events WHERE org_id = $2::uuid)
			OR (entity_type = 'registration' AND entity_id = ANY($3::text[])))`,
		[]any{userID.String(), orgID.String(), regIDs}, 300)
	if err != nil {
		h.internalError(w, r, "360 timeline", err)
		return
	}
	for _, a := range rows {
		seq := a.seq
		out.Timeline = append(out.Timeline, TimelineItem{At: a.ts.UTC(), Action: a.action, Title: ActionTitle(a.action),
			SourceSystem: UISource(a.source), RequestID: a.rid, CorrelationID: a.cid, AuditSeq: &seq})
	}
	// Setiap pembukaan view 360 diaudit (penggabungan data, DPIA Pasal 34).
	if err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		oid, uid := orgID, userID
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "panel", Action: "participant360.viewed",
			EntityType: "user", EntityID: userID.String(), SubjectUserID: &uid, OrgID: &oid,
			Details: map[string]any{"registrations": len(items)}})
		return nil
	}); err != nil {
		h.internalError(w, r, "360 audit", err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// paymentsFor mengembalikan semua attempt pembayaran sebuah registrasi.
func (h *handler) paymentsFor(ctx context.Context, regID string) ([]regview.Payment, error) {
	rows, err := h.d.DB.Pool.Query(ctx, `SELECT id::text, registration_id::text, status, method, amount, fee_customer, total_amount,
		merchant_ref, provider_ref, checkout_url, pay_code, qr_string, qr_url, expires_at, paid_at, superseded_at, simulated,
		created_at, updated_at FROM payments WHERE registration_id = $1::uuid ORDER BY created_at DESC`, regID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []regview.Payment{}
	for rows.Next() {
		var p regview.Payment
		var total *int64
		if err := rows.Scan(&p.ID, &p.RegistrationID, &p.Status, &p.Method, &p.AmountIDR, &p.FeeCustomerIDR, &total,
			&p.MerchantRef, &p.ProviderRef, &p.CheckoutURL, &p.PayCode, &p.QRString, &p.QRURL, &p.ExpiresAt, &p.PaidAt,
			&p.SupersededAt, &p.Simulated, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		p.TotalIDR = p.AmountIDR
		if total != nil {
			p.TotalIDR = *total
		}
		p.CreatedAt, p.UpdatedAt = p.CreatedAt.UTC(), p.UpdatedAt.UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}

// DashboardSummary (skema DashboardSummary).
type DashboardSummary struct {
	Org                OrgRef               `json:"org"`
	EventsActive       int                  `json:"events_active"`
	RegistrationsTotal int                  `json:"registrations_total"`
	ConfirmedTotal     int                  `json:"confirmed_total"`
	CheckedInTotal     int                  `json:"checked_in_total"`
	CertificatesTotal  int                  `json:"certificates_total"`
	RevenueNetIDR      int64                `json:"revenue_net_idr"`
	Funnel             []journey.FunnelStep `json:"funnel"`
	UpcomingEvents     []UpcomingEvent      `json:"upcoming_events"`
	Stuck              []StuckStage         `json:"stuck"`
}

// OrgRef (skema OrgRef).
type OrgRef struct {
	ID        string `json:"id"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	ShortCode string `json:"short_code,omitempty"`
}

// UpcomingEvent (skema EventSummary, subset yang dibutuhkan dashboard).
type UpcomingEvent struct {
	ID             string    `json:"id"`
	Org            OrgRef    `json:"org"`
	Slug           string    `json:"slug"`
	Title          string    `json:"title"`
	Status         string    `json:"status"`
	StartsAt       time.Time `json:"starts_at"`
	EndsAt         time.Time `json:"ends_at"`
	Timezone       string    `json:"timezone"`
	Capacity       int       `json:"capacity"`
	SeatsTaken     int       `json:"seats_taken"`
	SeatsAvailable int       `json:"seats_available"`
	PriceIDR       int64     `json:"price_idr"`
	IsFree         bool      `json:"is_free"`
	IsDemo         bool      `json:"is_demo"`
}

// StuckStage adalah jumlah registrasi yang macet di satu tahap.
type StuckStage struct {
	Stage string `json:"stage"`
	Count int    `json:"count"`
}

// dashboard: GET /orgs/{orgID}/dashboard (KPI + funnel kumulatif).
func (h *handler) dashboard(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgParam(r)
	if !ok {
		notFound(w, r, "Organisasi")
		return
	}
	ctx := r.Context()
	var out DashboardSummary
	err := h.d.DB.Pool.QueryRow(ctx, `SELECT id::text, slug::text, name, short_code FROM organizations WHERE id = $1::uuid`, orgID.String()).
		Scan(&out.Org.ID, &out.Org.Slug, &out.Org.Name, &out.Org.ShortCode)
	if errors.Is(err, pgx.ErrNoRows) {
		notFound(w, r, "Organisasi")
		return
	}
	if err != nil {
		h.internalError(w, r, "dashboard org", err)
		return
	}
	now := h.now()
	oid := orgID.String()
	if err := h.d.DB.Pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM events WHERE org_id = $1::uuid AND status = 'published')::int,
			(SELECT count(*) FROM registrations WHERE org_id = $1::uuid)::int,
			(SELECT count(*) FROM registrations WHERE org_id = $1::uuid AND status = 'confirmed')::int,
			(SELECT count(*) FROM attendances WHERE org_id = $1::uuid)::int,
			(SELECT count(*) FROM certificates WHERE org_id = $1::uuid AND revoked_at IS NULL)::int,
			COALESCE((SELECT sum(CASE WHEN direction = 'in' THEN amount ELSE -amount END) FROM ledger_entries WHERE org_id = $1::uuid), 0)::bigint`,
		oid).Scan(&out.EventsActive, &out.RegistrationsTotal, &out.ConfirmedTotal, &out.CheckedInTotal, &out.CertificatesTotal, &out.RevenueNetIDR); err != nil {
		h.internalError(w, r, "dashboard kpi", err)
		return
	}
	rows, err := h.d.DB.Pool.Query(ctx, `SELECT r.status, (r.confirmed_at IS NOT NULL), (t.id IS NOT NULL), (a.id IS NOT NULL), (c.id IS NOT NULL)
		FROM registrations r
		LEFT JOIN tickets t ON t.registration_id = r.id
		LEFT JOIN attendances a ON a.registration_id = r.id
		LEFT JOIN certificates c ON c.registration_id = r.id
		WHERE r.org_id = $1::uuid`, oid)
	if err != nil {
		h.internalError(w, r, "dashboard funnel", err)
		return
	}
	var reached []int
	for rows.Next() {
		var st string
		var conf, tk, att, cert bool
		if err := rows.Scan(&st, &conf, &tk, &att, &cert); err != nil {
			rows.Close()
			h.internalError(w, r, "dashboard funnel scan", err)
			return
		}
		reached = append(reached, journey.Reached(st, conf, tk, att, cert))
	}
	rows.Close()
	out.Funnel = journey.Funnel(reached)

	out.UpcomingEvents = []UpcomingEvent{}
	erows, err := h.d.DB.Pool.Query(ctx, `SELECT e.id::text, `+regview.SlugSQL+`, e.title, e.status, e.starts_at, e.ends_at, e.timezone,
			e.capacity, e.price_idr,
			(SELECT count(*) FROM registrations rr WHERE rr.event_id = e.id AND rr.status IN ('pending_payment', 'confirmed'))::int,
			COALESCE((SELECT u.is_demo FROM users u WHERE u.id = e.created_by), false)
		FROM events e WHERE e.org_id = $1::uuid AND e.status = 'published' AND e.ends_at > $2
		ORDER BY e.starts_at ASC LIMIT 5`, oid, now)
	if err != nil {
		h.internalError(w, r, "dashboard upcoming", err)
		return
	}
	for erows.Next() {
		var e UpcomingEvent
		if err := erows.Scan(&e.ID, &e.Slug, &e.Title, &e.Status, &e.StartsAt, &e.EndsAt, &e.Timezone, &e.Capacity, &e.PriceIDR, &e.SeatsTaken, &e.IsDemo); err != nil {
			erows.Close()
			h.internalError(w, r, "dashboard upcoming scan", err)
			return
		}
		e.Org = out.Org
		e.StartsAt, e.EndsAt = e.StartsAt.UTC(), e.EndsAt.UTC()
		e.SeatsAvailable = max(e.Capacity-e.SeatsTaken, 0)
		e.IsFree = e.PriceIDR == 0
		out.UpcomingEvents = append(out.UpcomingEvents, e)
	}
	erows.Close()

	var payLapsed, ticketDelayed, passUnsynced int
	if err := h.d.DB.Pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM registrations WHERE org_id = $1::uuid AND status = 'pending_payment' AND hold_until < $2)::int,
			(SELECT count(*) FROM registrations r WHERE r.org_id = $1::uuid AND r.status = 'confirmed'
				AND COALESCE(r.confirmed_at, r.updated_at) < $2::timestamptz - interval '120 seconds'
				AND NOT EXISTS (SELECT 1 FROM tickets t WHERE t.registration_id = r.id AND t.status <> 'void'))::int,
			(SELECT count(*) FROM tickets WHERE org_id = $1::uuid AND status <> 'void' AND absensi_synced_version < version
				AND updated_at < $2::timestamptz - interval '120 seconds')::int`, oid, now).
		Scan(&payLapsed, &ticketDelayed, &passUnsynced); err != nil {
		h.internalError(w, r, "dashboard stuck", err)
		return
	}
	out.Stuck = []StuckStage{{"payment_hold_lapsed", payLapsed}, {"ticket_pending", ticketDelayed}, {"pass_unsynced", passUnsynced}}
	httpx.JSON(w, http.StatusOK, out)
}
