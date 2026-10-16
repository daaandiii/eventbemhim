package auth

import (
	"context"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

const (
	purposeVerify = "verify"
	purposeReset  = "reset"
	sourceCore    = "core"
)

// Pesan generik (tidak membocorkan keberadaan akun).
const (
	msgRegisterAccepted = "Jika email dapat digunakan, kami mengirim kode verifikasi ke email tersebut. Periksa kotak masuk Anda."
	msgResendAccepted   = "Jika akun Anda belum terverifikasi, kami mengirim kode baru ke email tersebut."
	msgForgotAccepted   = "Jika email terdaftar, kami mengirim kode untuk mengatur ulang kata sandi."
	msgCodeInvalid      = "Kode tidak valid atau sudah kedaluwarsa. Periksa kembali atau minta kode baru."
	msgCodeLocked       = "Terlalu banyak percobaan kode. Silakan minta kode baru."
	msgLoginFailed      = "Email atau kata sandi salah."
)

type registerRequest struct {
	Email                string `json:"email"`
	Password             string `json:"password"`
	FullName             string `json:"full_name"`
	NPM                  string `json:"npm"`
	AdultConfirmed       bool   `json:"adult_confirmed"`
	PrivacyNoticeVersion string `json:"privacy_notice_version"`
	PromotionConsent     bool   `json:"promotion_consent"`
}

func invalid(w http.ResponseWriter, r *http.Request, detail string) {
	httpx.Problem(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", detail)
}

func (s *Service) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	email, ok := NormalizeEmail(req.Email)
	if !ok {
		invalid(w, r, "Format email tidak valid.")
		return
	}
	if !ValidPassword(req.Password) {
		invalid(w, r, "Kata sandi harus 10 sampai 128 karakter.")
		return
	}
	name, ok := CleanName(req.FullName)
	if !ok {
		invalid(w, r, "Nama lengkap harus 2 sampai 120 karakter.")
		return
	}
	npm, ok := CleanNPM(req.NPM)
	if !ok {
		invalid(w, r, "NPM maksimal 20 karakter.")
		return
	}
	if !req.AdultConfirmed {
		invalid(w, r, "Anda perlu menyatakan berusia minimal 18 tahun atau sudah menikah.")
		return
	}
	ctx := r.Context()
	var noticeOK bool
	if err := s.db.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM privacy_notices WHERE version = $1)`,
		req.PrivacyNoticeVersion).Scan(&noticeOK); err != nil {
		s.internalError(w, r, "register: notice", err)
		return
	}
	if !noticeOK {
		invalid(w, r, "Versi pemberitahuan privasi tidak dikenal. Muat ulang halaman lalu coba lagi.")
		return
	}
	// Hash selalu dihitung (juga untuk email terdaftar) agar waktu respons setara.
	hash, err := authn.HashPassword(req.Password)
	if err != nil {
		s.internalError(w, r, "register: hash", err)
		return
	}
	now := s.now()
	err = s.db.InTx(ctx, func(tx *db.Tx) error {
		var idText string
		err := tx.QueryRow(ctx, `INSERT INTO users (email, full_name, npm, password_hash, created_via, adult_confirmed_at, created_at, updated_at)
			VALUES ($1, $2, NULLIF($3, ''), $4, 'password', $5, $5, $5)
			ON CONFLICT (email) DO NOTHING RETURNING id::text`,
			email, name, npm, hash, now).Scan(&idText)
		if errors.Is(err, pgx.ErrNoRows) {
			// Email sudah terdaftar: akun tidak diubah, kirim email "akun sudah ada".
			if err := tx.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, email).Scan(&idText); err != nil {
				return err
			}
			uid := parseUUID(idText)
			if err := tx.Emit(outbox.Event{Type: outbox.AuthAccountExists, AggregateType: "user", AggregateID: idText,
				Payload: map[string]any{"user_id": idText}}); err != nil {
				return err
			}
			tx.Audit(userEntry(ctx, sourceCore, "auth.register.existing_email", uid, nil))
			return nil
		}
		if err != nil {
			return err
		}
		uid := parseUUID(idText)
		if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version, created_at)
			VALUES ($1::uuid, $2, true, $3, $4)`, idText, PurposePrivacyNotice, req.PrivacyNoticeVersion, now); err != nil {
			return err
		}
		consents := []string{PurposePrivacyNotice}
		if req.PromotionConsent {
			if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version, created_at)
				VALUES ($1::uuid, $2, true, $3, $4)`, idText, PurposePromotion, req.PrivacyNoticeVersion, now); err != nil {
				return err
			}
			consents = append(consents, PurposePromotion)
		}
		codeID, err := s.createCode(ctx, tx, uid, purposeVerify)
		if err != nil {
			return err
		}
		tx.Audit(userEntry(ctx, sourceCore, "auth.register", uid, map[string]any{
			"created_via": "password", "consents": consents, "notice_version": req.PrivacyNoticeVersion, "auth_code_id": codeID.String(),
		}))
		return nil
	})
	if err != nil {
		s.internalError(w, r, "register", err)
		return
	}
	accepted(w, msgRegisterAccepted)
}

// createCode membuat OTP baru (yang lama untuk purpose sama dinonaktifkan),
// menyimpan MAC + ciphertext, lalu menulis event outbox untuk worker email.
func (s *Service) createCode(ctx context.Context, tx *db.Tx, userID uuid.UUID, purpose string) (uuid.UUID, error) {
	code, err := authn.NewCode()
	if err != nil {
		return uuid.Nil(), err
	}
	id := uuid.NewV7()
	enc, err := authn.SealCode(s.cfg.AuthCodeKey, id, code)
	if err != nil {
		return uuid.Nil(), err
	}
	now := s.now()
	if _, err := tx.Exec(ctx, `UPDATE auth_codes SET used_at = $3, code_enc = NULL
		WHERE user_id = $1::uuid AND purpose = $2 AND used_at IS NULL`, userID.String(), purpose, now); err != nil {
		return uuid.Nil(), err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO auth_codes (id, user_id, purpose, code_mac, code_enc, expires_at, created_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7)`,
		id.String(), userID.String(), purpose, authn.CodeMAC(s.cfg.AuthCodeKey, userID, purpose, code), enc,
		now.Add(CodeTTL), now); err != nil {
		return uuid.Nil(), err
	}
	evType := outbox.AuthVerificationReqd
	if purpose == purposeReset {
		evType = outbox.AuthResetRequested
	}
	if err := tx.Emit(outbox.Event{Type: evType, AggregateType: "auth_code", AggregateID: id.String(),
		Payload: map[string]any{"auth_code_id": id.String()}}); err != nil {
		return uuid.Nil(), err
	}
	return id, nil
}

// codesSentRecently menghitung OTP purpose yang dibuat dalam jendela batas kirim.
func (s *Service) codesSentRecently(ctx context.Context, tx *db.Tx, userID uuid.UUID, purpose string) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM auth_codes
		WHERE user_id = $1::uuid AND purpose = $2 AND created_at > $3`,
		userID.String(), purpose, s.now().Add(-CodeSendWindow)).Scan(&n)
	return n, err
}

type emailOnly struct {
	Email string `json:"email"`
}

func (s *Service) handleResendVerification(w http.ResponseWriter, r *http.Request) {
	var req emailOnly
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	email, ok := NormalizeEmail(req.Email)
	if !ok {
		invalid(w, r, "Format email tidak valid.")
		return
	}
	if err := s.requestCode(r.Context(), email, purposeVerify); err != nil {
		s.internalError(w, r, "resend-verification", err)
		return
	}
	accepted(w, msgResendAccepted)
}

func (s *Service) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req emailOnly
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	email, ok := NormalizeEmail(req.Email)
	if !ok {
		invalid(w, r, "Format email tidak valid.")
		return
	}
	if err := s.requestCode(r.Context(), email, purposeReset); err != nil {
		s.internalError(w, r, "forgot-password", err)
		return
	}
	accepted(w, msgForgotAccepted)
}

// requestCode membuat OTP verify/reset bila akun ada dan memenuhi syarat,
// dibatasi CodeSendLimit per jam per alamat. Selalu diam (tanpa bocoran).
func (s *Service) requestCode(ctx context.Context, email, purpose string) error {
	return s.db.InTx(ctx, func(tx *db.Tx) error {
		var idText string
		var verified bool
		err := tx.QueryRow(ctx, `SELECT id::text, email_verified_at IS NOT NULL FROM users
			WHERE email = $1 AND erased_at IS NULL FOR UPDATE`, email).Scan(&idText, &verified)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		uid := parseUUID(idText)
		if purpose == purposeVerify && verified {
			return nil
		}
		n, err := s.codesSentRecently(ctx, tx, uid, purpose)
		if err != nil {
			return err
		}
		if n >= CodeSendLimit {
			tx.Audit(userEntry(ctx, sourceCore, "auth.otp.throttled", uid, map[string]any{"purpose": purpose}))
			return nil
		}
		codeID, err := s.createCode(ctx, tx, uid, purpose)
		if err != nil {
			return err
		}
		action := "auth.verification.resent"
		if purpose == purposeReset {
			action = "auth.password.reset_requested"
		}
		tx.Audit(userEntry(ctx, sourceCore, action, uid, map[string]any{"auth_code_id": codeID.String()}))
		return nil
	})
}

type codeOutcome int

const (
	codeOK codeOutcome = iota + 1
	codeBad
	codeLocked
)

// checkCode memeriksa OTP terbaru (FOR UPDATE) untuk user+purpose. Percobaan
// salah menaikkan attempts (tetap di-commit). Bila OK, kode ditandai terpakai.
func (s *Service) checkCode(ctx context.Context, tx *db.Tx, userID uuid.UUID, purpose, code string) (codeOutcome, error) {
	var idText string
	var mac []byte
	var expires time.Time
	var attempts int
	err := tx.QueryRow(ctx, `SELECT id::text, code_mac, expires_at, attempts FROM auth_codes
		WHERE user_id = $1::uuid AND purpose = $2 AND used_at IS NULL
		ORDER BY created_at DESC LIMIT 1 FOR UPDATE`, userID.String(), purpose).Scan(&idText, &mac, &expires, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return codeBad, nil
	}
	if err != nil {
		return 0, err
	}
	now := s.now()
	if !now.Before(expires) {
		return codeBad, nil
	}
	if attempts >= CodeMaxAttempts {
		return codeLocked, nil
	}
	if !authn.CheckCode(s.cfg.AuthCodeKey, userID, purpose, code, mac) {
		if _, err := tx.Exec(ctx, `UPDATE auth_codes SET attempts = attempts + 1 WHERE id = $1::uuid`, idText); err != nil {
			return 0, err
		}
		tx.Audit(userEntry(ctx, sourceCore, "auth.otp.failed", userID, map[string]any{"purpose": purpose, "attempt": attempts + 1}))
		if attempts+1 >= CodeMaxAttempts {
			return codeLocked, nil
		}
		return codeBad, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE auth_codes SET used_at = $2, code_enc = NULL WHERE id = $1::uuid`, idText, now); err != nil {
		return 0, err
	}
	return codeOK, nil
}

func writeCodeOutcome(w http.ResponseWriter, r *http.Request, o codeOutcome) {
	if o == codeLocked {
		httpx.Problem(w, r, http.StatusTooManyRequests, "CODE_LOCKED", msgCodeLocked)
		return
	}
	httpx.Problem(w, r, http.StatusUnprocessableEntity, "CODE_INVALID", msgCodeInvalid)
}

type verifyEmailRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

func (s *Service) handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req verifyEmailRequest
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	email, ok := NormalizeEmail(req.Email)
	if !ok || !ValidCode(req.Code) {
		invalid(w, r, "Masukkan email dan kode 6 digit yang valid.")
		return
	}
	ctx := r.Context()
	outcome := codeBad
	err := s.db.InTx(ctx, func(tx *db.Tx) error {
		var idText string
		var verified bool
		err := tx.QueryRow(ctx, `SELECT id::text, email_verified_at IS NOT NULL FROM users
			WHERE email = $1 AND erased_at IS NULL FOR UPDATE`, email).Scan(&idText, &verified)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if verified {
			return nil
		}
		uid := parseUUID(idText)
		if outcome, err = s.checkCode(ctx, tx, uid, purposeVerify, req.Code); err != nil {
			return err
		}
		if outcome != codeOK {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET email_verified_at = $2, updated_at = $2 WHERE id = $1::uuid`, idText, s.now()); err != nil {
			return err
		}
		tx.Audit(userEntry(ctx, sourceCore, "auth.email.verified", uid, nil))
		return nil
	})
	if err != nil {
		s.internalError(w, r, "verify-email", err)
		return
	}
	if outcome != codeOK {
		writeCodeOutcome(w, r, outcome)
		return
	}
	httpx.JSON(w, http.StatusOK, messageBody{Message: "Email Anda berhasil diverifikasi. Silakan masuk."})
}

type resetPasswordRequest struct {
	Email       string `json:"email"`
	Code        string `json:"code"`
	NewPassword string `json:"new_password"`
}

func (s *Service) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	email, ok := NormalizeEmail(req.Email)
	if !ok || !ValidCode(req.Code) {
		invalid(w, r, "Masukkan email dan kode 6 digit yang valid.")
		return
	}
	if !ValidPassword(req.NewPassword) {
		invalid(w, r, "Kata sandi baru harus 10 sampai 128 karakter.")
		return
	}
	hash, err := authn.HashPassword(req.NewPassword)
	if err != nil {
		s.internalError(w, r, "reset-password: hash", err)
		return
	}
	ctx := r.Context()
	outcome := codeBad
	err = s.db.InTx(ctx, func(tx *db.Tx) error {
		var idText string
		err := tx.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1 AND erased_at IS NULL FOR UPDATE`, email).Scan(&idText)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		uid := parseUUID(idText)
		if outcome, err = s.checkCode(ctx, tx, uid, purposeReset, req.Code); err != nil {
			return err
		}
		if outcome != codeOK {
			return nil
		}
		now := s.now()
		// OTP membuktikan kepemilikan kotak surat: email ikut terverifikasi.
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, token_version = token_version + 1,
			email_verified_at = COALESCE(email_verified_at, $3), failed_login_count = 0,
			failed_login_window_start = NULL, updated_at = $3 WHERE id = $1::uuid`, idText, hash, now); err != nil {
			return err
		}
		revoked, err := revokeAllSessions(ctx, tx, uid, now)
		if err != nil {
			return err
		}
		tx.Audit(userEntry(ctx, sourceCore, "auth.password.reset", uid, map[string]any{"sessions_revoked": revoked}))
		return nil
	})
	if err != nil {
		s.internalError(w, r, "reset-password", err)
		return
	}
	if outcome != codeOK {
		writeCodeOutcome(w, r, outcome)
		return
	}
	httpx.JSON(w, http.StatusOK, messageBody{Message: "Kata sandi Anda sudah diganti. Silakan masuk dengan kata sandi baru."})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	ctx := r.Context()
	email, ok := NormalizeEmail(req.Email)
	if !ok || req.Password == "" || len(req.Password) > 4*maxPasswordLen {
		authn.DummyVerify(req.Password)
		httpx.Problem(w, r, http.StatusUnauthorized, "INVALID_CREDENTIALS", msgLoginFailed)
		return
	}
	var (
		idText      string
		hash        *string
		verified    bool
		erased      bool
		failures    int
		windowStart *time.Time
	)
	err := s.db.Pool.QueryRow(ctx, `SELECT id::text, password_hash, email_verified_at IS NOT NULL, erased_at IS NOT NULL,
		failed_login_count, failed_login_window_start FROM users WHERE email = $1`, email).
		Scan(&idText, &hash, &verified, &erased, &failures, &windowStart)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.internalError(w, r, "login: lookup", err)
		return
	}
	if errors.Is(err, pgx.ErrNoRows) || hash == nil || erased {
		authn.DummyVerify(req.Password)
		e := entry(ctx, sourceCore, "auth.login.failed")
		e.Details = map[string]any{"reason": "unknown_or_passwordless"}
		if err == nil {
			uid := parseUUID(idText)
			e.SubjectUserID = &uid
		}
		s.auditStandalone(ctx, e)
		httpx.Problem(w, r, http.StatusUnauthorized, "INVALID_CREDENTIALS", msgLoginFailed)
		return
	}
	uid := parseUUID(idText)
	now := s.now()
	if windowStart != nil && now.Sub(*windowStart) < LoginWindow && failures >= LoginMaxFailures {
		s.auditStandalone(ctx, userEntry(ctx, sourceCore, "auth.login.throttled", uid, nil))
		w.Header().Set("Retry-After", "900")
		httpx.Problem(w, r, http.StatusTooManyRequests, "LOGIN_THROTTLED", "Terlalu banyak percobaan masuk. Silakan coba lagi dalam 15 menit atau atur ulang kata sandi.")
		return
	}
	match, err := authn.VerifyPassword(req.Password, *hash)
	if err != nil || !match {
		if _, err := s.db.Pool.Exec(ctx, `UPDATE users SET
			failed_login_count = CASE WHEN failed_login_window_start IS NULL OR failed_login_window_start <= $2 THEN 1 ELSE failed_login_count + 1 END,
			failed_login_window_start = CASE WHEN failed_login_window_start IS NULL OR failed_login_window_start <= $2 THEN $3 ELSE failed_login_window_start END
			WHERE id = $1::uuid`, idText, now.Add(-LoginWindow), now); err != nil {
			s.internalError(w, r, "login: throttle", err)
			return
		}
		s.auditStandalone(ctx, userEntry(ctx, sourceCore, "auth.login.failed", uid, map[string]any{"reason": "bad_password"}))
		httpx.Problem(w, r, http.StatusUnauthorized, "INVALID_CREDENTIALS", msgLoginFailed)
		return
	}
	if !verified {
		s.auditStandalone(ctx, userEntry(ctx, sourceCore, "auth.login.unverified", uid, nil))
		httpx.Problem(w, r, http.StatusForbidden, "EMAIL_NOT_VERIFIED", "Email Anda belum diverifikasi. Masukkan kode yang kami kirim ke email Anda, atau minta kode baru.")
		return
	}
	var sess session
	err = s.db.InTx(ctx, func(tx *db.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET failed_login_count = 0, failed_login_window_start = NULL WHERE id = $1::uuid`, idText); err != nil {
			return err
		}
		var err error
		if sess, err = s.startSession(ctx, tx, uid); err != nil {
			return err
		}
		tx.Audit(userEntry(ctx, sourceCore, "auth.login", uid, map[string]any{"method": "password", "family": sess.family.String()}))
		return nil
	})
	if err != nil {
		s.internalError(w, r, "login: session", err)
		return
	}
	s.writeTokenResponse(w, r, sess)
}
