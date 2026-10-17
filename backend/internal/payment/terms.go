package payment

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
)

// Persetujuan Syarat & Ketentuan saat checkout (BL-45). Kebijakan 17-10: tiket
// tidak dapat di-refund atas permintaan peserta; web menampilkan centang wajib
// "Saya memahami tiket tidak dapat di-refund" lalu mengirim versi S&K yang
// ditampilkan. Dicatat di consents (purpose terms, document_version, 00094)
// sekali per registrasi dan versi.

// PurposeTerms adalah consents.purpose untuk persetujuan S&K.
const PurposeTerms = "terms"

// termsVersionRe sama dengan CHECK consents.document_version (00094).
var termsVersionRe = regexp.MustCompile(`^[0-9A-Za-z.\-]{1,32}$`)

// NormalizeTermsVersion merapikan versi S&K; ok false bila formatnya salah.
// String kosong berarti tidak ada persetujuan yang dikirim (ok true).
func NormalizeTermsVersion(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", true
	}
	return v, termsVersionRe.MatchString(v)
}

// errInvalidTerms dipetakan ke 422 INVALID_TERMS_VERSION.
var errInvalidTerms = apiErr(http.StatusUnprocessableEntity, "INVALID_TERMS_VERSION", "Versi syarat dan ketentuan tidak valid. Muat ulang halaman lalu coba lagi.")

// ErrNoPrivacyNotice: belum ada versi pemberitahuan privasi (migrasi 00080 belum jalan).
var ErrNoPrivacyNotice = errors.New("payment: pemberitahuan privasi belum tersedia")

// RecordTermsConsent mencatat persetujuan S&K versi version untuk registrasi
// regID milik userID di tx pemanggil. Sekali per registrasi dan versi:
// panggilan ulang mengembalikan false tanpa baris maupun audit baru. Pemanggil
// WAJIB sudah mengunci baris registrasi (FOR UPDATE) di tx yang sama agar
// pengecekan dan penulisan tidak berlomba. notice_version (kolom wajib)
// diisi versi pemberitahuan privasi yang berlaku saat ini.
func RecordTermsConsent(ctx context.Context, tx *db.Tx, userID, orgID, eventID, regID, version string, a Actor) (bool, error) {
	version, ok := NormalizeTermsVersion(version)
	if !ok || version == "" {
		return false, errInvalidTerms
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM consents WHERE user_id = $1::uuid AND purpose = $2
		AND registration_id = $3::uuid AND document_version = $4)`, userID, PurposeTerms, regID, version).Scan(&exists); err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}
	var notice string
	err := tx.QueryRow(ctx, `SELECT version FROM privacy_notices
		ORDER BY (effective_at <= now()) DESC, effective_at DESC, created_at DESC LIMIT 1`).Scan(&notice)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNoPrivacyNotice
	}
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version, event_id, document_version, registration_id)
		VALUES ($1::uuid, $2, true, $3, $4::uuid, $5, $6::uuid)`, userID, PurposeTerms, notice, eventID, version, regID); err != nil {
		return false, err
	}
	reg := &regRow{ID: regID, OrgID: orgID, EventID: eventID, UserID: userID}
	// Aksi terpisah dari consent.granted (yang berlabel persetujuan privasi di aktivitas peserta).
	tx.Audit(a.entry("consent.terms_accepted", "consent", PurposeTerms, reg, map[string]any{
		"purpose": PurposeTerms, "document_version": version, "registration_id": regID, "via": a.Source}))
	return true, nil
}
