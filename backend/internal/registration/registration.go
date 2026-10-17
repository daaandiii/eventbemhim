// Package registration: pendaftaran peserta, journey, tiket milik peserta,
// panel peserta/360/dashboard, dan hak subjek UU PDP (docs/PLAN.md §4b, §4g,
// §8.4). Pemilik: agen A2-events. Fungsi murni journey ada di sub-paket
// journey; read model lintas tabel di sub-paket regview.
package registration

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/events/seats"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/registration/regview"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Aturan bisnis pendaftaran (§4b, §8.5).
const (
	HoldDuration   = 15 * time.Minute
	MaxPendingUser = 2
)

// Register mendaftarkan rute peserta, panel, dan PDP.
func Register(r *httpx.Registrar, d deps.Deps) {
	h := newHandler(d)
	r.Handle(http.MethodPost, "/events/{eventId}/registrations", httpx.Participant, h.create)
	r.Handle(http.MethodPost, "/registrations/{registrationId}/cancel", httpx.Participant, h.cancel)
	r.Handle(http.MethodGet, "/me/registrations", httpx.Participant, h.listMine)
	r.Handle(http.MethodGet, "/me/registrations/{registrationId}", httpx.Participant, h.getMine)
	r.Handle(http.MethodPatch, "/me/registrations/{registrationId}", httpx.Participant, h.updateMine)
	r.Handle(http.MethodGet, "/me/tickets", httpx.Participant, h.myTickets)
	r.Handle(http.MethodGet, "/tickets/{ticketId}/qr", httpx.Participant, h.ticketQR)
	r.Handle(http.MethodGet, "/me/activity", httpx.Participant, h.myActivity)
	r.Handle(http.MethodGet, "/me/export", httpx.Participant, h.export)
	r.Handle(http.MethodPost, "/me/erase", httpx.Participant, h.erase)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/events/{eventId}/participants", httpx.AllRoles, h.participants)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/events/{eventId}/participants/export", httpx.OrgRole(httpx.RoleKetua, httpx.RoleSekretaris), h.exportParticipants)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/participants/{userId}/360", httpx.AllRoles, h.participant360)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/dashboard", httpx.AllRoles, h.dashboard)
}

type handler struct {
	d       deps.Deps
	baseURL string
	pdpKey  []byte // turunan AUTH_CODE_KEY untuk email_enc (nil bila tidak diset)
	cookies authn.Cookies
}

func newHandler(d deps.Deps) *handler {
	h := &handler{d: d, baseURL: d.Cfg.PublicBaseURL.String(), cookies: authn.Cookies{Secure: d.Cfg.PublicBaseURL.Secure()}}
	if h.d.Clock == nil {
		h.d.Clock = deps.SystemClock{}
	}
	h.pdpKey = loadEraseKey(d)
	return h
}

func (h *handler) now() time.Time { return h.d.Clock.Now() }

func (h *handler) internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	if h.d.Log != nil {
		h.d.Log.ErrorContext(r.Context(), "registration: "+op, "err", err)
	}
	httpx.Problem(w, r, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan. Silakan coba lagi.")
}

func principal(r *http.Request) (*authn.Principal, string) {
	p, ok := authn.PrincipalFrom(r.Context())
	if !ok {
		return nil, ""
	}
	if p.IsAdmin {
		return p, "admin"
	}
	return p, "user"
}

func notFound(w http.ResponseWriter, r *http.Request, what string) {
	httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", what+" tidak ditemukan.")
}

func pathUUID(r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	return id, err == nil
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

// problemError adalah galat domain yang dipetakan langsung ke Problem.
type problemError struct {
	status       int
	code, detail string
}

func (e *problemError) Error() string { return e.code }

func problem(status int, code, detail string) error { return &problemError{status, code, detail} }

func (h *handler) writeErr(w http.ResponseWriter, r *http.Request, op string, err error) {
	var pe *problemError
	if errors.As(err, &pe) {
		httpx.Problem(w, r, pe.status, pe.code, pe.detail)
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		notFound(w, r, "Data")
		return
	}
	h.internalError(w, r, op, err)
}

// loadOne memuat satu registrasi lewat read model (nil bila tidak ada).
func (h *handler) loadOne(ctx context.Context, f regview.Filter) (*regview.Item, error) {
	f.Limit = 1
	items, err := regview.Load(ctx, h.d.DB.Pool, f, h.now(), h.baseURL)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}

// createReq (skema RegistrationCreate).
type createReq struct {
	CertificateName      *string `json:"certificate_name"`
	NPM                  *string `json:"npm"`
	AdultConfirmed       bool    `json:"adult_confirmed"`
	PrivacyNoticeVersion string  `json:"privacy_notice_version"`
	PromotionConsent     bool    `json:"promotion_consent"`
}

var npmRe = regexp.MustCompile(`^[0-9A-Za-z.\-]{4,20}$`)

func mapSeatErr(err error) error {
	switch {
	case errors.Is(err, seats.ErrNotFound):
		return problem(http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
	case errors.Is(err, seats.ErrNotPublished):
		return problem(http.StatusConflict, "REGISTRATION_CLOSED", "Pendaftaran event ini tidak dibuka.")
	case errors.Is(err, seats.ErrNotOpen):
		return problem(http.StatusConflict, "REGISTRATION_NOT_OPEN", "Pendaftaran belum dibuka.")
	case errors.Is(err, seats.ErrClosed):
		return problem(http.StatusConflict, "REGISTRATION_CLOSED", "Pendaftaran sudah ditutup.")
	case errors.Is(err, seats.ErrFull):
		return problem(http.StatusConflict, "EVENT_FULL", "Kuota event sudah penuh.")
	}
	return err
}

// create: POST /events/{eventId}/registrations (idempoten). Kursi lewat
// seats.Acquire; event gratis langsung confirmed + outbox ticket.requested.
func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	p, actorType := principal(r)
	eventID, ok := pathUUID(r, "eventId")
	if p == nil || !ok {
		notFound(w, r, "Event")
		return
	}
	var req createReq
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	if !p.Verified {
		httpx.Problem(w, r, http.StatusForbidden, "EMAIL_NOT_VERIFIED", "Verifikasi email Anda terlebih dahulu sebelum mendaftar.")
		return
	}
	req.PrivacyNoticeVersion = strings.TrimSpace(req.PrivacyNoticeVersion)
	if req.PrivacyNoticeVersion == "" {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "CONSENT_REQUIRED", "Anda wajib menyetujui pemberitahuan privasi untuk mendaftar.")
		return
	}
	var certName *string
	if req.CertificateName != nil && strings.TrimSpace(*req.CertificateName) != "" {
		n, ok := NormalizeCertificateName(*req.CertificateName)
		if !ok {
			httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_CERTIFICATE_NAME", "Nama di sertifikat harus 3 sampai 80 karakter tanpa karakter khusus.")
			return
		}
		certName = &n
	}
	var npm *string
	if req.NPM != nil && strings.TrimSpace(*req.NPM) != "" {
		v := strings.TrimSpace(*req.NPM)
		if !npmRe.MatchString(v) {
			httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_NPM", "NPM tidak valid.")
			return
		}
		npm = &v
	}

	// Fast path idempoten: registrasi aktif sudah ada.
	if it, err := h.loadOne(r.Context(), regview.Filter{UserID: &p.UserID, EventID: &eventID, Status: "pending_payment"}); err != nil {
		h.internalError(w, r, "lookup", err)
		return
	} else if it != nil {
		httpx.JSON(w, http.StatusOK, it.Registration)
		return
	}
	if it, err := h.loadOne(r.Context(), regview.Filter{UserID: &p.UserID, EventID: &eventID, Status: "confirmed"}); err != nil {
		h.internalError(w, r, "lookup", err)
		return
	} else if it != nil {
		httpx.JSON(w, http.StatusOK, it.Registration)
		return
	}

	regID := uuid.NewV7()
	now := h.now()
	ctx := reqctx.WithCorrelationID(r.Context(), regID.String())
	existing := ""
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		var latest string
		err := tx.QueryRow(ctx, `SELECT version FROM privacy_notices WHERE effective_at <= now()
			ORDER BY effective_at DESC, created_at DESC LIMIT 1`).Scan(&latest)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(http.StatusUnprocessableEntity, "NOTICE_VERSION_UNKNOWN", "Pemberitahuan privasi belum tersedia. Silakan coba lagi nanti.")
		}
		if err != nil {
			return err
		}
		if latest != req.PrivacyNoticeVersion {
			return problem(http.StatusUnprocessableEntity, "NOTICE_OUTDATED", "Pemberitahuan privasi telah diperbarui. Muat ulang halaman lalu setujui versi terbaru.")
		}
		// Kunci baris user dulu (sebelum event) agar urutan kunci sejalan dengan
		// erase (users → registrations) dan callback (registrations → events).
		var fullName string
		var userNPM *string
		err = tx.QueryRow(ctx, `SELECT full_name, npm FROM users WHERE id = $1::uuid AND erased_at IS NULL FOR UPDATE`,
			p.UserID.String()).Scan(&fullName, &userNPM)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(http.StatusUnauthorized, "UNAUTHENTICATED", "Sesi Anda tidak valid atau sudah berakhir. Silakan masuk kembali.")
		}
		if err != nil {
			return err
		}
		ev, err := seats.Lock(ctx, tx, eventID)
		if err != nil {
			return mapSeatErr(err)
		}
		if ev.Status == "draft" {
			return problem(http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		}
		// Setelah kunci event: cek ulang registrasi aktif (serialisasi per event).
		err = tx.QueryRow(ctx, `SELECT id::text FROM registrations WHERE event_id = $1::uuid AND user_id = $2::uuid
			AND status IN ('pending_payment', 'confirmed')`, eventID.String(), p.UserID.String()).Scan(&existing)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := seats.Check(ev, now, false); err != nil {
			return mapSeatErr(err)
		}
		if !ev.AllowMinors && !req.AdultConfirmed {
			return problem(http.StatusUnprocessableEntity, "ADULT_CONFIRMATION_REQUIRED", "Konfirmasi bahwa Anda berusia minimal 18 tahun atau sudah menikah.")
		}
		if ev.RequiresNPM && npm == nil && (userNPM == nil || *userNPM == "") {
			return problem(http.StatusUnprocessableEntity, "NPM_REQUIRED", "Event ini mewajibkan NPM.")
		}
		if !ev.IsFree() {
			var pending int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM registrations WHERE user_id = $1::uuid AND status = 'pending_payment'`,
				p.UserID.String()).Scan(&pending); err != nil {
				return err
			}
			if pending >= MaxPendingUser {
				return problem(http.StatusConflict, "TOO_MANY_PENDING", "Anda masih punya 2 pendaftaran yang menunggu pembayaran. Selesaikan atau batalkan salah satunya dulu.")
			}
		}
		if certName == nil {
			if n, ok := NormalizeCertificateName(fullName); ok {
				certName = &n
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET
				adult_confirmed_at = CASE WHEN $2 THEN COALESCE(adult_confirmed_at, now()) ELSE adult_confirmed_at END,
				npm = COALESCE($3, npm), updated_at = now()
			WHERE id = $1::uuid`, p.UserID.String(), req.AdultConfirmed, npm); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version, event_id)
			VALUES ($1::uuid, 'privacy_notice', true, $2, $3::uuid)`, p.UserID.String(), latest, eventID.String()); err != nil {
			return err
		}
		uid, oid := p.UserID, ev.OrgID
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "core", Action: "consent.granted",
			EntityType: "consent", EntityID: "privacy_notice", SubjectUserID: &uid, OrgID: &oid, EventID: &eventID,
			Details: map[string]any{"purpose": "privacy_notice", "notice_version": latest}})
		if req.PromotionConsent {
			if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version, event_id)
				VALUES ($1::uuid, 'promotion', true, $2, $3::uuid)`, p.UserID.String(), latest, eventID.String()); err != nil {
				return err
			}
			tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "core", Action: "consent.granted",
				EntityType: "consent", EntityID: "promotion", SubjectUserID: &uid, OrgID: &oid, EventID: &eventID,
				Details: map[string]any{"purpose": "promotion", "notice_version": latest}})
		}
		status, amount := "pending_payment", ev.PriceIDR
		var hold *time.Time
		var confirmedAt *time.Time
		if ev.IsFree() {
			status = "confirmed"
			confirmedAt = &now
		} else {
			hu := now.Add(HoldDuration)
			hold = &hu
		}
		// npm_required: bukti bahwa event mewajibkan NPM saat pendaftaran ini dibuat
		// (baris event terkunci, NPM sudah dicek di atas). Ekspor panitia hanya
		// membawa NPM untuk pendaftaran bertanda ini (BL-18).
		if _, err := tx.Exec(ctx, `INSERT INTO registrations
			(id, event_id, org_id, user_id, status, hold_until, amount_idr, certificate_name, confirmed_at, npm_required)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9, $10)`,
			regID.String(), eventID.String(), ev.OrgID.String(), p.UserID.String(), status, hold, amount, certName, confirmedAt,
			ev.RequiresNPM); err != nil {
			return err
		}
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "core", Action: "registration.created",
			EntityType: "registration", EntityID: regID.String(), SubjectUserID: &uid, OrgID: &oid, EventID: &eventID,
			Details: map[string]any{"status": status, "amount_idr": amount, "free": ev.IsFree(), "npm_required": ev.RequiresNPM}})
		if ev.IsFree() {
			if err := tx.Emit(outbox.Event{Type: outbox.TicketRequested, AggregateType: "registration", AggregateID: regID.String(),
				CorrelationID: regID.String(), Payload: map[string]any{"registration_id": regID.String()}}); err != nil {
				return err
			}
			tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "core", Action: "registration.confirmed",
				EntityType: "registration", EntityID: regID.String(), SubjectUserID: &uid, OrgID: &oid, EventID: &eventID,
				Details: map[string]any{"reason": "free_event"}})
		}
		return nil
	})
	if err != nil && isUnique(err) {
		// Balapan antar-tx yang lolos kunci: kembalikan registrasi aktif.
		err, existing = nil, "lookup"
	}
	if err != nil {
		h.writeErr(w, r, "create", err)
		return
	}
	status := http.StatusCreated
	f := regview.Filter{RegistrationID: &regID}
	if existing != "" {
		status = http.StatusOK
		f = regview.Filter{UserID: &p.UserID, EventID: &eventID}
	}
	it, err := h.loadOne(r.Context(), f)
	if err != nil || it == nil {
		h.internalError(w, r, "reload", errors.Join(err, errors.New("registrasi tidak ditemukan setelah commit")))
		return
	}
	httpx.JSON(w, status, it.Registration)
}

// cancel: POST /registrations/{registrationId}/cancel. Hanya pending tanpa
// attempt aktif, atau registrasi gratis sebelum event mulai.
func (h *handler) cancel(w http.ResponseWriter, r *http.Request) {
	p, actorType := principal(r)
	regID, ok := pathUUID(r, "registrationId")
	if p == nil || !ok {
		notFound(w, r, "Pendaftaran")
		return
	}
	ctx := reqctx.WithCorrelationID(r.Context(), regID.String())
	now := h.now()
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		var status, eventID, orgID string
		var amount int64
		var confirmedPayment *string
		err := tx.QueryRow(ctx, `SELECT status, event_id::text, org_id::text, amount_idr, confirmed_payment_id::text
			FROM registrations WHERE id = $1::uuid AND user_id = $2::uuid FOR UPDATE`, regID.String(), p.UserID.String()).
			Scan(&status, &eventID, &orgID, &amount, &confirmedPayment)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(http.StatusNotFound, "NOT_FOUND", "Pendaftaran tidak ditemukan.")
		}
		if err != nil {
			return err
		}
		var startsAt time.Time
		if err := tx.QueryRow(ctx, `SELECT starts_at FROM events WHERE id = $1::uuid`, eventID).Scan(&startsAt); err != nil {
			return err
		}
		voided := ""
		switch {
		case status == "pending_payment":
			var active int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM payments WHERE registration_id = $1::uuid
				AND status IN ('CREATING', 'UNPAID') AND superseded_at IS NULL`, regID.String()).Scan(&active); err != nil {
				return err
			}
			if active > 0 {
				return problem(http.StatusConflict, "PAYMENT_IN_PROGRESS", "Pembayaran sedang berjalan. Tunggu hingga kedaluwarsa sebelum membatalkan.")
			}
		case status == "confirmed" && amount == 0 && confirmedPayment == nil:
			if !now.Before(startsAt) {
				return problem(http.StatusConflict, "EVENT_STARTED", "Pendaftaran tidak dapat dibatalkan setelah event dimulai.")
			}
			err := tx.QueryRow(ctx, `UPDATE tickets SET status = 'void', void_reason = 'registration_cancelled', voided_at = now(),
				version = version + 1, updated_at = now()
				WHERE registration_id = $1::uuid AND status = 'issued' RETURNING id::text`, regID.String()).Scan(&voided)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		default:
			return problem(http.StatusConflict, "CANNOT_CANCEL", "Pendaftaran ini tidak dapat dibatalkan.")
		}
		if _, err := tx.Exec(ctx, `UPDATE registrations SET status = 'cancelled', cancel_reason = 'user_cancelled',
			cancelled_at = now(), hold_until = NULL, updated_at = now() WHERE id = $1::uuid`, regID.String()); err != nil {
			return err
		}
		if status == "confirmed" {
			if err := tx.Emit(outbox.Event{Type: outbox.RegistrationCancelled, AggregateType: "registration", AggregateID: regID.String(),
				CorrelationID: regID.String(), Payload: map[string]any{"registration_id": regID.String()}}); err != nil {
				return err
			}
		}
		uid := p.UserID
		oid, _ := uuid.Parse(orgID)
		eid, _ := uuid.Parse(eventID)
		details := map[string]any{"from_status": status, "reason": "user_cancelled"}
		if voided != "" {
			details["ticket_id"] = voided
		}
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "core", Action: "registration.cancelled",
			EntityType: "registration", EntityID: regID.String(), SubjectUserID: &uid, OrgID: &oid, EventID: &eid, Details: details})
		return nil
	})
	if err != nil {
		h.writeErr(w, r, "cancel", err)
		return
	}
	it, err := h.loadOne(r.Context(), regview.Filter{RegistrationID: &regID, UserID: &p.UserID})
	if err != nil || it == nil {
		h.internalError(w, r, "reload", errors.Join(err, errors.New("registrasi hilang")))
		return
	}
	httpx.JSON(w, http.StatusOK, it.Registration)
}

// updateReq (skema RegistrationUpdate).
type updateReq struct {
	CertificateName string `json:"certificate_name"`
}

// updateMine: PATCH /me/registrations/{registrationId} (certificate_name).
func (h *handler) updateMine(w http.ResponseWriter, r *http.Request) {
	p, actorType := principal(r)
	regID, ok := pathUUID(r, "registrationId")
	if p == nil || !ok {
		notFound(w, r, "Pendaftaran")
		return
	}
	var req updateReq
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	name, ok := NormalizeCertificateName(req.CertificateName)
	if !ok {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_CERTIFICATE_NAME", "Nama di sertifikat harus 3 sampai 80 karakter tanpa karakter khusus.")
		return
	}
	ctx := reqctx.WithCorrelationID(r.Context(), regID.String())
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		var status, eventID, orgID, evStatus string
		var hasCert bool
		err := tx.QueryRow(ctx, `SELECT r.status, r.event_id::text, r.org_id::text, e.status,
				EXISTS (SELECT 1 FROM certificates c WHERE c.registration_id = r.id)
			FROM registrations r JOIN events e ON e.id = r.event_id
			WHERE r.id = $1::uuid AND r.user_id = $2::uuid FOR UPDATE OF r`, regID.String(), p.UserID.String()).
			Scan(&status, &eventID, &orgID, &evStatus, &hasCert)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(http.StatusNotFound, "NOT_FOUND", "Pendaftaran tidak ditemukan.")
		}
		if err != nil {
			return err
		}
		if hasCert {
			return problem(http.StatusConflict, "CERTIFICATE_ISSUED", "Sertifikat sudah terbit. Hubungi panitia untuk penerbitan ulang.")
		}
		if evStatus == "closed" {
			return problem(http.StatusConflict, "EVENT_CLOSED", "Event sudah ditutup sehingga nama tidak dapat diubah.")
		}
		if status != "pending_payment" && status != "confirmed" {
			return problem(http.StatusConflict, "REGISTRATION_INACTIVE", "Pendaftaran ini tidak aktif.")
		}
		if _, err := tx.Exec(ctx, `UPDATE registrations SET certificate_name = $2, updated_at = now() WHERE id = $1::uuid`,
			regID.String(), name); err != nil {
			return err
		}
		uid := p.UserID
		oid, _ := uuid.Parse(orgID)
		eid, _ := uuid.Parse(eventID)
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "core",
			Action: "registration.certificate_name_updated", EntityType: "registration", EntityID: regID.String(),
			SubjectUserID: &uid, OrgID: &oid, EventID: &eid, Details: map[string]any{"field": "certificate_name"}})
		return nil
	})
	if err != nil {
		h.writeErr(w, r, "update", err)
		return
	}
	it, err := h.loadOne(r.Context(), regview.Filter{RegistrationID: &regID, UserID: &p.UserID})
	if err != nil || it == nil {
		h.internalError(w, r, "reload", errors.Join(err, errors.New("registrasi hilang")))
		return
	}
	httpx.JSON(w, http.StatusOK, it.Registration)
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

// Pagination (skema Pagination).
type Pagination struct {
	NextCursor *string `json:"next_cursor"`
	Limit      int     `json:"limit"`
	Total      *int    `json:"total"`
}

func validRegStatus(s string) bool {
	switch s {
	case "", "pending_payment", "confirmed", "expired", "cancelled", "refunded":
		return true
	}
	return false
}

// listMine: GET /me/registrations?status&cursor&limit.
func (h *handler) listMine(w http.ResponseWriter, r *http.Request) {
	p, _ := principal(r)
	if p == nil {
		notFound(w, r, "Pendaftaran")
		return
	}
	limit, ok := parseLimit(r)
	status := r.URL.Query().Get("status")
	cur, err := regview.DecodeCursor(r.URL.Query().Get("cursor"))
	if !ok || err != nil || !validRegStatus(status) {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Parameter status, cursor, atau limit tidak valid.")
		return
	}
	items, err := regview.Load(r.Context(), h.d.DB.Pool, regview.Filter{UserID: &p.UserID, Status: status, After: cur, Limit: limit + 1}, h.now(), h.baseURL)
	if err != nil {
		h.internalError(w, r, "list mine", err)
		return
	}
	out := make([]regview.Registration, 0, len(items))
	pg := Pagination{Limit: limit}
	for i, it := range items {
		if i == limit {
			c := regview.Cursor{At: items[i-1].CreatedAt, ID: items[i-1].ID}.Encode()
			pg.NextCursor = &c
			break
		}
		out = append(out, it.Registration)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out, "pagination": pg})
}

// getMine: GET /me/registrations/{registrationId}; milik orang lain → 404.
func (h *handler) getMine(w http.ResponseWriter, r *http.Request) {
	p, _ := principal(r)
	regID, ok := pathUUID(r, "registrationId")
	if p == nil || !ok {
		notFound(w, r, "Pendaftaran")
		return
	}
	it, err := h.loadOne(r.Context(), regview.Filter{RegistrationID: &regID, UserID: &p.UserID})
	if err != nil {
		h.internalError(w, r, "get mine", err)
		return
	}
	if it == nil {
		notFound(w, r, "Pendaftaran")
		return
	}
	httpx.JSON(w, http.StatusOK, it.Registration)
}

// myTickets: GET /me/tickets (tanpa code/short_code).
func (h *handler) myTickets(w http.ResponseWriter, r *http.Request) {
	p, _ := principal(r)
	if p == nil {
		notFound(w, r, "Tiket")
		return
	}
	limit, ok := parseLimit(r)
	cur, err := regview.DecodeCursor(r.URL.Query().Get("cursor"))
	if !ok || err != nil {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Parameter cursor atau limit tidak valid.")
		return
	}
	items, err := regview.Load(r.Context(), h.d.DB.Pool, regview.Filter{UserID: &p.UserID, After: cur, Limit: 500}, h.now(), h.baseURL)
	if err != nil {
		h.internalError(w, r, "tickets", err)
		return
	}
	out := make([]regview.Ticket, 0)
	pg := Pagination{Limit: limit}
	for _, it := range items {
		if it.Ticket == nil {
			continue
		}
		if len(out) == limit {
			last := out[len(out)-1]
			for _, x := range items {
				if x.ID == last.RegistrationID {
					c := regview.Cursor{At: x.CreatedAt, ID: x.ID}.Encode()
					pg.NextCursor = &c
				}
			}
			break
		}
		out = append(out, *it.Ticket)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out, "pagination": pg})
}

// TicketQR (skema TicketQr). Satu-satunya respons yang memuat code/short_code.
type TicketQR struct {
	TicketID    string           `json:"ticket_id"`
	Code        string           `json:"code"`
	ShortCode   string           `json:"short_code"`
	Status      string           `json:"status"`
	ReadyToScan bool             `json:"ready_to_scan"`
	Event       regview.EventRef `json:"event"`
}

// ticketQR: GET /tickets/{ticketId}/qr (pemilik saja). Isi code tidak pernah di-log.
func (h *handler) ticketQR(w http.ResponseWriter, r *http.Request) {
	p, _ := principal(r)
	ticketID, ok := pathUUID(r, "ticketId")
	if p == nil || !ok {
		notFound(w, r, "Tiket")
		return
	}
	var regID string
	var code *string
	var short, status string
	err := h.d.DB.Pool.QueryRow(r.Context(), `SELECT registration_id::text, code, short_code, status FROM tickets
		WHERE id = $1::uuid AND user_id = $2::uuid`, ticketID.String(), p.UserID.String()).Scan(&regID, &code, &short, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		notFound(w, r, "Tiket")
		return
	}
	if err != nil {
		h.internalError(w, r, "qr", err)
		return
	}
	if status == "void" || code == nil {
		httpx.Problem(w, r, http.StatusConflict, "TICKET_VOID", "Tiket ini sudah tidak berlaku.")
		return
	}
	rid, _ := uuid.Parse(regID)
	it, err := h.loadOne(r.Context(), regview.Filter{RegistrationID: &rid, UserID: &p.UserID})
	if err != nil || it == nil || it.Ticket == nil {
		h.internalError(w, r, "qr reload", errors.Join(err, errors.New("tiket tanpa registrasi")))
		return
	}
	w.Header().Set("Pragma", "no-cache")
	httpx.JSON(w, http.StatusOK, TicketQR{TicketID: ticketID.String(), Code: *code, ShortCode: strings.TrimSpace(short),
		Status: status, ReadyToScan: it.Ticket.ReadyToScan, Event: it.Event})
}
