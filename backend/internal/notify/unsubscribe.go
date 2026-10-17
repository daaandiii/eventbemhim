package notify

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
)

// Berhenti berlangganan email promosi (BL-59). Setiap email promosi membawa
// token pribadi (HMAC turunan AUTH_CODE_KEY atas user_id; tanpa masa berlaku,
// tanpa PII) di header List-Unsubscribe (one-click RFC 8058: POST ke API) dan di
// tautan badan email (halaman web yang memanggil API yang sama). Berhenti
// berlangganan = menarik consent promotion (baris consents granted=false,
// append-only) dan diaudit consent.withdrawn, sama seperti dari halaman Profil.

// Path tautan berhenti berlangganan.
const (
	// UnsubscribeAPIPath: POST (one-click) dan GET (status) dengan token di akhir path.
	UnsubscribeAPIPath = "/api/v1/email/unsubscribe/"
	// UnsubscribePagePath: halaman web konfirmasi (tindak lanjut web) dengan token di akhir path.
	// Hanya dipakai di badan email bila UnsubscribePageReady.
	UnsubscribePagePath = "/berhenti-langganan/"
	// UnsubscribePageReady: halaman web UnsubscribePagePath sudah tersedia di web.
	// Selama false, badan email promosi mengarahkan ke halaman Profil (tarik
	// persetujuan setelah masuk) agar tautan tidak berujung halaman tidak
	// ditemukan; one-click List-Unsubscribe ke API tetap berlaku. Ubah ke true
	// bersamaan dengan rilis halaman web /berhenti-langganan/<token>.
	UnsubscribePageReady = false
	unsubscribeLabel     = "unsubscribe-promotion"
	unsubscribeVersion   = 1
	unsubscribeMACLen    = 16
)

func unsubscribeMAC(authCodeKey, msg []byte) []byte {
	m := hmac.New(sha256.New, authn.DeriveKey(authCodeKey, unsubscribeLabel))
	m.Write(msg)
	return m.Sum(nil)[:unsubscribeMACLen]
}

// UnsubscribeToken membuat token berhenti berlangganan untuk userID:
// base64url(versi || user_id || HMAC-SHA256 terpotong 16 byte).
func UnsubscribeToken(authCodeKey []byte, userID uuid.UUID) string {
	b := make([]byte, 0, 1+len(userID)+unsubscribeMACLen)
	b = append(b, unsubscribeVersion)
	b = append(b, userID[:]...)
	b = append(b, unsubscribeMAC(authCodeKey, b)...)
	return base64.RawURLEncoding.EncodeToString(b)
}

// ParseUnsubscribeToken memeriksa token dan mengembalikan user_id-nya.
func ParseUnsubscribeToken(authCodeKey []byte, token string) (uuid.UUID, bool) {
	var u uuid.UUID
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(authCodeKey) == 0 || len(raw) != 1+len(u)+unsubscribeMACLen || raw[0] != unsubscribeVersion {
		return u, false
	}
	n := 1 + len(u)
	if !hmac.Equal(raw[n:], unsubscribeMAC(authCodeKey, raw[:n])) {
		return u, false
	}
	copy(u[:], raw[1:n])
	return u, true
}

// UnsubscribeStatus adalah respons GET/POST berhenti berlangganan.
type UnsubscribeStatus struct {
	Subscribed  bool   `json:"subscribed"`
	EmailMasked string `json:"email_masked"`
	// Changed: POST benar-benar menarik consent (false bila sudah tidak berlangganan).
	Changed bool `json:"changed"`
}

var errUnsubNotFound = errors.New("notify: token berhenti berlangganan tidak valid")

// unsubUser memeriksa token di path; false bila respons galat sudah ditulis.
func (h *handler) unsubUser(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	if len(h.unsubKey) == 0 {
		httpx.Problem(w, r, http.StatusServiceUnavailable, "UNSUBSCRIBE_UNAVAILABLE",
			"Berhenti berlangganan lewat tautan belum tersedia. Tarik persetujuan email informasi event di halaman Profil.")
		return uuid.UUID{}, false
	}
	uid, ok := ParseUnsubscribeToken(h.unsubKey, chi.URLParam(r, "token"))
	if !ok {
		unsubNotFound(w, r)
		return uid, false
	}
	return uid, true
}

func unsubNotFound(w http.ResponseWriter, r *http.Request) {
	httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Tautan berhenti berlangganan tidak valid atau akunnya sudah dihapus.")
}

// promotionState membaca alamat (dimasking) dan status consent promotion terbaru.
func promotionState(r *http.Request, q querier, uid uuid.UUID, lock bool) (masked string, subscribed bool, version string, err error) {
	ctx := r.Context()
	forUpdate := ""
	if lock {
		forUpdate = " FOR UPDATE"
	}
	var email string
	var erased bool
	if err = q.QueryRow(ctx, `SELECT email::text, (erased_at IS NOT NULL) FROM users WHERE id = $1::uuid`+forUpdate,
		uid.String()).Scan(&email, &erased); errors.Is(err, pgx.ErrNoRows) || (err == nil && erased) {
		return "", false, "", errUnsubNotFound
	}
	if err != nil {
		return "", false, "", err
	}
	err = q.QueryRow(ctx, `SELECT granted, notice_version FROM consents WHERE user_id = $1::uuid AND purpose = 'promotion'
		ORDER BY created_at DESC, id DESC LIMIT 1`, uid.String()).Scan(&subscribed, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return mailer.MaskEmail(email), false, "", nil
	}
	return mailer.MaskEmail(email), subscribed, version, err
}

// unsubscribeStatus: GET /email/unsubscribe/{token} (publik): status langganan
// untuk halaman konfirmasi; tidak mengubah apa pun (pemindai tautan aman).
func (h *handler) unsubscribeStatus(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.unsubUser(w, r)
	if !ok {
		return
	}
	masked, subscribed, _, err := promotionState(r, h.d.DB.Pool, uid, false)
	switch {
	case errors.Is(err, errUnsubNotFound):
		unsubNotFound(w, r)
	case err != nil:
		h.internalError(w, r, "status berhenti berlangganan", err)
	default:
		httpx.JSON(w, http.StatusOK, UnsubscribeStatus{Subscribed: subscribed, EmailMasked: masked})
	}
}

// unsubscribe: POST /email/unsubscribe/{token} (publik): menarik consent
// promotion. Target one-click RFC 8058 (badan "List-Unsubscribe=One-Click"
// diabaikan) dan tombol halaman web. Idempoten.
func (h *handler) unsubscribe(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.unsubUser(w, r)
	if !ok {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 4096))
	ctx := r.Context()
	var out UnsubscribeStatus
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		masked, subscribed, version, err := promotionState(r, tx.Raw(), uid, true)
		if err != nil {
			return err
		}
		out = UnsubscribeStatus{EmailMasked: masked}
		if !subscribed {
			return nil
		}
		if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version)
			VALUES ($1::uuid, 'promotion', false, $2)`, uid.String(), version); err != nil {
			return err
		}
		subject := uid
		tx.Audit(audit.Entry{ActorType: "user", ActorID: uid.String(), SourceSystem: "core", Action: "consent.withdrawn",
			EntityType: "user", EntityID: uid.String(), SubjectUserID: &subject,
			Details: map[string]any{"purpose": "promotion", "notice_version": version, "via": "email_unsubscribe"}})
		out.Changed = true
		return nil
	})
	switch {
	case errors.Is(err, errUnsubNotFound):
		unsubNotFound(w, r)
	case err != nil:
		h.internalError(w, r, "berhenti berlangganan", err)
	default:
		httpx.JSON(w, http.StatusOK, out)
	}
}
