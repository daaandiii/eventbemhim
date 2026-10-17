// Package attendance adalah sisi panel untuk gerbang (perangkat mitra absensi),
// pemindaian terbaru, ringkasan kehadiran, dan check-in manual (docs/PLAN.md
// §4d, §4h(8)). Kehadiran dari pemindaian masuk lewat webhook (paket webhooks).
package attendance

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/absensiclient"
	"github.com/daaandiii/eventbemhim/backend/internal/absensisync"
	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// GateOpenBefore sama dengan jendela pass absensisync (valid_from = starts_at - 3 jam).
const GateOpenBefore = 3 * time.Hour

// Register mendaftarkan rute panel gerbang dan kehadiran.
func Register(r *httpx.Registrar, d deps.Deps) {
	h := &handler{d: d}
	base := "/orgs/{orgID}/events/{eventId}"
	r.HandleOrg(http.MethodPost, base+"/gates", httpx.OrgRole(httpx.RoleKetua, httpx.RoleGerbang), h.createGate)
	r.HandleOrg(http.MethodGet, base+"/gates", httpx.AllRoles, h.listGates)
	r.HandleOrg(http.MethodDelete, base+"/gates/{deviceID}", httpx.OrgRole(httpx.RoleKetua, httpx.RoleGerbang), h.deleteGate)
	r.HandleOrg(http.MethodGet, base+"/gates/scans", httpx.AllRoles, h.recentScans)
	r.HandleOrg(http.MethodPost, base+"/gates/resync", httpx.OrgRole(httpx.RoleKetua, httpx.RoleGerbang), h.resync)
	r.HandleOrg(http.MethodGet, base+"/attendance-summary", httpx.AllRoles, h.summary)
	r.HandleOrg(http.MethodPost, base+"/attendances/manual", httpx.OrgRole(httpx.RoleKetua, httpx.RoleGerbang), h.manual)
}

type handler struct{ d deps.Deps }

func (h *handler) log() *slog.Logger {
	if h.d.Log == nil {
		return slog.Default()
	}
	return h.d.Log
}

func (h *handler) internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	h.log().Error("attendance: "+op, slog.String("error", err.Error()), slog.String("request_id", reqctx.RequestID(r.Context())))
	httpx.Problem(w, r, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan. Silakan coba lagi.")
}

// partnerError memetakan galat mitra absensi ke respons panel.
func (h *handler) partnerError(w http.ResponseWriter, r *http.Request, op string, err error) {
	h.log().Warn("attendance: mitra absensi: "+op, slog.String("error", err.Error()))
	switch {
	case errors.Is(err, absensiclient.ErrNotFound):
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Perangkat gerbang tidak ditemukan.")
	case errors.Is(err, absensiclient.ErrInvalid):
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "GATE_INVALID", "Data perangkat gerbang ditolak sistem absensi. Periksa label dan jadwal event.")
	default:
		httpx.Problem(w, r, http.StatusBadGateway, "ABSENSI_UNAVAILABLE", "Sistem absensi sedang tidak bisa dihubungi. Silakan coba lagi sebentar lagi.")
	}
}

type eventInfo struct {
	ID, OrgID, Title, Status string
	StartsAt, EndsAt         time.Time
	GraceSeconds             int64
}

// loadEvent memuat event milik org (objek org lain = 404).
func (h *handler) loadEvent(w http.ResponseWriter, r *http.Request) (*eventInfo, bool) {
	orgID, err1 := uuid.Parse(chi.URLParam(r, authn.OrgParam))
	eventID, err2 := uuid.Parse(chi.URLParam(r, "eventId"))
	if err1 != nil || err2 != nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return nil, false
	}
	var e eventInfo
	err := h.d.DB.Pool.QueryRow(r.Context(), `SELECT id::text, org_id::text, title, status, starts_at, ends_at,
		extract(epoch FROM close_grace)::bigint FROM events WHERE id = $1::uuid AND org_id = $2::uuid`,
		eventID.String(), orgID.String()).Scan(&e.ID, &e.OrgID, &e.Title, &e.Status, &e.StartsAt, &e.EndsAt, &e.GraceSeconds)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return nil, false
	}
	if err != nil {
		h.internalError(w, r, "load event", err)
		return nil, false
	}
	return &e, true
}

func (h *handler) absensi(w http.ResponseWriter, r *http.Request) (*absensiclient.Client, bool) {
	if h.d.Absensi == nil {
		httpx.Problem(w, r, http.StatusServiceUnavailable, "ABSENSI_NOT_CONFIGURED", "Integrasi sistem absensi belum dikonfigurasi.")
		return nil, false
	}
	return h.d.Absensi, true
}

func uuidPtr(s string) *uuid.UUID {
	u, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &u
}

func actor(r *http.Request) (*authn.Principal, bool) {
	return authn.PrincipalFrom(r.Context())
}

type createGateRequest struct {
	Label      string     `json:"label"`
	ValidFrom  *time.Time `json:"valid_from"`
	ValidUntil *time.Time `json:"valid_until"`
}

// GateWindow menghitung jendela default perangkat: starts_at - 3 jam s.d. ends_at + close_grace.
func GateWindow(startsAt, endsAt time.Time, grace time.Duration) (time.Time, time.Time) {
	return startsAt.Add(-GateOpenBefore), endsAt.Add(grace)
}

func (h *handler) createGate(w http.ResponseWriter, r *http.Request) {
	e, ok := h.loadEvent(w, r)
	if !ok {
		return
	}
	var req createGateRequest
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	req.Label = strings.TrimSpace(req.Label)
	if n := utf8.RuneCountInString(req.Label); n < 1 || n > 60 {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_LABEL", "Label gerbang wajib diisi, maksimal 60 karakter.")
		return
	}
	if e.Status != "published" {
		httpx.Problem(w, r, http.StatusConflict, "EVENT_NOT_ACTIVE", "Gerbang hanya bisa dibuat untuk event yang sedang dipublikasikan.")
		return
	}
	from, until := GateWindow(e.StartsAt, e.EndsAt, time.Duration(e.GraceSeconds)*time.Second)
	if req.ValidFrom != nil {
		from = *req.ValidFrom
	}
	if req.ValidUntil != nil {
		until = *req.ValidUntil
	}
	if !until.After(from) {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_WINDOW", "Waktu berakhir gerbang harus setelah waktu mulai.")
		return
	}
	cli, ok := h.absensi(w, r)
	if !ok {
		return
	}
	created, err := cli.CreateDevice(r.Context(), absensiclient.DeviceCreate{EventRef: e.ID, Label: req.Label, ValidFrom: from, ValidUntil: until})
	if err != nil {
		h.partnerError(w, r, "create device", err)
		return
	}
	if p, ok := actor(r); ok {
		if err := h.d.DB.WriteAuditStandalone(r.Context(), audit.Entry{
			ActorType: "user", ActorID: p.UserID.String(), SourceSystem: "panel",
			Action: "gate.created", EntityType: "device", EntityID: created.Device.ID,
			OrgID: uuidPtr(e.OrgID), EventID: uuidPtr(e.ID), Details: map[string]any{"device_id": created.Device.ID},
		}); err != nil {
			h.log().Warn("audit gate.created gagal", slog.String("error", err.Error()))
		}
	}
	// Token/kode pemasangan sekali pakai: hanya dikirim di respons ini (no-store), tidak di-log.
	httpx.JSON(w, http.StatusCreated, map[string]any{
		"device":            created.Device,
		"enroll_token":      created.EnrollToken,
		"enroll_code":       created.EnrollCode,
		"enroll_expires_at": created.EnrollExpiresAt,
		"enroll_url":        h.d.Cfg.PublicBaseURL.Abs("/absensi/pasang") + "#t=" + created.EnrollToken,
	})
}

func (h *handler) listGates(w http.ResponseWriter, r *http.Request) {
	e, ok := h.loadEvent(w, r)
	if !ok {
		return
	}
	cli, ok := h.absensi(w, r)
	if !ok {
		return
	}
	list, err := cli.ListDevices(r.Context(), absensiclient.ListDevicesParams{EventRef: e.ID, Status: r.URL.Query().Get("status"), Limit: 200})
	if err != nil {
		h.partnerError(w, r, "list devices", err)
		return
	}
	items := list.Items
	if items == nil {
		items = []absensiclient.Device{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handler) deleteGate(w http.ResponseWriter, r *http.Request) {
	e, ok := h.loadEvent(w, r)
	if !ok {
		return
	}
	deviceID := chi.URLParam(r, "deviceID")
	if _, err := uuid.Parse(deviceID); err != nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Perangkat gerbang tidak ditemukan.")
		return
	}
	cli, ok := h.absensi(w, r)
	if !ok {
		return
	}
	// Pastikan perangkat milik event ini (org lain tidak boleh mencabut).
	list, err := cli.ListDevices(r.Context(), absensiclient.ListDevicesParams{EventRef: e.ID, Limit: 200})
	if err != nil {
		h.partnerError(w, r, "list devices", err)
		return
	}
	found := false
	for _, dev := range list.Items {
		if strings.EqualFold(dev.ID, deviceID) {
			found = true
			break
		}
	}
	if !found {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Perangkat gerbang tidak ditemukan.")
		return
	}
	if err := cli.DeleteDevice(r.Context(), deviceID); err != nil && !errors.Is(err, absensiclient.ErrNotFound) {
		h.partnerError(w, r, "delete device", err)
		return
	}
	if p, ok := actor(r); ok {
		if err := h.d.DB.WriteAuditStandalone(r.Context(), audit.Entry{
			ActorType: "user", ActorID: p.UserID.String(), SourceSystem: "panel",
			Action: "gate.revoked", EntityType: "device", EntityID: deviceID,
			OrgID: uuidPtr(e.OrgID), EventID: uuidPtr(e.ID), Details: map[string]any{"device_id": deviceID},
		}); err != nil {
			h.log().Warn("audit gate.revoked gagal", slog.String("error", err.Error()))
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) recentScans(w http.ResponseWriter, r *http.Request) {
	e, ok := h.loadEvent(w, r)
	if !ok {
		return
	}
	cli, ok := h.absensi(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 200 {
		limit = 50
	}
	scans, err := cli.RecentScans(r.Context(), e.ID, limit)
	if err != nil {
		h.partnerError(w, r, "recent scans", err)
		return
	}
	if scans == nil {
		scans = []absensiclient.RecentScan{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": scans})
}

// Summary adalah ringkasan kehadiran (dibaca ulang klien, bukan increment).
type Summary struct {
	EventID         string         `json:"event_id"`
	EventStatus     string         `json:"event_status"`
	Confirmed       int            `json:"confirmed"`
	Attended        int            `json:"attended"`
	NotAttended     int            `json:"not_attended"`
	Rejections      int            `json:"rejections"`
	TicketsUnsynced int            `json:"tickets_unsynced"`
	Certificates    int            `json:"certificates"`
	LastScanAt      *time.Time     `json:"last_scan_at"`
	ByEntryMethod   map[string]int `json:"by_entry_method"`
	GeneratedAt     time.Time      `json:"generated_at"`
}

// LoadSummary menghitung ringkasan kehadiran satu event dari DB core.
func LoadSummary(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, eventID string) (*Summary, error) {
	s := Summary{EventID: eventID, ByEntryMethod: map[string]int{}, GeneratedAt: time.Now().UTC()}
	err := q.QueryRow(ctx, `SELECT e.status,
		(SELECT count(*) FROM registrations r WHERE r.event_id = e.id AND r.status = 'confirmed'),
		(SELECT count(*) FROM attendances a JOIN registrations r ON r.id = a.registration_id
			WHERE a.event_id = e.id AND r.status = 'confirmed'),
		(SELECT count(*) FROM attendance_rejections x WHERE x.event_id = e.id),
		(SELECT count(*) FROM tickets t WHERE t.event_id = e.id AND t.status = 'issued' AND t.absensi_synced_version < t.version),
		(SELECT count(*) FROM certificates c WHERE c.event_id = e.id),
		(SELECT max(a.scanned_at) FROM attendances a WHERE a.event_id = e.id)
		FROM events e WHERE e.id = $1::uuid`, eventID).
		Scan(&s.EventStatus, &s.Confirmed, &s.Attended, &s.Rejections, &s.TicketsUnsynced, &s.Certificates, &s.LastScanAt)
	if err != nil {
		return nil, err
	}
	s.NotAttended = max(s.Confirmed-s.Attended, 0)
	rows, err := q.Query(ctx, `SELECT entry_method, count(*) FROM attendances WHERE event_id = $1::uuid GROUP BY entry_method`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var m string
		var n int
		if err := rows.Scan(&m, &n); err != nil {
			return nil, err
		}
		s.ByEntryMethod[m] = n
	}
	return &s, rows.Err()
}

func (h *handler) summary(w http.ResponseWriter, r *http.Request) {
	e, ok := h.loadEvent(w, r)
	if !ok {
		return
	}
	s, err := LoadSummary(r.Context(), h.d.DB.Pool, e.ID)
	if err != nil {
		h.internalError(w, r, "summary", err)
		return
	}
	httpx.JSON(w, http.StatusOK, s)
}

type manualRequest struct {
	RegistrationID string `json:"registration_id"`
	Reason         string `json:"reason"`
}

// Galat check-in manual.
var (
	ErrNotFound        = errors.New("attendance: registrasi tidak ditemukan")
	ErrAlreadyAttended = errors.New("attendance: peserta sudah tercatat hadir")
	ErrNotEligible     = errors.New("attendance: registrasi belum confirmed atau tiket belum terbit")
	ErrEventInactive   = errors.New("attendance: event tidak aktif")
)

// ManualCheckin mencatat kehadiran dari panel (source='panel', alasan wajib, diaudit).
func ManualCheckin(ctx context.Context, d deps.Deps, orgID, eventID, regID, actorID uuid.UUID, reason string) (attID, ticketID string, err error) {
	err = d.DB.InTx(ctx, func(tx *db.Tx) error {
		var tStatus, rStatus, eStatus, userID string
		var hasAtt bool
		err := tx.QueryRow(ctx, `SELECT t.id::text, t.status, r.status, e.status, r.user_id::text,
			EXISTS (SELECT 1 FROM attendances a WHERE a.ticket_id = t.id)
			FROM registrations r
			JOIN events e ON e.id = r.event_id
			JOIN tickets t ON t.registration_id = r.id
			WHERE r.id = $1::uuid AND r.event_id = $2::uuid AND r.org_id = $3::uuid
			FOR UPDATE OF t`, regID.String(), eventID.String(), orgID.String()).
			Scan(&ticketID, &tStatus, &rStatus, &eStatus, &userID, &hasAtt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		switch {
		case hasAtt:
			return ErrAlreadyAttended
		case eStatus != "published" && eStatus != "closed":
			return ErrEventInactive
		case rStatus != "confirmed" || tStatus != "issued":
			return ErrNotEligible
		}
		if err := tx.QueryRow(ctx, `INSERT INTO attendances
			(ticket_id, registration_id, event_id, org_id, source, entry_method, recorded_by, scanned_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'panel', 'panel', $5::uuid, now())
			RETURNING id::text`, ticketID, regID.String(), eventID.String(), orgID.String(), actorID.String()).Scan(&attID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE tickets SET status = 'used', used_at = now(), updated_at = now()
			WHERE id = $1::uuid AND status = 'issued'`, ticketID); err != nil {
			return err
		}
		tx.Audit(audit.Entry{
			ActorType: "user", ActorID: actorID.String(), SourceSystem: "panel",
			Action: "attendance.manual", EntityType: "attendance", EntityID: attID,
			SubjectUserID: uuidPtr(userID), OrgID: &orgID, EventID: &eventID,
			Details: map[string]any{"ticket_id": ticketID, "registration_id": regID.String(), "reason": reason},
		})
		return tx.Emit(outbox.Event{Type: outbox.AttendanceRecorded, AggregateType: "attendance", AggregateID: attID,
			CorrelationID: regID.String(), Payload: map[string]any{"attendance_id": attID}})
	})
	return attID, ticketID, err
}

func (h *handler) manual(w http.ResponseWriter, r *http.Request) {
	e, ok := h.loadEvent(w, r)
	if !ok {
		return
	}
	p, ok := actor(r)
	if !ok {
		httpx.Problem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Silakan masuk terlebih dahulu.")
		return
	}
	var req manualRequest
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	regID, err := uuid.Parse(req.RegistrationID)
	if err != nil {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_REGISTRATION", "Pilih peserta yang akan dicatat hadir.")
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if n := utf8.RuneCountInString(req.Reason); n < 5 || n > 200 {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "REASON_REQUIRED", "Alasan check-in manual wajib diisi (5 sampai 200 karakter).")
		return
	}
	attID, ticketID, err := ManualCheckin(r.Context(), h.d, uuid.MustParse(e.OrgID), uuid.MustParse(e.ID), regID, p.UserID, req.Reason)
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Peserta tidak ditemukan di event ini.")
		return
	case errors.Is(err, ErrAlreadyAttended):
		httpx.Problem(w, r, http.StatusConflict, "ALREADY_ATTENDED", "Peserta ini sudah tercatat hadir.")
		return
	case errors.Is(err, ErrEventInactive):
		httpx.Problem(w, r, http.StatusConflict, "EVENT_NOT_ACTIVE", "Event ini tidak sedang berjalan.")
		return
	case errors.Is(err, ErrNotEligible):
		httpx.Problem(w, r, http.StatusConflict, "NOT_ELIGIBLE", "Pendaftaran peserta belum terkonfirmasi atau tiketnya belum terbit.")
		return
	case err != nil:
		h.internalError(w, r, "manual", err)
		return
	}
	// SHOULD: sinkronkan ke mitra (best effort, idempoten di mitra).
	if h.d.Absensi != nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		if _, err := h.d.Absensi.CheckinPass(ctx, ticketID, absensiclient.CheckinRequest{Reason: req.Reason, ActorLabel: "Panel panitia"}); err != nil {
			h.log().Warn("sinkron check-in manual ke mitra gagal", slog.String("ticket_id", ticketID), slog.String("error", err.Error()))
		}
		cancel()
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"attendance_id": attID, "ticket_id": ticketID})
}

// ResyncTimeout membatasi satu putaran "Sinkronkan ulang gerbang" di latar.
const ResyncTimeout = 5 * time.Minute

var (
	resyncRunning sync.Map       // event_id -> struct{}; satu putaran per event
	resyncWG      sync.WaitGroup // dipakai tes untuk menunggu putaran selesai
)

// resyncFn dapat diganti tes; default absensisync.ResyncEvent (PUT berversi, idempoten).
var resyncFn = func(ctx context.Context, d deps.Deps, eventID string) (int, error) {
	return absensisync.New(d).ResyncEvent(ctx, eventID)
}

// resync: POST /orgs/{orgID}/events/{eventId}/gates/resync. Menjadwalkan PUT
// ulang semua pass event ke mitra absensi di latar (202 + jumlah tiket), diaudit
// "gates.resync_requested". Kegagalan per tiket dicatat absensisync dan diulang sweeper.
func (h *handler) resync(w http.ResponseWriter, r *http.Request) {
	e, ok := h.loadEvent(w, r)
	if !ok {
		return
	}
	if _, ok := h.absensi(w, r); !ok {
		return
	}
	if e.Status == "draft" {
		httpx.Problem(w, r, http.StatusConflict, "EVENT_NOT_ACTIVE", "Event masih draf, belum ada tiket untuk disinkronkan.")
		return
	}
	var total int
	if err := h.d.DB.Pool.QueryRow(r.Context(), `SELECT count(*)::int FROM tickets WHERE event_id = $1::uuid`, e.ID).Scan(&total); err != nil {
		h.internalError(w, r, "resync count", err)
		return
	}
	if _, busy := resyncRunning.LoadOrStore(e.ID, struct{}{}); busy {
		httpx.Problem(w, r, http.StatusConflict, "RESYNC_IN_PROGRESS", "Sinkronisasi ulang gerbang untuk event ini sedang berjalan. Silakan tunggu sebentar.")
		return
	}
	if p, ok := actor(r); ok {
		if err := h.d.DB.WriteAuditStandalone(r.Context(), audit.Entry{
			ActorType: "user", ActorID: p.UserID.String(), SourceSystem: "panel",
			Action: "gates.resync_requested", EntityType: "event", EntityID: e.ID,
			OrgID: uuidPtr(e.OrgID), EventID: uuidPtr(e.ID), Details: map[string]any{"tickets": total},
		}); err != nil {
			h.log().Warn("audit gates.resync_requested gagal", slog.String("error", err.Error()))
		}
	}
	resyncWG.Add(1)
	go func(eventID string, parent context.Context) {
		defer resyncWG.Done()
		defer resyncRunning.Delete(eventID)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), ResyncTimeout)
		defer cancel()
		n, err := resyncFn(ctx, h.d, eventID)
		attrs := []any{slog.String("event_id", eventID), slog.Int("synced", n), slog.Int("total", total)}
		if err != nil {
			h.log().Warn("attendance: resync gerbang sebagian gagal", append(attrs, slog.String("error", err.Error()))...)
			return
		}
		h.log().Info("attendance: resync gerbang selesai", attrs...)
	}(e.ID, r.Context())
	httpx.JSON(w, http.StatusAccepted, map[string]any{"queued": total})
}
