package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

// PurposeAdultConfirmation mencatat pernyataan usia (minimal 18 tahun atau
// sudah menikah) di consents sebagai bukti, di samping users.adult_confirmed_at.
// Tidak bisa ditarik lewat API (bukan persetujuan pemrosesan).
const PurposeAdultConfirmation = "adult_confirmation"

// consentGrantRequest mengikuti skema ConsentGrant.
type consentGrantRequest struct {
	PrivacyNoticeVersion string `json:"privacy_notice_version"`
	AdultConfirmed       bool   `json:"adult_confirmed"`
	PromotionConsent     bool   `json:"promotion_consent"`
}

// consentProblem adalah galat validasi bisnis (422) dari transaksi consent.
type consentProblem struct{ code, detail string }

func (e *consentProblem) Error() string { return e.code }

// latestByPurpose mengembalikan baris terbaru per purpose (rows urut waktu naik).
func latestByPurpose(rows []ConsentRow) map[string]ConsentRow {
	out := map[string]ConsentRow{}
	for _, c := range rows {
		out[c.Purpose] = c
	}
	return out
}

// handleGrantConsent: POST /me/consents. Mencatat persetujuan pemberitahuan
// privasi versi yang berlaku (dan konfirmasi usia bila akun belum punya),
// terutama untuk akun dari login Google pertama yang belum pernah melihat
// formulir daftar. Idempoten: persetujuan yang sudah aktif tidak ditulis ulang.
// Pendaftaran event tetap meminta persetujuan sendiri per event.
func (s *Service) handleGrantConsent(w http.ResponseWriter, r *http.Request) {
	p, ok := s.principal(w, r)
	if !ok {
		return
	}
	var req consentGrantRequest
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	version := strings.TrimSpace(req.PrivacyNoticeVersion)
	if version == "" {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "CONSENT_REQUIRED", "Anda wajib menyetujui pemberitahuan privasi untuk melanjutkan.")
		return
	}
	ctx := r.Context()
	var me meResponse
	err := s.db.InTx(ctx, func(tx *db.Tx) error {
		// Kunci baris user lebih dulu (urutan kunci sama dengan erase dan pendaftaran event).
		var adult bool
		err := tx.QueryRow(ctx, `SELECT adult_confirmed_at IS NOT NULL FROM users WHERE id = $1::uuid AND erased_at IS NULL FOR UPDATE`,
			p.UserID.String()).Scan(&adult)
		if errors.Is(err, pgx.ErrNoRows) {
			return errUserNotFound
		}
		if err != nil {
			return err
		}
		now := s.now()
		var active string
		err = tx.QueryRow(ctx, activeNoticeSQL, now).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) {
			return &consentProblem{"NOTICE_VERSION_UNKNOWN", "Pemberitahuan privasi belum tersedia. Silakan coba lagi nanti."}
		}
		if err != nil {
			return err
		}
		if version != active {
			return &consentProblem{"NOTICE_OUTDATED", "Pemberitahuan privasi telah diperbarui. Muat ulang halaman lalu setujui versi terbaru."}
		}
		if !adult && !req.AdultConfirmed {
			return &consentProblem{"ADULT_CONFIRMATION_REQUIRED", "Konfirmasi bahwa Anda berusia minimal 18 tahun atau sudah menikah."}
		}
		rows, err := loadConsents(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		latest := latestByPurpose(rows)
		var granted []string
		if c, ok := latest[PurposePrivacyNotice]; !ok || !c.Granted || c.Version != active {
			granted = append(granted, PurposePrivacyNotice)
		}
		if !adult {
			if _, err := tx.Exec(ctx, `UPDATE users SET adult_confirmed_at = $2, updated_at = $2 WHERE id = $1::uuid`,
				p.UserID.String(), now); err != nil {
				return err
			}
			granted = append(granted, PurposeAdultConfirmation)
		}
		if c, ok := latest[PurposePromotion]; req.PromotionConsent && (!ok || !c.Granted) {
			granted = append(granted, PurposePromotion)
		}
		for _, purpose := range granted {
			if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version, created_at)
				VALUES ($1::uuid, $2, true, $3, $4)`, p.UserID.String(), purpose, active, now); err != nil {
				return err
			}
			e := userEntry(ctx, sourceCore, "consent.granted", p.UserID, map[string]any{"purpose": purpose, "notice_version": active})
			e.EntityType, e.EntityID = "consent", purpose
			tx.Audit(e)
		}
		me, _, err = s.loadMe(ctx, tx, p.UserID, p.AuthMethod)
		return err
	})
	var cp *consentProblem
	switch {
	case errors.As(err, &cp):
		httpx.Problem(w, r, http.StatusUnprocessableEntity, cp.code, cp.detail)
	case errors.Is(err, errUserNotFound):
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Akun tidak ditemukan.")
	case err != nil:
		s.internalError(w, r, "grant consent", err)
	default:
		httpx.JSON(w, http.StatusOK, me)
	}
}
