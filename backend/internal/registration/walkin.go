package registration

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/go-chi/httprate"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/auth"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/events/seats"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/payment"
	"github.com/daaandiii/eventbemhim/backend/internal/registration/regview"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Pendaftaran di tempat (walk-in, BL-47): panitia mendaftarkan peserta yang
// datang langsung, termasuk yang tidak punya kuota data atau akun. Akun dicari
// lewat email; bila belum ada, dibuat akun tamu (created_via walkin, tanpa sandi, belum terverifikasi) yang bisa
// diklaim peserta kemudian lewat "Lupa kata sandi" dengan email yang sama (OTP
// membuktikan kepemilikan email dan sekaligus memverifikasinya). Event berbayar
// wajib disertai pembayaran manual (tunai/transfer) yang dicatat lewat
// payment.ConfirmManual, jalur konfirmasi yang sama dengan PAID Tripay.
// Jendela daftar online diabaikan (meja registrasi buka sampai event selesai),
// tetapi status terbit, kuota, dan syarat event tetap berlaku.
//
// Akun terverifikasi milik peserta tidak bisa didaftarkan panitia hanya dengan
// mengetik email atau NPM: tidak ada bukti pemiliknya hadir dan menyetujui
// pemberitahuan privasi (UU PDP), dan nama lengkapnya akan terbuka lintas org.
// Akun seperti itu hanya dipakai untuk mengonfirmasi pendaftaran yang sudah
// dibuat peserta sendiri di event ini (pembayaran tunai/transfer di meja);
// selain itu peserta diminta mendaftar sendiri lewat aplikasi. Pencarian NPM
// juga hanya menemukan peserta yang sudah punya pendaftaran aktif di event ini,
// sehingga tidak bisa dipakai menelusuri keberadaan NPM.

// Batas laju pendaftaran di tempat per panitia (mengurangi penelusuran akun).
const (
	WalkinRateLimit  = 60
	WalkinRateWindow = time.Minute
)

// Jenis akun hasil pencarian walk-in (WalkinResult.account).
const (
	WalkinAccountExisting      = "existing"       // akun terverifikasi (hanya untuk pendaftaran aktif peserta sendiri)
	WalkinAccountGuestCreated  = "guest_created"  // akun tamu baru
	WalkinAccountGuestExisting = "guest_existing" // akun tamu dari pendaftaran di tempat sebelumnya
)

// RegisterWalkins mendaftarkan POST /orgs/{orgID}/events/{eventId}/walkins
// (dirangkai terpisah dari Register di app.Routes).
func RegisterWalkins(r *httpx.Registrar, d deps.Deps) {
	wh := &walkinHandler{h: newHandler(d), limiter: httprate.NewRateLimiter(WalkinRateLimit, WalkinRateWindow,
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			httpx.Problem(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak pendaftaran di tempat dalam satu menit. Silakan coba lagi sebentar lagi.")
		}))}
	r.HandleOrg(http.MethodPost, "/orgs/{orgID}/events/{eventId}/walkins", httpx.OrgRole(httpx.RoleKetua, httpx.RoleBendahara, httpx.RoleGerbang), wh.create)
}

type walkinHandler struct {
	h       *handler
	limiter *httprate.RateLimiter
}

// walkinReq (skema WalkinCreate).
type walkinReq struct {
	Email                *string                `json:"email"`
	NPM                  *string                `json:"npm"`
	FullName             *string                `json:"full_name"`
	CertificateName      *string                `json:"certificate_name"`
	AdultConfirmed       bool                   `json:"adult_confirmed"`
	PrivacyNoticeVersion string                 `json:"privacy_notice_version"`
	TermsVersion         *string                `json:"terms_version"`
	Payment              *payment.ManualPayment `json:"payment"`
}

// walkinInput adalah isian yang sudah dinormalkan.
type walkinInput struct {
	Email, NPM, FullName string
	CertificateName      *string
	AdultConfirmed       bool
	NoticeVersion        string
	TermsVersion         string
	Payment              *payment.ManualPayment
}

func walkinOpt(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

// normalizeWalkin memvalidasi isian di luar transaksi. Galat berupa *problemError.
func normalizeWalkin(req walkinReq) (walkinInput, error) {
	in := walkinInput{AdultConfirmed: req.AdultConfirmed, NoticeVersion: strings.TrimSpace(req.PrivacyNoticeVersion)}
	if in.NoticeVersion == "" {
		return in, problem(http.StatusUnprocessableEntity, "CONSENT_REQUIRED", "Peserta wajib menyetujui pemberitahuan privasi sebelum didaftarkan.")
	}
	if v := walkinOpt(req.Email); v != "" {
		e, ok := auth.NormalizeEmail(v)
		if !ok {
			return in, problem(http.StatusUnprocessableEntity, "INVALID_EMAIL", "Format email peserta tidak valid.")
		}
		in.Email = e
	}
	if v := walkinOpt(req.NPM); v != "" {
		if !npmRe.MatchString(v) {
			return in, problem(http.StatusUnprocessableEntity, "INVALID_NPM", "NPM tidak valid.")
		}
		in.NPM = v
	}
	if in.Email == "" && in.NPM == "" {
		return in, problem(http.StatusUnprocessableEntity, "IDENTITY_REQUIRED", "Isi email atau NPM peserta.")
	}
	if v := walkinOpt(req.FullName); v != "" {
		n, ok := auth.CleanName(v)
		if !ok {
			return in, problem(http.StatusUnprocessableEntity, "INVALID_NAME", "Nama lengkap harus 2 sampai 120 karakter.")
		}
		in.FullName = n
	}
	if v := walkinOpt(req.CertificateName); v != "" {
		n, ok := NormalizeCertificateName(v)
		if !ok {
			return in, problem(http.StatusUnprocessableEntity, "INVALID_CERTIFICATE_NAME", "Nama di sertifikat harus 3 sampai 80 karakter tanpa karakter khusus.")
		}
		in.CertificateName = &n
	}
	tv, ok := payment.NormalizeTermsVersion(walkinOpt(req.TermsVersion))
	if !ok {
		return in, problem(http.StatusUnprocessableEntity, "INVALID_TERMS_VERSION", "Versi syarat dan ketentuan tidak valid.")
	}
	in.TermsVersion = tv
	if req.Payment != nil {
		m, err := req.Payment.Normalize()
		if err != nil {
			return in, err
		}
		in.Payment = &m
	}
	return in, nil
}

// walkinAccount adalah akun peserta yang sudah dikunci (FOR UPDATE).
type walkinAccount struct {
	ID       string
	FullName string
	Email    string
	NPM      *string
	Adult    bool
	Kind     string
}

const walkinUserCols = `id::text, full_name, email::text, npm, adult_confirmed_at IS NOT NULL,
	email_verified_at IS NOT NULL, created_via, erased_at IS NOT NULL`

// lockWalkinUser membaca dan mengunci (FOR UPDATE) satu akun yang cocok dengan
// kondisi where (nil bila tidak ada), lalu menolak akun yang tidak boleh dipakai.
func lockWalkinUser(ctx context.Context, tx *db.Tx, where string, arg any) (*walkinAccount, error) {
	var a walkinAccount
	var verified, erased bool
	var via string
	err := tx.QueryRow(ctx, `SELECT `+walkinUserCols+` FROM users WHERE `+where+` FOR UPDATE`, arg).
		Scan(&a.ID, &a.FullName, &a.Email, &a.NPM, &a.Adult, &verified, &via, &erased)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	switch {
	case erased:
		return nil, problem(http.StatusConflict, "ACCOUNT_UNAVAILABLE", "Akun dengan email ini tidak dapat dipakai. Gunakan email lain.")
	case verified:
		a.Kind = WalkinAccountExisting
	case via == "walkin":
		a.Kind = WalkinAccountGuestExisting
	default:
		// Akun daftar mandiri yang belum diverifikasi: tidak dipakai (pemiliknya belum
		// terbukti dan pembersih akun belum terverifikasi akan menghapusnya).
		return nil, problem(http.StatusConflict, "ACCOUNT_UNVERIFIED",
			"Email ini sudah terdaftar tetapi belum diverifikasi. Minta peserta memasukkan kode verifikasi yang dikirim ke emailnya, atau gunakan email lain.")
	}
	return &a, nil
}

// errWalkinNPMNotFound sama untuk NPM yang tidak ada dan NPM tanpa pendaftaran
// aktif di event ini (tanpa oracle keberadaan akun).
func errWalkinNPMNotFound() error {
	return problem(http.StatusUnprocessableEntity, "ACCOUNT_NOT_FOUND",
		"Tidak ada pendaftaran aktif dengan NPM ini di event ini. Isi email peserta untuk membuat akun tamu.")
}

// errWalkinSelfService: akun terverifikasi tanpa pendaftaran aktif di event ini.
// Tidak menyertakan nama atau data akun.
func errWalkinSelfService() error {
	return problem(http.StatusConflict, "ACCOUNT_SELF_SERVICE",
		"Email ini sudah terdaftar sebagai akun peserta. Minta peserta mendaftar sendiri lewat aplikasi, lalu catat pembayarannya di sini bila event berbayar.")
}

// resolveWalkinAccount mencari akun lewat email (atau NPM bila email kosong)
// lalu menguncinya; membuat akun tamu bila email belum terdaftar. Pencarian NPM
// hanya menemukan akun dengan pendaftaran aktif di event ini. Urutan kunci:
// users lebih dulu, sebelum registrasi dan event (sama dengan pendaftaran mandiri).
func resolveWalkinAccount(ctx context.Context, tx *db.Tx, in walkinInput, eventID, actorID, actorType string) (*walkinAccount, error) {
	if in.Email == "" {
		var ids []string
		rows, err := tx.Query(ctx, `SELECT u.id::text FROM users u WHERE u.npm = $1 AND u.erased_at IS NULL
			AND (u.email_verified_at IS NOT NULL OR u.created_via = 'walkin')
			AND EXISTS (SELECT 1 FROM registrations r WHERE r.user_id = u.id AND r.event_id = $2::uuid
				AND r.status IN ('pending_payment', 'confirmed'))
			ORDER BY u.created_at LIMIT 2`, in.NPM, eventID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		switch len(ids) {
		case 0:
			return nil, errWalkinNPMNotFound()
		case 1:
			a, err := lockWalkinUser(ctx, tx, "id = $1::uuid", ids[0])
			if err == nil && a == nil {
				return nil, problem(http.StatusConflict, "ACCOUNT_CHANGED", "Data akun berubah saat diproses. Silakan coba lagi.")
			}
			return a, err
		default:
			return nil, problem(http.StatusConflict, "NPM_AMBIGUOUS", "Ada lebih dari satu pendaftaran dengan NPM ini di event ini. Gunakan email peserta.")
		}
	}
	a, err := lockWalkinUser(ctx, tx, "email = $1", in.Email)
	if err != nil || a != nil {
		return a, err
	}
	if in.FullName == "" {
		return nil, problem(http.StatusUnprocessableEntity, "FULL_NAME_REQUIRED", "Email ini belum punya akun. Isi nama lengkap peserta untuk membuat akun tamu.")
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO users (email, full_name, npm, created_via, adult_confirmed_at)
		VALUES ($1, $2, NULLIF($3, ''), 'walkin', CASE WHEN $4 THEN now() END)
		ON CONFLICT (email) DO NOTHING RETURNING id::text`, in.Email, in.FullName, in.NPM, in.AdultConfirmed).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// Balapan: akun dibuat transaksi lain (mis. dua panitia sekaligus).
		a, err := lockWalkinUser(ctx, tx, "email = $1", in.Email)
		if err == nil && a == nil {
			return nil, problem(http.StatusConflict, "ACCOUNT_CHANGED", "Data akun berubah saat diproses. Silakan coba lagi.")
		}
		return a, err
	}
	if err != nil {
		return nil, err
	}
	uid := uuid.MustParse(id)
	tx.Audit(audit.Entry{ActorType: actorType, ActorID: actorID, SourceSystem: "panel", Action: "auth.register",
		EntityType: "user", EntityID: id, SubjectUserID: &uid, Details: map[string]any{"created_via": "walkin"}})
	var npm *string
	if in.NPM != "" {
		v := in.NPM
		npm = &v
	}
	return &walkinAccount{ID: id, FullName: in.FullName, Email: in.Email, NPM: npm, Adult: in.AdultConfirmed,
		Kind: WalkinAccountGuestCreated}, nil
}

// WalkinResult (skema WalkinResult).
type WalkinResult struct {
	Account         string                `json:"account"`
	UserID          string                `json:"user_id"`
	ParticipantName string                `json:"participant_name"`
	EmailMasked     string                `json:"email_masked"`
	RegistrationID  string                `json:"registration_id"`
	Payment         *payment.ManualResult `json:"payment"`
	Registration    *regview.Registration `json:"registration"`
	Warning         string                `json:"warning,omitempty"`
}

// create: POST /orgs/{orgID}/events/{eventId}/walkins. 201 = registrasi baru
// confirmed; 200 = registrasi pending_payment peserta yang sudah ada
// dikonfirmasi lewat pembayaran manual.
func (wh *walkinHandler) create(w http.ResponseWriter, r *http.Request) {
	h := wh.h
	p, actorType := principal(r)
	orgID, ok1 := orgParam(r)
	eventID, ok2 := pathUUID(r, "eventId")
	if p == nil || !ok1 || !ok2 {
		notFound(w, r, "Event")
		return
	}
	if wh.limiter != nil && wh.limiter.RespondOnLimit(w, r, "walkin:"+p.UserID.String()) {
		return
	}
	var req walkinReq
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	in, err := normalizeWalkin(req)
	if err != nil {
		wh.writeErr(w, r, err)
		return
	}
	now := h.now()
	actor := payment.PanelActor(p.UserID.String(), p.IsAdmin)
	regID := uuid.NewV7()
	ctx := reqctx.WithCorrelationID(r.Context(), regID.String())
	var res WalkinResult
	existing := false
	err = h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		res, existing = WalkinResult{}, false
		var evOrg, evStatus string
		err := tx.QueryRow(ctx, `SELECT org_id::text, status FROM events WHERE id = $1::uuid`, eventID.String()).Scan(&evOrg, &evStatus)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (evOrg != orgID.String() || evStatus == "draft")) {
			return problem(http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		}
		if err != nil {
			return err
		}
		// Versi pemberitahuan privasi dicek lebih dulu: layar panitia yang usang
		// ditolak sebelum akun tamu dibuat atau registrasi disentuh.
		var latest string
		err = tx.QueryRow(ctx, `SELECT version FROM privacy_notices WHERE effective_at <= now()
			ORDER BY effective_at DESC, created_at DESC LIMIT 1`).Scan(&latest)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(http.StatusUnprocessableEntity, "NOTICE_VERSION_UNKNOWN", "Pemberitahuan privasi belum tersedia. Silakan coba lagi nanti.")
		}
		if err != nil {
			return err
		}
		if latest != in.NoticeVersion {
			return problem(http.StatusUnprocessableEntity, "NOTICE_OUTDATED", "Pemberitahuan privasi telah diperbarui. Muat ulang halaman lalu tunjukkan versi terbaru kepada peserta.")
		}
		acct, err := resolveWalkinAccount(ctx, tx, in, eventID.String(), p.UserID.String(), actorType)
		if err != nil {
			return err
		}
		uid := uuid.MustParse(acct.ID)

		// Registrasi aktif peserta di event ini (dikunci sebelum event: users -> registrations -> events).
		var activeID, activeStatus string
		err = tx.QueryRow(ctx, `SELECT id::text, status FROM registrations WHERE event_id = $1::uuid AND user_id = $2::uuid
			AND status IN ('pending_payment', 'confirmed') FOR UPDATE`, eventID.String(), acct.ID).Scan(&activeID, &activeStatus)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			// Tanpa pendaftaran aktif: akun terverifikasi tidak didaftarkan atas nama
			// pemiliknya, dan hasil pencarian NPM yang berubah sejak dicari ditolak.
			if in.Email == "" {
				return errWalkinNPMNotFound()
			}
			if acct.Kind == WalkinAccountExisting {
				return errWalkinSelfService()
			}
		case err != nil:
			return err
		}
		// Nama dan user_id hanya dikembalikan setelah akun lolos aturan di atas.
		res.Account, res.UserID, res.ParticipantName, res.EmailMasked = acct.Kind, acct.ID, acct.FullName, regview.MaskEmail(acct.Email)
		switch {
		case activeID == "":
			// Pendaftaran baru (akun tamu) di bawah ini.
		case activeStatus == "confirmed":
			return problem(http.StatusConflict, "ALREADY_REGISTERED", "Peserta ini sudah terdaftar dan terkonfirmasi di event ini.")
		case in.Payment == nil:
			return problem(http.StatusConflict, "REGISTRATION_PENDING", "Peserta sudah mendaftar dan menunggu pembayaran. Catat pembayaran manualnya untuk mengonfirmasi.")
		default:
			// Pendaftaran online yang belum dibayar: dikonfirmasi lewat pembayaran manual.
			existing = true
			res.RegistrationID = activeID
			if res.Payment, err = payment.ConfirmManual(ctx, tx, orgID.String(), activeID, *in.Payment, actor, now); err != nil {
				return err
			}
			if in.TermsVersion != "" {
				if _, err := payment.RecordTermsConsent(ctx, tx, acct.ID, orgID.String(), eventID.String(), activeID, in.TermsVersion, actor); err != nil {
					return err
				}
			}
			res.Warning = res.Payment.Warning
			return nil
		}

		ev, err := seats.Lock(ctx, tx, eventID)
		if err != nil {
			return mapSeatErr(err)
		}
		if err := seats.Check(ev, now, true); err != nil {
			if errors.Is(err, seats.ErrNotPublished) {
				return problem(http.StatusConflict, "EVENT_NOT_OPEN", "Event ini tidak sedang menerima pendaftaran.")
			}
			return mapSeatErr(err)
		}
		if !now.Before(ev.EndsAt) {
			return problem(http.StatusConflict, "EVENT_ENDED", "Event sudah selesai sehingga tidak bisa menerima pendaftaran di tempat.")
		}
		if !ev.AllowMinors && !acct.Adult && !in.AdultConfirmed {
			return problem(http.StatusUnprocessableEntity, "ADULT_CONFIRMATION_REQUIRED", "Konfirmasi bahwa peserta berusia minimal 18 tahun atau sudah menikah.")
		}
		if ev.RequiresNPM && in.NPM == "" && (acct.NPM == nil || *acct.NPM == "") {
			return problem(http.StatusUnprocessableEntity, "NPM_REQUIRED", "Event ini mewajibkan NPM.")
		}
		switch {
		case !ev.IsFree() && in.Payment == nil:
			return problem(http.StatusUnprocessableEntity, "PAYMENT_REQUIRED", "Event berbayar: catat pembayaran tunai atau transfer peserta.")
		case ev.IsFree() && in.Payment != nil:
			return problem(http.StatusUnprocessableEntity, "PAYMENT_NOT_ALLOWED", "Event ini gratis, tidak perlu mencatat pembayaran.")
		}
		// Profil hanya dilengkapi (tidak menimpa): NPM kosong diisi, konfirmasi usia dicatat.
		if _, err := tx.Exec(ctx, `UPDATE users SET npm = COALESCE(NULLIF(npm, ''), NULLIF($2, '')),
				adult_confirmed_at = CASE WHEN $3 THEN COALESCE(adult_confirmed_at, now()) ELSE adult_confirmed_at END,
				updated_at = now()
			WHERE id = $1::uuid`, acct.ID, in.NPM, in.AdultConfirmed); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version, event_id)
			VALUES ($1::uuid, 'privacy_notice', true, $2, $3::uuid)`, acct.ID, latest, eventID.String()); err != nil {
			return err
		}
		oid, eid := ev.OrgID, eventID
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "panel", Action: "consent.granted",
			EntityType: "consent", EntityID: "privacy_notice", SubjectUserID: &uid, OrgID: &oid, EventID: &eid,
			Details: map[string]any{"purpose": "privacy_notice", "notice_version": latest, "via": "walkin"}})
		certName := in.CertificateName
		if certName == nil {
			if n, ok := NormalizeCertificateName(acct.FullName); ok {
				certName = &n
			}
		}
		status := "confirmed"
		var hold, confirmedAt *time.Time
		if ev.IsFree() {
			confirmedAt = &now
		} else {
			// Dikonfirmasi pembayaran manual di bawah ini, di tx yang sama.
			status = "pending_payment"
			hu := now.Add(HoldDuration)
			hold = &hu
		}
		if _, err := tx.Exec(ctx, `INSERT INTO registrations
			(id, event_id, org_id, user_id, status, hold_until, amount_idr, certificate_name, confirmed_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9)`,
			regID.String(), eventID.String(), ev.OrgID.String(), acct.ID, status, hold, ev.PriceIDR, certName, confirmedAt); err != nil {
			return err
		}
		res.RegistrationID = regID.String()
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "panel", Action: "registration.created",
			EntityType: "registration", EntityID: regID.String(), SubjectUserID: &uid, OrgID: &oid, EventID: &eid,
			Details: map[string]any{"status": status, "amount_idr": ev.PriceIDR, "free": ev.IsFree(), "via": "walkin", "account": acct.Kind}})
		if ev.IsFree() {
			if err := tx.Emit(outbox.Event{Type: outbox.TicketRequested, AggregateType: "registration", AggregateID: regID.String(),
				CorrelationID: regID.String(), Payload: map[string]any{"registration_id": regID.String()}}); err != nil {
				return err
			}
			tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "panel", Action: "registration.confirmed",
				EntityType: "registration", EntityID: regID.String(), SubjectUserID: &uid, OrgID: &oid, EventID: &eid,
				Details: map[string]any{"reason": "free_event", "via": "walkin"}})
		} else if res.Payment, err = payment.ConfirmManual(ctx, tx, orgID.String(), regID.String(), *in.Payment, actor, now); err != nil {
			return err
		}
		if in.TermsVersion != "" {
			if _, err := payment.RecordTermsConsent(ctx, tx, acct.ID, orgID.String(), eventID.String(), regID.String(), in.TermsVersion, actor); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if isUnique(err) {
			// Balapan yang lolos kunci (indeks registrasi aktif): minta ulang.
			err = problem(http.StatusConflict, "ALREADY_REGISTERED", "Peserta ini baru saja terdaftar di event ini. Muat ulang daftar peserta.")
		}
		wh.writeErr(w, r, err)
		return
	}
	rid, _ := uuid.Parse(res.RegistrationID)
	if it, err := h.loadOne(r.Context(), regview.Filter{RegistrationID: &rid, OrgID: &orgID}); err != nil {
		h.internalError(w, r, "walkin reload", err)
		return
	} else if it != nil {
		res.Registration = &it.Registration
	}
	status := http.StatusCreated
	if existing {
		status = http.StatusOK
	}
	httpx.JSON(w, status, res)
}

// writeErr memetakan galat walk-in: *problemError, *payment.Error, lalu 500.
func (wh *walkinHandler) writeErr(w http.ResponseWriter, r *http.Request, err error) {
	var pe *payment.Error
	if errors.As(err, &pe) {
		httpx.Problem(w, r, pe.Status, pe.Code, pe.Detail)
		return
	}
	wh.h.writeErr(w, r, "walkin", err)
}
