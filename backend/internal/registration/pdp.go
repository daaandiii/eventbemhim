package registration

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/registration/regview"
)

// ReauthWindow adalah batas "login baru" untuk menghapus akun tanpa kata sandi.
const ReauthWindow = 5 * time.Minute

// erasedEmailLabel adalah label turunan kunci AUTH_CODE_KEY untuk email_enc.
// WAJIB sama dengan label konsumen di internal/notify (OpenErasedEmail); dulu
// berbeda ("eventbemhim/user-erased-email") sehingga user.erased masuk DLQ
// ("email_enc tidak bisa dibuka"). Dijaga TestErasedEmailContractWithNotify.
const erasedEmailLabel = "eventbemhim/erased-email"

func loadEraseKey(d deps.Deps) []byte {
	v := os.Getenv("AUTH_CODE_KEY")
	if v == "" {
		return nil
	}
	master, err := authn.ParseKey("AUTH_CODE_KEY", v)
	if err != nil {
		if d.Log != nil {
			d.Log.Warn("registration: AUTH_CODE_KEY tidak valid; email_enc user.erased dikosongkan")
		}
		return nil
	}
	return authn.DeriveKey(master, erasedEmailLabel)
}

// SealErasedEmail mengenkripsi email untuk payload user.erased (AES-GCM,
// kunci = DeriveKey(AUTH_CODE_KEY, "eventbemhim/erased-email"), AAD = user_id).
// Hasil base64url tanpa padding.
func SealErasedEmail(authCodeKey []byte, userID uuid.UUID, email string) (string, error) {
	sealed, err := authn.Seal(authn.DeriveKey(authCodeKey, erasedEmailLabel), []byte(email), []byte(userID.String()))
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// OpenErasedEmail kebalikan SealErasedEmail (dipakai worker notify untuk
// mengirim email pemberitahuan penghapusan). authCodeKey = AUTH_CODE_KEY mentah.
func OpenErasedEmail(authCodeKey []byte, userID uuid.UUID, enc string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	pt, err := authn.Open(authn.DeriveKey(authCodeKey, erasedEmailLabel), raw, []byte(userID.String()))
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// ExportUser (skema User).
type ExportUser struct {
	ID            string     `json:"id"`
	Email         string     `json:"email"`
	FullName      string     `json:"full_name"`
	NPM           *string    `json:"npm"`
	Role          string     `json:"role"`
	EmailVerified bool       `json:"email_verified"`
	HasPassword   bool       `json:"has_password"`
	GoogleLinked  bool       `json:"google_linked"`
	IsDemo        bool       `json:"is_demo"`
	CreatedAt     time.Time  `json:"created_at"`
	ErasedAt      *time.Time `json:"erased_at"`
}

// ExportConsent (skema Consent).
type ExportConsent struct {
	Purpose       string     `json:"purpose"`
	Status        string     `json:"status"`
	NoticeVersion string     `json:"notice_version"`
	GrantedAt     time.Time  `json:"granted_at"`
	WithdrawnAt   *time.Time `json:"withdrawn_at"`
}

// PersonalDataExport (skema PersonalDataExport).
type PersonalDataExport struct {
	GeneratedAt   time.Time              `json:"generated_at"`
	User          ExportUser             `json:"user"`
	Consents      []ExportConsent        `json:"consents"`
	Registrations []regview.Registration `json:"registrations"`
	Payments      []regview.Payment      `json:"payments"`
	Certificates  []regview.Certificate  `json:"certificates"`
	Activity      []ActivityItem         `json:"activity"`
}

// Galat hak subjek untuk pemanggil di luar paket (permintaan DSR admin, BL-80).
var (
	// ErrSubjectNotFound: tidak ada baris users untuk id itu (membungkus pgx.ErrNoRows).
	ErrSubjectNotFound = fmt.Errorf("registration: pengguna tidak ditemukan: %w", pgx.ErrNoRows)
	// ErrSubjectErased: akun sudah dihapus sebelumnya.
	ErrSubjectErased = errors.New("registration: akun sudah dihapus")
	// ErrSubjectPaymentActive: masih ada pembayaran CREATING/UNPAID yang belum diganti.
	ErrSubjectPaymentActive = errors.New("registration: masih ada pembayaran yang berjalan")
)

// EraseActor adalah pelaku penghapusan untuk audit user.erased.
type EraseActor struct {
	Type    string         // user | admin
	ID      string         // id pengguna pelaku
	Details map[string]any // tambahan detail audit tanpa PII (mis. dsr_id)
}

// Subjects menjalankan hak subjek atas nama pengguna (permintaan DSR yang
// ditangani admin) dengan logika yang sama persis dengan GET /me/export dan
// POST /me/erase; tidak ada salinan kedua dari aturan ekspor/penghapusan.
type Subjects struct{ h *handler }

// NewSubjects membuat Subjects dari dependensi bersama (kunci email_enc dari
// AUTH_CODE_KEY, sama dengan Register).
func NewSubjects(d deps.Deps) *Subjects { return &Subjects{h: newHandler(d)} }

// Export menyusun PersonalDataExport milik userID tanpa menulis audit;
// pemanggil wajib mencatat audit user.data_exported dengan pelaku sebenarnya.
func (s *Subjects) Export(ctx context.Context, userID uuid.UUID) (PersonalDataExport, error) {
	return s.h.buildExport(ctx, userID)
}

// EraseTx menganonimkan dan menghapus data userID di dalam tx milik pemanggil,
// lalu menulis audit dan outbox user.erased. Kunci yang diambil: users lalu
// registrations dan tickets; pemanggil tidak boleh mengunci tabel itu lebih dulu
// dalam urutan lain.
func (s *Subjects) EraseTx(ctx context.Context, tx *db.Tx, userID uuid.UUID, actor EraseActor) error {
	return s.h.eraseTx(ctx, tx, userID, actor)
}

// consentsFor menurunkan status per tujuan dari baris consents append-only.
func (h *handler) consentsFor(ctx context.Context, userID uuid.UUID) ([]ExportConsent, error) {
	rows, err := h.d.DB.Pool.Query(ctx, `SELECT purpose, granted, notice_version, created_at FROM consents
		WHERE user_id = $1::uuid ORDER BY created_at ASC, id ASC`, userID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byPurpose := map[string]*ExportConsent{}
	var order []string
	for rows.Next() {
		var purpose, ver string
		var granted bool
		var at time.Time
		if err := rows.Scan(&purpose, &granted, &ver, &at); err != nil {
			return nil, err
		}
		c, ok := byPurpose[purpose]
		if !ok {
			c = &ExportConsent{Purpose: purpose}
			byPurpose[purpose] = c
			order = append(order, purpose)
		}
		at = at.UTC()
		if granted {
			c.Status, c.NoticeVersion, c.GrantedAt, c.WithdrawnAt = "granted", ver, at, nil
		} else {
			c.Status = "withdrawn"
			c.WithdrawnAt = &at
			if c.NoticeVersion == "" {
				c.NoticeVersion, c.GrantedAt = ver, at
			}
		}
	}
	out := make([]ExportConsent, 0, len(order))
	for _, p := range order {
		out = append(out, *byPurpose[p])
	}
	return out, rows.Err()
}

// buildExport menyusun PersonalDataExport milik userID (tanpa audit). Dipakai
// GET /me/export dan Subjects.Export (admin DSR).
func (h *handler) buildExport(ctx context.Context, userID uuid.UUID) (PersonalDataExport, error) {
	out := PersonalDataExport{GeneratedAt: h.now().UTC(), Registrations: []regview.Registration{}, Payments: []regview.Payment{},
		Certificates: []regview.Certificate{}}
	u := &out.User
	err := h.d.DB.Pool.QueryRow(ctx, `SELECT u.id::text, u.email::text, u.full_name, u.npm, u.role, u.email_verified_at IS NOT NULL,
			u.password_hash IS NOT NULL, EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id AND i.provider = 'google'),
			u.is_demo, u.created_at, u.erased_at
		FROM users u WHERE u.id = $1::uuid`, userID.String()).
		Scan(&u.ID, &u.Email, &u.FullName, &u.NPM, &u.Role, &u.EmailVerified, &u.HasPassword, &u.GoogleLinked, &u.IsDemo, &u.CreatedAt, &u.ErasedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrSubjectNotFound
	}
	if err != nil {
		return out, fmt.Errorf("user: %w", err)
	}
	u.CreatedAt = u.CreatedAt.UTC()
	if out.Consents, err = h.consentsFor(ctx, userID); err != nil {
		return out, fmt.Errorf("consents: %w", err)
	}
	items, err := regview.Load(ctx, h.d.DB.Pool, regview.Filter{UserID: &userID}, h.now(), h.baseURL)
	if err != nil {
		return out, fmt.Errorf("registrations: %w", err)
	}
	for _, it := range items {
		out.Registrations = append(out.Registrations, it.Registration)
		pays, err := h.paymentsFor(ctx, it.ID)
		if err != nil {
			return out, fmt.Errorf("payments: %w", err)
		}
		out.Payments = append(out.Payments, pays...)
		if it.Certificate != nil {
			out.Certificates = append(out.Certificates, *it.Certificate)
		}
	}
	if out.Activity, err = h.activityFor(ctx, userID, 0, 0, false); err != nil {
		return out, fmt.Errorf("activity: %w", err)
	}
	return out, nil
}

// export: GET /me/export (JSON + riwayat pemrosesan dari audit, attachment, no-store).
func (h *handler) export(w http.ResponseWriter, r *http.Request) {
	p, actorType := principal(r)
	if p == nil {
		notFound(w, r, "Pengguna")
		return
	}
	ctx := r.Context()
	out, err := h.buildExport(ctx, p.UserID)
	if errors.Is(err, ErrSubjectNotFound) {
		notFound(w, r, "Pengguna")
		return
	}
	if err != nil {
		h.internalError(w, r, "export", err)
		return
	}
	if err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		uid := p.UserID
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "core", Action: "user.data_exported",
			EntityType: "user", EntityID: p.UserID.String(), SubjectUserID: &uid,
			Details: map[string]any{"registrations": len(out.Registrations), "activity": len(out.Activity)}})
		return nil
	}); err != nil {
		h.internalError(w, r, "export audit", err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="data-pribadi-eventbemhim.json"`)
	httpx.JSON(w, http.StatusOK, out)
}

// eraseReq (skema EraseRequest).
type eraseReq struct {
	Confirm  string  `json:"confirm"`
	Password *string `json:"password"`
}

// recentLogin melaporkan login baru (< ReauthWindow): keluarga refresh token
// pertama kali dibuat atau login Google terakhir dalam jendela.
func (h *handler) recentLogin(ctx context.Context, userID uuid.UUID, now time.Time) (bool, error) {
	var ok bool
	err := h.d.DB.Pool.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM refresh_tokens rt WHERE rt.user_id = $1::uuid AND rt.revoked_at IS NULL
			GROUP BY rt.family HAVING min(rt.created_at) >= $2
		) OR EXISTS (SELECT 1 FROM identities i WHERE i.user_id = $1::uuid AND i.last_login_at >= $2)`,
		userID.String(), now.Add(-ReauthWindow)).Scan(&ok)
	return ok, err
}

// erase: POST /me/erase. Wajib re-auth (kata sandi atau login < 5 mnt).
// users/registrations dianonimkan, certificate_files dihapus, kode tiket
// dikosongkan (pass mitra di-tombstone lewat user.erased + versi tiket naik),
// sesi dicabut; ledger dan audit tetap utuh tanpa PII.
func (h *handler) erase(w http.ResponseWriter, r *http.Request) {
	p, actorType := principal(r)
	if p == nil {
		notFound(w, r, "Pengguna")
		return
	}
	var req eraseReq
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	if req.Confirm != "HAPUS" {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "CONFIRMATION_REQUIRED", "Ketik HAPUS untuk mengonfirmasi penghapusan akun.")
		return
	}
	ctx := r.Context()
	now := h.now()
	var email string
	var hash *string
	err := h.d.DB.Pool.QueryRow(ctx, `SELECT email::text, password_hash FROM users WHERE id = $1::uuid AND erased_at IS NULL`,
		p.UserID.String()).Scan(&email, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Problem(w, r, http.StatusConflict, "ALREADY_ERASED", "Akun ini sudah dihapus.")
		return
	}
	if err != nil {
		h.internalError(w, r, "erase load", err)
		return
	}
	uid := p.UserID
	reauthFailed := func(code, detail string) {
		_ = h.d.DB.WriteAuditStandalone(ctx, audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "core",
			Action: "user.erase_reauth_failed", EntityType: "user", EntityID: p.UserID.String(), SubjectUserID: &uid,
			Details: map[string]any{"reason": strings.ToLower(code)}})
		httpx.Problem(w, r, http.StatusUnprocessableEntity, code, detail)
	}
	if req.Password != nil && *req.Password != "" {
		if hash == nil {
			authn.DummyVerify(*req.Password)
			reauthFailed("INVALID_PASSWORD", "Kata sandi tidak cocok.")
			return
		}
		ok, err := authn.VerifyPassword(*req.Password, *hash)
		if err != nil || !ok {
			reauthFailed("INVALID_PASSWORD", "Kata sandi tidak cocok.")
			return
		}
	} else {
		ok, err := h.recentLogin(ctx, p.UserID, now)
		if err != nil {
			h.internalError(w, r, "erase reauth", err)
			return
		}
		if !ok {
			reauthFailed("REAUTH_REQUIRED", "Masukkan kata sandi Anda atau masuk ulang terlebih dahulu (kurang dari 5 menit).")
			return
		}
	}
	err = h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		return h.eraseTx(ctx, tx, p.UserID, EraseActor{Type: actorType, ID: p.UserID.String()})
	})
	switch {
	case errors.Is(err, ErrSubjectErased):
		httpx.Problem(w, r, http.StatusConflict, "ALREADY_ERASED", "Akun ini sudah dihapus.")
		return
	case errors.Is(err, ErrSubjectPaymentActive):
		httpx.Problem(w, r, http.StatusConflict, "PAYMENT_IN_PROGRESS", "Masih ada pembayaran yang berjalan. Tunggu hingga selesai atau kedaluwarsa sebelum menghapus akun.")
		return
	case err != nil:
		h.writeErr(w, r, "erase", err)
		return
	}
	h.cookies.ClearRefresh(w)
	httpx.JSON(w, http.StatusAccepted, map[string]string{"status": "completed",
		"message": "Akun dan data pribadi Anda telah dihapus. Catatan transaksi disimpan tanpa data pribadi sesuai ketentuan."})
}

// eraseTx adalah inti penghapusan akun di dalam tx pemanggil (POST /me/erase
// dan Subjects.EraseTx): users/registrations dianonimkan, certificate_files
// dihapus, kode tiket dikosongkan (versi tiket naik), sesi dicabut, outbox
// user.erased (email_enc untuk pemberitahuan), dan audit user.erased.
func (h *handler) eraseTx(ctx context.Context, tx *db.Tx, userID uuid.UUID, actor EraseActor) error {
	var email string
	var erased *time.Time
	err := tx.QueryRow(ctx, `SELECT email::text, erased_at FROM users WHERE id = $1::uuid FOR UPDATE`, userID.String()).Scan(&email, &erased)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSubjectNotFound
	}
	if err != nil {
		return err
	}
	if erased != nil {
		return ErrSubjectErased
	}
	var active int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM payments pm JOIN registrations r ON r.id = pm.registration_id
		WHERE r.user_id = $1::uuid AND pm.status IN ('CREATING', 'UNPAID') AND pm.superseded_at IS NULL`, userID.String()).Scan(&active); err != nil {
		return err
	}
	if active > 0 {
		return ErrSubjectPaymentActive
	}
	emailEnc := ""
	if h.pdpKey != nil {
		sealed, err := authn.Seal(h.pdpKey, []byte(email), []byte(userID.String()))
		if err != nil {
			return fmt.Errorf("erase seal: %w", err)
		}
		emailEnc = base64.RawURLEncoding.EncodeToString(sealed)
	} else if h.d.Log != nil {
		h.d.Log.WarnContext(ctx, "registration: AUTH_CODE_KEY kosong; email pemberitahuan penghapusan tidak dapat dikirim")
	}
	// Urutan kunci baku: registrations → payments → tickets → events.
	regTag, err := tx.Exec(ctx, `UPDATE registrations SET certificate_name = NULL,
			status = CASE WHEN status = 'pending_payment' THEN 'cancelled' ELSE status END,
			cancel_reason = CASE WHEN status = 'pending_payment' THEN 'user_erased' ELSE cancel_reason END,
			cancelled_at = CASE WHEN status = 'pending_payment' THEN now() ELSE cancelled_at END,
			hold_until = NULL, updated_at = now()
		WHERE user_id = $1::uuid`, userID.String())
	if err != nil {
		return err
	}
	tkTag, err := tx.Exec(ctx, `UPDATE tickets SET code = NULL,
			status = CASE WHEN status = 'issued' THEN 'void' ELSE status END,
			void_reason = CASE WHEN status = 'issued' THEN 'user_erased' ELSE void_reason END,
			voided_at = CASE WHEN status = 'issued' THEN now() ELSE voided_at END,
			version = version + 1, updated_at = now()
		WHERE user_id = $1::uuid`, userID.String())
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM certificate_files WHERE certificate_id IN
		(SELECT id FROM certificates WHERE user_id = $1::uuid)`, userID.String()); err != nil {
		return err
	}
	certTag, err := tx.Exec(ctx, `UPDATE certificates SET recipient_name = NULL, erased_at = now(), updated_at = now()
		WHERE user_id = $1::uuid`, userID.String())
	if err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM refresh_tokens WHERE user_id = $1::uuid`,
		`DELETE FROM identities WHERE user_id = $1::uuid`,
		`DELETE FROM auth_codes WHERE user_id = $1::uuid`,
	} {
		if _, err := tx.Exec(ctx, q, userID.String()); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET email = 'erased-' || id::text || '@erased.invalid',
			full_name = 'Pengguna terhapus', npm = NULL, password_hash = NULL, erased_at = now(),
			token_version = token_version + 1, failed_login_count = 0, failed_login_window_start = NULL, updated_at = now()
		WHERE id = $1::uuid`, userID.String()); err != nil {
		return err
	}
	payload := map[string]any{"user_id": userID.String()}
	if emailEnc != "" {
		payload["email_enc"] = emailEnc
	}
	if err := tx.Emit(outbox.Event{Type: outbox.UserErased, AggregateType: "user", AggregateID: userID.String(),
		CorrelationID: userID.String(), Payload: payload}); err != nil {
		return err
	}
	details := map[string]any{"registrations": regTag.RowsAffected(), "tickets": tkTag.RowsAffected(),
		"certificates": certTag.RowsAffected(), "notify": emailEnc != ""}
	for k, v := range actor.Details {
		details[k] = v
	}
	uid := userID
	tx.Audit(audit.Entry{ActorType: actor.Type, ActorID: actor.ID, SourceSystem: "core", Action: "user.erased",
		EntityType: "user", EntityID: userID.String(), SubjectUserID: &uid, Details: details})
	return nil
}
