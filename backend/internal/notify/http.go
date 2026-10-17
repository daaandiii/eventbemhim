package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Status email per pendaftaran dan kirim ulang email tiket (BL-41) untuk view 360
// dan meja bantuan: "email tiket saya tidak masuk".

// Batas kirim ulang email tiket per tiket.
const (
	ResendLimit24h = 3
	ResendCooldown = 2 * time.Minute
	// ActionTicketResend adalah aksi audit permintaan kirim ulang (sumber hitungan batas).
	ActionTicketResend = "email.ticket_resend_requested"
	maxEmailItems      = 100
	maxCertVersions    = 50
)

// Kode alasan kirim ulang tidak tersedia (sama dengan code problem POST).
const (
	ResendNoTicket       = "NO_TICKET"
	ResendErased         = "PARTICIPANT_ERASED"
	ResendTicketInactive = "TICKET_NOT_ACTIVE"
	ResendEventInactive  = "EVENT_NOT_ACTIVE"
	ResendTicketNotReady = "TICKET_NOT_READY"
	ResendInProgress     = "EMAIL_IN_PROGRESS"
	ResendUndeliverable  = "EMAIL_UNDELIVERABLE"
	ResendLimitReached   = "RESEND_LIMIT"
	ResendTooSoon        = "RESEND_TOO_SOON"
)

// Register mendaftarkan rute status email pendaftaran dan kirim ulang email tiket
// (OrgMember), pengumuman panitia (OrgMember, BL-59), dan berhenti berlangganan
// email promosi (publik, token pribadi).
func Register(r *httpx.Registrar, d deps.Deps) {
	h := &handler{d: d, production: platform.PaymentMode(os.Getenv("TRIPAY_BASE_URL")) == platform.PaymentModeProduction,
		svc: renderService(d)}
	if v := strings.TrimSpace(os.Getenv("AUTH_CODE_KEY")); v != "" {
		if k, err := authn.ParseKey("AUTH_CODE_KEY", v); err == nil {
			h.unsubKey = k
		}
	}
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/registrations/{registrationId}/emails", httpx.AllRoles, h.emails)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/registrations/{registrationId}/emails/ticket/resend", httpx.OrgRole(httpx.RoleKetua, httpx.RoleSekretaris), h.resendTicket)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/events/{eventId}/announcements", httpx.AllRoles, h.listAnnouncements)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/events/{eventId}/announcements", httpx.OrgRole(httpx.RoleKetua, httpx.RoleSekretaris), h.createAnnouncement)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/events/{eventId}/announcements/preview", httpx.OrgRole(httpx.RoleKetua, httpx.RoleSekretaris), h.previewAnnouncement)
	r.Handle(http.MethodGet, "/email/unsubscribe/{token}", httpx.Public, h.unsubscribeStatus)
	r.Handle(http.MethodPost, "/email/unsubscribe/{token}", httpx.Public, h.unsubscribe)
}

// renderService membuat Service untuk merender pratinjau di proses api (tanpa
// mailer dan tanpa mencatat mode email).
func renderService(d deps.Deps) *Service {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	cfg, err := mailer.ConfigFromEnv(os.Getenv)
	if err != nil {
		cfg.Delivery = mailer.DeliveryLog
	}
	if cfg.BaseURL.String() == "" {
		cfg.BaseURL = d.Cfg.PublicBaseURL
	}
	s := &Service{Cfg: cfg, Log: log, Now: time.Now}
	if d.Clock != nil {
		s.Now = d.Clock.Now
	}
	if d.DB != nil {
		s.Pool = d.DB.Pool
	}
	return s
}

type handler struct {
	d          deps.Deps
	production bool // mode pembayaran produksi: mode log dianggap masalah
	svc        *Service
	unsubKey   []byte // AUTH_CODE_KEY: token berhenti berlangganan; nil = rute 503
}

// EmailItem adalah satu baris email_log pendaftaran (alamat hanya dimasking).
type EmailItem struct {
	Template      string     `json:"template"`
	TemplateLabel string     `json:"template_label"`
	Status        string     `json:"status"` // sent | queued | sending | deferred | suppressed | failed
	Reason        *string    `json:"reason"` // suppress_reason
	StatusLabel   string     `json:"status_label"`
	Hint          string     `json:"hint,omitempty"`
	Level         string     `json:"level"` // info | warning
	ToMasked      *string    `json:"to_masked"`
	Resend        bool       `json:"resend"`
	CreatedAt     time.Time  `json:"created_at"`
	SentAt        *time.Time `json:"sent_at"`
}

// EmailSummary adalah status ringkas email tiket atau sertifikat.
type EmailSummary struct {
	// State: none | waiting | not_sent | sent | processing | deferred | suppressed | failed | erased.
	State  string     `json:"state"`
	Label  string     `json:"label"`
	Hint   string     `json:"hint,omitempty"`
	Level  string     `json:"level"`
	LastAt *time.Time `json:"last_at"`
	SentAt *time.Time `json:"sent_at"`
}

// ResendInfo menyatakan apakah tombol "Kirim ulang email tiket" boleh dipakai.
type ResendInfo struct {
	Allowed       bool       `json:"allowed"`
	Code          string     `json:"code,omitempty"`
	Reason        string     `json:"reason,omitempty"`
	Limit24h      int        `json:"limit_24h"`
	Used24h       int        `json:"used_24h"`
	NextAllowedAt *time.Time `json:"next_allowed_at"`
}

// RegistrationEmails adalah respons GET .../emails.
type RegistrationEmails struct {
	RegistrationID string       `json:"registration_id"`
	Ticket         EmailSummary `json:"ticket"`
	Certificate    EmailSummary `json:"certificate"`
	TicketResend   ResendInfo   `json:"ticket_resend"`
	Items          []EmailItem  `json:"items"`
	GeneratedAt    time.Time    `json:"generated_at"`
}

// querier dipenuhi *pgxpool.Pool dan pgx.Tx.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// regState adalah keadaan pendaftaran yang menentukan status email dan kirim ulang.
type regState struct {
	ID, EventID, UserID, Status, EventStatus string
	Erased                                   bool
	TicketID, TicketStatus                   *string
	TicketHasCode, PassRegistered            bool
	CertID                                   *string
	CertVersion                              int
	PaymentIDs                               []string
}

var errRegNotFound = errors.New("notify: pendaftaran tidak ditemukan")

// loadRegState membaca pendaftaran milik org (org lain = errRegNotFound).
func loadRegState(ctx context.Context, q querier, regID, orgID uuid.UUID) (*regState, error) {
	st := &regState{}
	err := q.QueryRow(ctx, `SELECT r.id::text, r.event_id::text, r.user_id::text, r.status, e.status, (u.erased_at IS NOT NULL),
			t.id::text, t.status, coalesce(t.code IS NOT NULL, false), coalesce(t.pass_registered_at IS NOT NULL, false),
			c.id::text, coalesce(c.current_version, 0),
			coalesce((SELECT array_agg(p.id::text ORDER BY p.created_at) FROM payments p WHERE p.registration_id = r.id), '{}')
		FROM registrations r JOIN events e ON e.id = r.event_id JOIN users u ON u.id = r.user_id
		LEFT JOIN tickets t ON t.registration_id = r.id LEFT JOIN certificates c ON c.registration_id = r.id
		WHERE r.id = $1::uuid AND r.org_id = $2::uuid`, regID.String(), orgID.String()).Scan(&st.ID, &st.EventID, &st.UserID,
		&st.Status, &st.EventStatus, &st.Erased, &st.TicketID, &st.TicketStatus, &st.TicketHasCode, &st.PassRegistered,
		&st.CertID, &st.CertVersion, &st.PaymentIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errRegNotFound
	}
	return st, err
}

// legacyKeys: dedupe_key email sebelum email_log punya registration_id (00101).
func (st *regState) legacyKeys() []string {
	var keys []string
	if st.TicketID != nil {
		keys = append(keys, *st.TicketID+":ticket_ready")
	}
	if st.CertID != nil {
		keys = append(keys, *st.CertID+":certificate_issued")
		for v := 2; v <= min(st.CertVersion, maxCertVersions); v++ {
			keys = append(keys, fmt.Sprintf("%s:certificate_reissued:v%d", *st.CertID, v))
		}
	}
	for _, p := range st.PaymentIDs {
		keys = append(keys, p+":payment_expired")
	}
	return keys
}

type emailRow struct {
	Template, Status, DedupeKey string
	Reason, ToMasked            *string
	CreatedAt                   time.Time
	SentAt                      *time.Time
}

// loadEmails membaca email_log pendaftaran (terbaru dulu).
func loadEmails(ctx context.Context, q querier, st *regState) ([]emailRow, error) {
	rows, err := q.Query(ctx, `SELECT template, status, coalesce(dedupe_key, ''), suppress_reason, to_masked, created_at, sent_at
		FROM email_log WHERE registration_id = $1::uuid OR dedupe_key = ANY($2::text[])
		ORDER BY created_at DESC, id DESC LIMIT $3`, st.ID, st.legacyKeys(), maxEmailItems)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (emailRow, error) {
		var e emailRow
		err := r.Scan(&e.Template, &e.Status, &e.DedupeKey, &e.Reason, &e.ToMasked, &e.CreatedAt, &e.SentAt)
		return e, err
	})
}

func latest(rows []emailRow, templates ...string) *emailRow {
	for i := range rows {
		for _, t := range templates {
			if rows[i].Template == t {
				return &rows[i]
			}
		}
	}
	return nil
}

func reasonOf(e *emailRow) string {
	if e.Reason == nil {
		return ""
	}
	return *e.Reason
}

// summaryOf meringkas baris email terbaru satu jenis.
func summaryOf(e *emailRow, production bool) EmailSummary {
	info := mailer.DescribeStatus(e.Status, reasonOf(e), production)
	state := e.Status
	if state == mailer.StatusQueued || state == mailer.StatusSending {
		state = "processing"
	}
	at := e.CreatedAt
	return EmailSummary{State: state, Label: info.Label, Hint: info.Hint, Level: info.Level, LastAt: &at, SentAt: e.SentAt}
}

func ticketSummary(st *regState, rows []emailRow, production bool) EmailSummary {
	if e := latest(rows, mailer.TplTicketReady); e != nil {
		return summaryOf(e, production)
	}
	switch {
	case st.TicketID == nil:
		return EmailSummary{State: "none", Label: "Belum ada tiket", Level: mailer.LevelInfo}
	case !st.PassRegistered:
		return EmailSummary{State: "waiting", Label: "Menunggu tiket siap di gerbang",
			Hint: "Email tiket dikirim otomatis setelah tiket tersinkron ke sistem gerbang.", Level: mailer.LevelInfo}
	}
	return EmailSummary{State: "not_sent", Label: "Belum tercatat",
		Hint:  "Tiket sudah siap tetapi email tiket belum tercatat. Periksa antrean di panel Integrasi atau kirim ulang email tiket.",
		Level: mailer.LevelWarning}
}

func certificateSummary(st *regState, rows []emailRow, production bool) EmailSummary {
	if e := latest(rows, mailer.TplCertificateIssued, mailer.TplCertificateReissued); e != nil {
		return summaryOf(e, production)
	}
	if st.CertID == nil {
		return EmailSummary{State: "none", Label: "Belum ada sertifikat", Level: mailer.LevelInfo}
	}
	return EmailSummary{State: "not_sent", Label: "Belum tercatat",
		Hint: "Sertifikat sudah terbit tetapi emailnya belum tercatat. Peserta tetap bisa mengunduh sertifikat di aplikasi.", Level: mailer.LevelInfo}
}

// resendUsage menghitung permintaan kirim ulang 24 jam terakhir dari audit_log
// (indeks entity_type, entity_id).
func resendUsage(ctx context.Context, q querier, ticketID string) (n int, oldest, newest *time.Time, err error) {
	err = q.QueryRow(ctx, `SELECT count(*), min(ts), max(ts) FROM audit_log
		WHERE entity_type = 'ticket' AND entity_id = $1 AND action = $2 AND ts > now() - interval '24 hours'`,
		ticketID, ActionTicketResend).Scan(&n, &oldest, &newest)
	return n, oldest, newest, err
}

// resendInfo menilai apakah email tiket boleh dikirim ulang sekarang.
func resendInfo(st *regState, rows []emailRow, used int, oldest, newest *time.Time, now time.Time) ResendInfo {
	out := ResendInfo{Limit24h: ResendLimit24h, Used24h: used}
	deny := func(code, reason string) ResendInfo {
		out.Code, out.Reason = code, reason
		return out
	}
	switch {
	case st.TicketID == nil:
		return deny(ResendNoTicket, "Pendaftaran ini belum punya tiket.")
	case st.Erased:
		return deny(ResendErased, "Data peserta sudah dihapus, jadi email tidak bisa dikirim.")
	case st.Status != "confirmed" || st.TicketStatus == nil || *st.TicketStatus != "issued" || !st.TicketHasCode:
		return deny(ResendTicketInactive, "Tiket sudah dipakai atau dibatalkan, jadi email tiket tidak dikirim ulang.")
	case st.EventStatus != "published":
		return deny(ResendEventInactive, "Event sudah ditutup atau dibatalkan.")
	case !st.PassRegistered:
		return deny(ResendTicketNotReady, "Tiket belum siap di gerbang. Email tiket dikirim otomatis begitu tiket siap.")
	}
	if e := latest(rows, mailer.TplTicketReady); e != nil {
		switch {
		case e.Status == mailer.StatusQueued || e.Status == mailer.StatusDeferred || e.Status == mailer.StatusSending:
			return deny(ResendInProgress, "Email tiket masih dalam antrean pengiriman (mis. menunggu kuota) dan akan terkirim otomatis.")
		case e.Status == mailer.StatusSuppressed && (reasonOf(e) == mailer.ReasonReservedDomain || reasonOf(e) == mailer.ReasonInvalidAddress):
			return deny(ResendUndeliverable, "Alamat email peserta tidak bisa menerima email (domain contoh atau alamat tidak valid).")
		case e.Status == mailer.StatusSuppressed && reasonOf(e) == mailer.ReasonRejected:
			return deny(ResendUndeliverable, "Server email penerima menolak alamat peserta. Minta peserta memperbarui email akunnya.")
		}
	}
	if used >= ResendLimit24h && oldest != nil {
		next := oldest.Add(24 * time.Hour)
		out.NextAllowedAt = &next
		return deny(ResendLimitReached, fmt.Sprintf("Email tiket ini sudah dikirim ulang %d kali dalam 24 jam terakhir.", used))
	}
	if newest != nil && now.Sub(*newest) < ResendCooldown {
		next := newest.Add(ResendCooldown)
		out.NextAllowedAt = &next
		return deny(ResendTooSoon, "Email tiket baru saja dikirim ulang. Tunggu 2 menit sebelum mengirim ulang lagi.")
	}
	out.Allowed = true
	return out
}

func (h *handler) log() *slog.Logger {
	if h.d.Log == nil {
		return slog.Default()
	}
	return h.d.Log
}

func (h *handler) now() time.Time {
	if h.d.Clock != nil {
		return h.d.Clock.Now()
	}
	return time.Now()
}

func (h *handler) internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	h.log().Error("notify: "+op, slog.String("error", err.Error()), slog.String("request_id", reqctx.RequestID(r.Context())))
	httpx.Problem(w, r, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan. Silakan coba lagi.")
}

func pathIDs(r *http.Request) (orgID, regID uuid.UUID, ok bool) {
	o, err1 := uuid.Parse(chi.URLParam(r, authn.OrgParam))
	g, err2 := uuid.Parse(chi.URLParam(r, "registrationId"))
	return o, g, err1 == nil && err2 == nil
}

func notFound(w http.ResponseWriter, r *http.Request) {
	httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Pendaftaran tidak ditemukan.")
}

// emails: GET /orgs/{orgID}/registrations/{registrationId}/emails.
func (h *handler) emails(w http.ResponseWriter, r *http.Request) {
	orgID, regID, ok := pathIDs(r)
	if !ok {
		notFound(w, r)
		return
	}
	ctx := r.Context()
	pool := h.d.DB.Pool
	st, err := loadRegState(ctx, pool, regID, orgID)
	if errors.Is(err, errRegNotFound) {
		notFound(w, r)
		return
	}
	if err != nil {
		h.internalError(w, r, "status email", err)
		return
	}
	now := h.now()
	if st.Erased {
		// Data peserta sudah dihapus (PDP): riwayat email tidak ditampilkan lagi.
		gone := EmailSummary{State: "erased", Label: "Data peserta sudah dihapus", Level: mailer.LevelInfo}
		httpx.JSON(w, http.StatusOK, RegistrationEmails{RegistrationID: st.ID, Ticket: gone, Certificate: gone,
			TicketResend: resendInfo(st, nil, 0, nil, nil, now), Items: []EmailItem{}, GeneratedAt: now.UTC()})
		return
	}
	rows, err := loadEmails(ctx, pool, st)
	if err != nil {
		h.internalError(w, r, "email_log", err)
		return
	}
	var used int
	var oldest, newest *time.Time
	if st.TicketID != nil {
		if used, oldest, newest, err = resendUsage(ctx, pool, *st.TicketID); err != nil {
			h.internalError(w, r, "batas kirim ulang", err)
			return
		}
	}
	out := RegistrationEmails{RegistrationID: st.ID, Ticket: ticketSummary(st, rows, h.production),
		Certificate: certificateSummary(st, rows, h.production), TicketResend: resendInfo(st, rows, used, oldest, newest, now),
		Items: make([]EmailItem, 0, len(rows)), GeneratedAt: now.UTC()}
	for i := range rows {
		e := &rows[i]
		info := mailer.DescribeStatus(e.Status, reasonOf(e), h.production)
		out.Items = append(out.Items, EmailItem{Template: e.Template, TemplateLabel: mailer.TemplateLabel(e.Template), Status: e.Status,
			Reason: e.Reason, StatusLabel: info.Label, Hint: info.Hint, Level: info.Level, ToMasked: e.ToMasked,
			Resend: strings.Contains(e.DedupeKey, ":resend:"), CreatedAt: e.CreatedAt.UTC(), SentAt: e.SentAt})
	}
	httpx.JSON(w, http.StatusOK, out)
}

// ResendResult adalah respons 202 kirim ulang email tiket.
type ResendResult struct {
	Status       string `json:"status"` // queued
	ResendID     string `json:"resend_id"`
	Used24h      int    `json:"used_24h"`
	Remaining24h int    `json:"remaining_24h"`
}

// resendTicket: POST /orgs/{orgID}/registrations/{registrationId}/emails/ticket/resend.
// Kunci advisory per tiket menyerialkan permintaan bersamaan agar batas tidak terlewati;
// outbox notify.ticket_resend dan audit ditulis di tx yang sama.
func (h *handler) resendTicket(w http.ResponseWriter, r *http.Request) {
	orgID, regID, ok := pathIDs(r)
	p, okp := authn.PrincipalFrom(r.Context())
	if !ok || !okp {
		notFound(w, r)
		return
	}
	actorType := "user"
	if p.IsAdmin {
		actorType = "admin"
	}
	ctx := r.Context()
	var info ResendInfo
	var res ResendResult
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		raw := tx.Raw()
		st, err := loadRegState(ctx, raw, regID, orgID)
		if err != nil {
			return err
		}
		if st.TicketID != nil {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "ticket-email-resend:"+*st.TicketID); err != nil {
				return err
			}
		}
		rows, err := loadEmails(ctx, raw, st)
		if err != nil {
			return err
		}
		var used int
		var oldest, newest *time.Time
		if st.TicketID != nil {
			if used, oldest, newest, err = resendUsage(ctx, raw, *st.TicketID); err != nil {
				return err
			}
		}
		info = resendInfo(st, rows, used, oldest, newest, h.now())
		if !info.Allowed {
			return nil
		}
		ticketID := *st.TicketID
		resendID := uuid.NewV7().String()
		if err := tx.Emit(outbox.Event{Type: outbox.NotifyTicketResend, AggregateType: "ticket", AggregateID: ticketID,
			CorrelationID: st.ID, Payload: map[string]any{"ticket_id": ticketID, "registration_id": st.ID, "resend_id": resendID}}); err != nil {
			return err
		}
		subject, event := uuid.MustParse(st.UserID), uuid.MustParse(st.EventID)
		oid := orgID
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "panel", Action: ActionTicketResend,
			EntityType: "ticket", EntityID: ticketID, SubjectUserID: &subject, OrgID: &oid, EventID: &event,
			Details: map[string]any{"registration_id": st.ID, "resend_id": resendID, "count_24h": used + 1}})
		res = ResendResult{Status: mailer.StatusQueued, ResendID: resendID, Used24h: used + 1, Remaining24h: max(ResendLimit24h-used-1, 0)}
		return nil
	})
	switch {
	case errors.Is(err, errRegNotFound):
		notFound(w, r)
		return
	case err != nil:
		h.internalError(w, r, "kirim ulang email tiket", err)
		return
	}
	if !info.Allowed {
		status := http.StatusConflict
		if info.Code == ResendLimitReached || info.Code == ResendTooSoon {
			status = http.StatusTooManyRequests
			if info.NextAllowedAt != nil {
				secs := int(time.Until(*info.NextAllowedAt).Seconds()) + 1
				w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
			}
		}
		httpx.Problem(w, r, status, info.Code, info.Reason)
		return
	}
	httpx.JSON(w, http.StatusAccepted, res)
}
