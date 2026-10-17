package certificate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/registration"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Register mendaftarkan rute penutupan event, sertifikat, dan verifikasi publik.
func Register(r *httpx.Registrar, d deps.Deps) {
	h := &handler{d: d}
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/events/{eventId}/close", httpx.AllRoles, h.closeInfo)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/events/{eventId}/close", httpx.OrgRole(httpx.RoleKetua), h.close)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/events/{eventId}/certificate/preview", httpx.OrgRole(httpx.RoleKetua, httpx.RoleSekretaris), h.preview)
	r.HandleOrg(http.MethodGet, "/orgs/{orgID}/events/{eventId}/certificates", httpx.AllRoles, h.listEvent)
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/certificates/{certificateID}/reissue", httpx.OrgRole(httpx.RoleKetua, httpx.RoleSekretaris), h.reissue)
	r.Handle(http.MethodGet, "/me/certificates", httpx.Participant, h.mine)
	r.Handle(http.MethodGet, "/certificates/{certificateID}/pdf", httpx.Participant, h.pdf)
	limited := httprate.Limit(30, time.Minute,
		httprate.WithKeyFuncs(keyByClientIP),
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			httpx.Problem(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak permintaan verifikasi. Silakan coba lagi sebentar lagi.")
		}))(http.HandlerFunc(h.verify))
	r.Handle(http.MethodGet, "/verify/{code}", httpx.Public, limited.ServeHTTP)
}

func keyByClientIP(r *http.Request) (string, error) {
	if ip := reqctx.ClientIP(r.Context()); ip != "" {
		return ip, nil
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr, nil
	}
	return host, nil
}

type handler struct{ d deps.Deps }

func pathUUID(r *http.Request, name string) (uuid.UUID, bool) {
	u, err := uuid.Parse(chi.URLParam(r, name))
	return u, err == nil
}

func (h *handler) internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	logOf(h.d).Error("certificate: "+op, slog.String("error", err.Error()), slog.String("request_id", reqctx.RequestID(r.Context())))
	httpx.Problem(w, r, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan. Silakan coba lagi.")
}

func (h *handler) closeInfo(w http.ResponseWriter, r *http.Request) {
	orgID, _ := pathUUID(r, authn.OrgParam)
	eventID, ok := pathUUID(r, "eventId")
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	ci, err := LoadCloseInfo(r.Context(), h.d.DB.Pool, orgID, eventID, nowOf(h.d))
	if errors.Is(err, ErrEventNotFound) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	if err != nil {
		h.internalError(w, r, "close info", err)
		return
	}
	httpx.JSON(w, http.StatusOK, ci)
}

// closeRequest (skema CloseEventRequest). Body opsional: klien lama mengirim
// body kosong atau {}; field lain (acknowledged, note) diabaikan.
// ConfirmEarly nil berarti field tidak dikirim (klien lama), lihat CloseOptions.LegacyClient.
type closeRequest struct {
	ConfirmEarly *bool `json:"confirm_early"`
}

// decodeCloseRequest membaca body opsional tanpa menolak field asing (kompatibel
// dengan klien lama); JSON rusak tetap ditolak agar konfirmasi tidak salah baca.
func decodeCloseRequest(r *http.Request) (closeRequest, error) {
	var req closeRequest
	if r.Body == nil {
		return req, nil
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		return req, err
	}
	if strings.TrimSpace(string(b)) == "" {
		return req, nil
	}
	return req, json.Unmarshal(b, &req)
}

func (h *handler) close(w http.ResponseWriter, r *http.Request) {
	p, _ := authn.PrincipalFrom(r.Context())
	orgID, _ := pathUUID(r, authn.OrgParam)
	eventID, ok := pathUUID(r, "eventId")
	if !ok || p == nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	req, err := decodeCloseRequest(r)
	if err != nil {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_JSON", "Format data tidak valid. Periksa kembali isian Anda.")
		return
	}
	err = CloseManual(r.Context(), h.d, orgID, eventID, p.UserID, CloseOptions{
		ConfirmEarly: req.ConfirmEarly != nil && *req.ConfirmEarly,
		LegacyClient: req.ConfirmEarly == nil,
	})
	switch {
	case errors.Is(err, ErrEventNotFound):
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	case errors.Is(err, ErrAlreadyClosed):
		httpx.Problem(w, r, http.StatusConflict, "EVENT_ALREADY_CLOSED", "Event ini sudah ditutup. Sertifikat diterbitkan otomatis untuk peserta yang hadir.")
		return
	case errors.Is(err, ErrNotPublished):
		httpx.Problem(w, r, http.StatusConflict, "EVENT_NOT_PUBLISHED", "Hanya event yang sudah dipublikasikan yang bisa ditutup.")
		return
	case errors.Is(err, ErrNotStarted):
		httpx.Problem(w, r, http.StatusConflict, "EVENT_NOT_STARTED", "Event belum dimulai sehingga belum dapat ditutup.")
		return
	case errors.Is(err, ErrEarlyCloseUnconfirmed):
		detail := "Event belum selesai. Menutup sekarang langsung mencabut semua perangkat gerbang dan sertifikat hanya terbit untuk peserta yang sudah hadir."
		var ee *EarlyCloseError
		if errors.As(err, &ee) {
			detail = earlyCloseDetail(ee.EndsAt)
		}
		httpx.Problem(w, r, http.StatusConflict, "EARLY_CLOSE_CONFIRMATION_REQUIRED", detail+" Konfirmasi penutupan lebih awal diperlukan.")
		return
	case err != nil:
		h.internalError(w, r, "close", err)
		return
	}
	ci, err := LoadCloseInfo(r.Context(), h.d.DB.Pool, orgID, eventID, nowOf(h.d))
	if err != nil {
		h.internalError(w, r, "close info", err)
		return
	}
	httpx.JSON(w, http.StatusOK, ci)
}

type previewRequest struct {
	RecipientName *string     `json:"recipient_name"`
	Title         *string     `json:"title"`
	Signatories   []Signatory `json:"signatories"`
}

// preview membuat PDF pratinjau: watermark PRATINJAU, tanpa baris DB, tanpa counter.
func (h *handler) preview(w http.ResponseWriter, r *http.Request) {
	orgID, _ := pathUUID(r, authn.OrgParam)
	eventID, ok := pathUUID(r, "eventId")
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	var req previewRequest
	if err := httpx.Decode(r, &req); err != nil && !errors.Is(err, io.EOF) {
		var de *httpx.DecodeError
		if errors.As(err, &de) {
			httpx.Problem(w, r, de.Status, de.Code, de.Detail)
		} else {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_JSON", "Format data tidak valid.")
		}
		return
	}
	var (
		title, venue, orgCode, orgName string
		certTitle                      *string
		sigRaw                         string
		startsAt                       time.Time
	)
	err := h.d.DB.Pool.QueryRow(r.Context(), `SELECT e.title, e.venue, e.starts_at, e.cert_title,
		e.cert_signatories::text, o.short_code, o.name
		FROM events e JOIN organizations o ON o.id = e.org_id
		WHERE e.id = $1::uuid AND e.org_id = $2::uuid`, eventID.String(), orgID.String()).
		Scan(&title, &venue, &startsAt, &certTitle, &sigRaw, &orgCode, &orgName)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	if err != nil {
		h.internalError(w, r, "preview", err)
		return
	}
	name := "Nama Peserta Contoh"
	if req.RecipientName != nil && strings.TrimSpace(*req.RecipientName) != "" {
		name = *req.RecipientName
		if n := len([]rune(strings.TrimSpace(name))); n < 3 || n > 80 {
			httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_NAME", "Nama harus 3 sampai 80 karakter.")
			return
		}
	}
	ct := ""
	if certTitle != nil {
		ct = *certTitle
	}
	if req.Title != nil {
		ct = *req.Title
	}
	sigs := parseSignatories([]byte(sigRaw))
	if req.Signatories != nil {
		if len(req.Signatories) > 2 {
			httpx.Problem(w, r, http.StatusUnprocessableEntity, "TOO_MANY_SIGNATORIES", "Maksimal 2 penandatangan.")
			return
		}
		sigs = req.Signatories
	}
	now := nowOf(h.d)
	pdf, err := Render(Data{
		Title: ct, RecipientName: name, EventTitle: title, OrgName: orgName, EventDate: startsAt, Venue: venue,
		Serial: FormatSerial(0, orgCode, now), VerifyURL: VerifyURL(h.d, strings.Repeat("0", VerifyCodeLen)),
		Signatories: sigs, Watermark: WatermarkPreview, IssuedAt: now,
	})
	if err != nil {
		h.internalError(w, r, "preview render", err)
		return
	}
	writePDF(w, pdf, "pratinjau-sertifikat.pdf", true)
}

func writePDF(w http.ResponseWriter, pdf []byte, filename string, inline bool) {
	disp := "attachment"
	if inline {
		disp = "inline"
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="%s"`, disp, filename))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
}

var reasonCodeRe = regexp.MustCompile(`^[a-z][a-z_]{2,39}$`)

type reissueRequest struct {
	ReasonCode string `json:"reason_code"`
	// RecipientName opsional: koreksi nama (dinormalkan seperti nama sertifikat
	// peserta) yang disimpan ke registrations.certificate_name dan certificates.recipient_name.
	RecipientName *string `json:"recipient_name"`
}

// ReissueOptions adalah masukan Reissue.
type ReissueOptions struct {
	ReasonCode string
	// RecipientName nil = nama tidak diubah; selain itu sudah dinormalkan
	// (registration.NormalizeCertificateName).
	RecipientName *string
}

func (h *handler) reissue(w http.ResponseWriter, r *http.Request) {
	p, _ := authn.PrincipalFrom(r.Context())
	orgID, _ := pathUUID(r, authn.OrgParam)
	certID, ok := pathUUID(r, "certificateID")
	if !ok || p == nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Sertifikat tidak ditemukan.")
		return
	}
	var req reissueRequest
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	if !reasonCodeRe.MatchString(req.ReasonCode) {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "REASON_REQUIRED", "Pilih alasan penerbitan ulang (reason_code).")
		return
	}
	opts := ReissueOptions{ReasonCode: req.ReasonCode}
	if req.RecipientName != nil {
		name, ok := registration.NormalizeCertificateName(*req.RecipientName)
		if !ok {
			httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_CERTIFICATE_NAME",
				"Nama di sertifikat harus 3 sampai 80 karakter tanpa karakter khusus.")
			return
		}
		opts.RecipientName = &name
	}
	version, err := Reissue(r.Context(), h.d, orgID, certID, p.UserID, opts)
	switch {
	case errors.Is(err, errCertNotFound):
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Sertifikat tidak ditemukan.")
		return
	case errors.Is(err, errCertErased):
		httpx.Problem(w, r, http.StatusConflict, "CERTIFICATE_UNAVAILABLE", "Sertifikat ini tidak tersedia lagi karena data peserta sudah dihapus.")
		return
	case err != nil:
		h.internalError(w, r, "reissue", err)
		return
	}
	// certificate_id dan version dipertahankan untuk klien lama (skrip e2e).
	out := map[string]any{"certificate_id": certID.String(), "version": version}
	if c, err := loadEventCertificate(r.Context(), h.d.DB.Pool, orgID, certID); err == nil {
		out["certificate"] = c
	} else {
		logOf(h.d).Warn("certificate: muat ulang setelah reissue gagal", slog.String("certificate_id", certID.String()),
			slog.String("error", err.Error()))
	}
	httpx.JSON(w, http.StatusOK, out)
}

var (
	errCertNotFound = errors.New("certificate: tidak ditemukan")
	errCertErased   = errors.New("certificate: data dihapus")
)

// Reissue menerbitkan ulang PDF (nomor seri dan verify_code tetap) sebagai
// versi baru; bytea versi lama dikosongkan. Bila opts.RecipientName diisi,
// registrations.certificate_name dan certificates.recipient_name diperbarui
// dalam tx yang sama. Urutan kunci registrations → certificates (sama dengan Issue).
func Reissue(ctx context.Context, d deps.Deps, orgID, certID, actorID uuid.UUID, opts ReissueOptions) (int, error) {
	var newVersion int
	err := d.DB.InTx(ctx, func(tx *db.Tx) error {
		var regID, serial, code string
		var printed *string
		var cur int
		var erased bool
		if err := tx.QueryRow(ctx, `SELECT registration_id::text FROM certificates WHERE id = $1::uuid AND org_id = $2::uuid`,
			certID.String(), orgID.String()).Scan(&regID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errCertNotFound
			}
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT id FROM registrations WHERE id = $1::uuid FOR UPDATE`, regID); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT serial, verify_code, current_version, erased_at IS NOT NULL, recipient_name
			FROM certificates WHERE id = $1::uuid AND org_id = $2::uuid FOR UPDATE`, certID.String(), orgID.String()).
			Scan(&serial, &code, &cur, &erased, &printed)
		if errors.Is(err, pgx.ErrNoRows) {
			return errCertNotFound
		}
		if err != nil {
			return err
		}
		if erased {
			return errCertErased
		}
		x, err := scanIssueRow(tx.QueryRow(ctx, issueSelect, regID))
		if err != nil {
			return err
		}
		if x.Erased {
			return errCertErased
		}
		if opts.RecipientName != nil {
			if _, err := tx.Exec(ctx, `UPDATE registrations SET certificate_name = $2, updated_at = now() WHERE id = $1::uuid`,
				regID, *opts.RecipientName); err != nil {
				return err
			}
			x.CertName = opts.RecipientName
		}
		now := nowOf(d)
		name := x.recipientName()
		nameChanged := printed == nil || *printed != name
		pdf, err := Render(Data{
			Title: x.title(), RecipientName: name, EventTitle: x.EventTitle, OrgName: x.OrgName,
			EventDate: x.StartsAt, Venue: x.Venue, Serial: serial, VerifyURL: VerifyURL(d, code),
			Signatories: parseSignatories(x.Signatories), Watermark: specimenWatermark(), IssuedAt: now,
		})
		if err != nil {
			return err
		}
		newVersion = cur + 1
		if _, err := tx.Exec(ctx, `UPDATE certificate_files SET pdf = NULL WHERE certificate_id = $1::uuid AND version < $2`,
			certID.String(), newVersion); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO certificate_files (certificate_id, version, pdf, sha256, size_bytes, reason_code, created_by)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::uuid)`, certID.String(), newVersion, pdf, sha256Hex(pdf), len(pdf),
			opts.ReasonCode, actorID.String()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE certificates SET current_version = $2, recipient_name = $3, updated_at = now()
			WHERE id = $1::uuid`, certID.String(), newVersion, name); err != nil {
			return err
		}
		// Audit tanpa nilai nama (PII): hanya penanda nama berubah.
		tx.Audit(audit.Entry{
			ActorType: "user", ActorID: actorID.String(), SourceSystem: "panel",
			Action: "certificate.reissued", EntityType: "certificate", EntityID: certID.String(),
			SubjectUserID: uuidPtr(x.UserID), OrgID: &orgID, EventID: uuidPtr(x.EventID),
			Details: map[string]any{"reason_code": opts.ReasonCode, "version": newVersion, "name_changed": nameChanged},
		})
		return tx.Emit(outbox.Event{Type: outbox.CertificateReissued, AggregateType: "certificate",
			AggregateID: certID.String(), CorrelationID: regID, Payload: map[string]any{"certificate_id": certID.String()}})
	})
	return newVersion, err
}

type myCertificate struct {
	ID          string     `json:"id"`
	Serial      string     `json:"serial"`
	VerifyCode  string     `json:"verify_code"`
	VerifyURL   string     `json:"verify_url"`
	Status      string     `json:"status"`
	Version     int        `json:"version"`
	IssuedAt    time.Time  `json:"issued_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
	EventID     string     `json:"event_id"`
	EventTitle  string     `json:"event_title"`
	EventStarts time.Time  `json:"event_starts_at"`
	OrgName     string     `json:"org_name"`
	PDFURL      string     `json:"pdf_url"`

	// Bidang skema Certificate (OpenAPI, dipakai web).
	RegistrationID string       `json:"registration_id"`
	RecipientName  string       `json:"recipient_name"`
	CurrentVersion int          `json:"current_version"`
	Event          certEventRef `json:"event"`
}

// certEventRef (skema EventRef).
type certEventRef struct {
	ID       string    `json:"id"`
	Slug     string    `json:"slug"`
	Title    string    `json:"title"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	OrgName  string    `json:"org_name"`
	Status   string    `json:"status"`
}

func (h *handler) mine(w http.ResponseWriter, r *http.Request) {
	p, ok := authn.PrincipalFrom(r.Context())
	if !ok {
		httpx.Problem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Silakan masuk terlebih dahulu.")
		return
	}
	rows, err := h.d.DB.Pool.Query(r.Context(), `SELECT c.id::text, c.serial, c.verify_code, c.current_version,
		c.issued_at, c.revoked_at, e.id::text, e.title, e.starts_at, o.name,
		c.registration_id::text, COALESCE(c.recipient_name, ''), COALESCE(e.slug::text, e.id::text), e.ends_at, e.status
		FROM certificates c JOIN events e ON e.id = c.event_id JOIN organizations o ON o.id = c.org_id
		WHERE c.user_id = $1::uuid AND c.erased_at IS NULL ORDER BY c.issued_at DESC LIMIT 200`, p.UserID.String())
	if err != nil {
		h.internalError(w, r, "mine", err)
		return
	}
	defer rows.Close()
	items := []myCertificate{}
	for rows.Next() {
		var c myCertificate
		if err := rows.Scan(&c.ID, &c.Serial, &c.VerifyCode, &c.Version, &c.IssuedAt, &c.RevokedAt,
			&c.EventID, &c.EventTitle, &c.EventStarts, &c.OrgName,
			&c.RegistrationID, &c.RecipientName, &c.Event.Slug, &c.Event.EndsAt, &c.Event.Status); err != nil {
			h.internalError(w, r, "mine scan", err)
			return
		}
		c.CurrentVersion = c.Version
		c.Event.ID, c.Event.Title, c.Event.StartsAt, c.Event.OrgName = c.EventID, c.EventTitle, c.EventStarts.UTC(), c.OrgName
		c.Event.EndsAt = c.Event.EndsAt.UTC()
		c.Status = "valid"
		if c.RevokedAt != nil {
			c.Status = "revoked"
		}
		c.VerifyURL = VerifyURL(h.d, c.VerifyCode)
		c.PDFURL = httpx.Prefix + "/certificates/" + c.ID + "/pdf"
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		h.internalError(w, r, "mine rows", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

// pdf mengunduh PDF versi terbaru: pemilik, anggota org penerbit, atau admin (diaudit).
func (h *handler) pdf(w http.ResponseWriter, r *http.Request) {
	p, ok := authn.PrincipalFrom(r.Context())
	certID, okID := pathUUID(r, "certificateID")
	if !ok || !okID {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Sertifikat tidak ditemukan.")
		return
	}
	var (
		userID, orgID, eventID, serial string
		erased, member                 bool
		pdf                            []byte
	)
	err := h.d.DB.Pool.QueryRow(r.Context(), `SELECT c.user_id::text, c.org_id::text, c.event_id::text, c.serial,
		c.erased_at IS NOT NULL, f.pdf,
		EXISTS (SELECT 1 FROM org_members m WHERE m.org_id = c.org_id AND m.user_id = $2::uuid)
		FROM certificates c
		LEFT JOIN certificate_files f ON f.certificate_id = c.id AND f.version = c.current_version
		WHERE c.id = $1::uuid`, certID.String(), p.UserID.String()).
		Scan(&userID, &orgID, &eventID, &serial, &erased, &pdf, &member)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Sertifikat tidak ditemukan.")
		return
	}
	if err != nil {
		h.internalError(w, r, "pdf", err)
		return
	}
	owner := userID == p.UserID.String()
	if !owner && !member && !p.IsAdmin {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Sertifikat tidak ditemukan.")
		return
	}
	if erased || len(pdf) == 0 {
		httpx.Problem(w, r, http.StatusGone, "CERTIFICATE_UNAVAILABLE", "Berkas sertifikat ini tidak tersedia lagi.")
		return
	}
	if !owner && !member {
		// Akses admin lintas org diaudit (tx terpisah).
		if err := h.d.DB.WriteAuditStandalone(r.Context(), audit.Entry{
			ActorType: "admin", ActorID: p.UserID.String(), SourceSystem: "core",
			Action: "certificate.admin_download", EntityType: "certificate", EntityID: certID.String(),
			SubjectUserID: uuidPtr(userID), OrgID: uuidPtr(orgID), EventID: uuidPtr(eventID),
		}); err != nil {
			h.internalError(w, r, "audit admin download", err)
			return
		}
	}
	writePDF(w, pdf, "sertifikat-"+strings.NewReplacer("/", "-").Replace(serial)+".pdf", false)
}

type verifyResponse struct {
	Status string  `json:"status"` // valid | revoked | unavailable
	Name   *string `json:"name"`
	Event  string  `json:"event"`
	Date   string  `json:"date"` // tanggal event (WIB), YYYY-MM-DD

	// Bidang skema CertificateVerification (OpenAPI, dipakai web); isi sama.
	RecipientName *string `json:"recipient_name"`
	EventTitle    string  `json:"event_title"`
	EventDate     string  `json:"event_date"`
}

// contract mengisi bidang kontrak dari bidang lama.
func (v verifyResponse) contract() verifyResponse {
	v.RecipientName, v.EventTitle, v.EventDate = v.Name, v.Event, v.Date
	return v
}

// verify adalah verifikasi publik: hanya nama, event, tanggal, dan status.
func (h *handler) verify(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	code, ok := NormalizeVerifyCode(chi.URLParam(r, "code"))
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Sertifikat dengan kode ini tidak ditemukan.")
		return
	}
	var (
		name     *string
		revoked  bool
		erased   bool
		title    string
		startsAt time.Time
	)
	err := h.d.DB.Pool.QueryRow(r.Context(), `SELECT c.recipient_name, c.revoked_at IS NOT NULL, c.erased_at IS NOT NULL,
		e.title, e.starts_at FROM certificates c JOIN events e ON e.id = c.event_id WHERE c.verify_code = $1`, code).
		Scan(&name, &revoked, &erased, &title, &startsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Sertifikat dengan kode ini tidak ditemukan.")
		return
	}
	if err != nil {
		h.internalError(w, r, "verify", err)
		return
	}
	resp := verifyResponse{Status: "valid", Name: name, Event: title, Date: startsAt.In(wib()).Format("2006-01-02")}
	switch {
	case erased || name == nil:
		resp.Status, resp.Name = "unavailable", nil
	case revoked:
		resp.Status = "revoked"
	}
	httpx.JSON(w, http.StatusOK, resp.contract())
}

func wib() *time.Location { return idfmt.WIB }
