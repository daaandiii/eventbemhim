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
)

// session adalah hasil penerbitan/rotasi refresh token.
type session struct {
	userID  uuid.UUID
	family  uuid.UUID
	token   string // "" = cookie tidak diganti (refresh paralel dalam ReuseWindow)
	expires time.Time
	method  string // metode masuk family (authn.MethodPassword/MethodGoogle; "" = family lama)
}

// refreshExpiry menghitung kedaluwarsa refresh token baru. Akun ADMIN_EMAILS
// terverifikasi memakai AdminRefreshTTL yang tidak bergeser saat rotasi (prev =
// kedaluwarsa token sebelumnya menjadi batas atas), akun lain RefreshTTL bergeser.
func (s *Service) refreshExpiry(ctx context.Context, tx *db.Tx, userID uuid.UUID, now time.Time, prev *time.Time) (time.Time, error) {
	var email string
	var verified bool
	if err := tx.QueryRow(ctx, `SELECT email::text, email_verified_at IS NOT NULL FROM users WHERE id = $1::uuid`,
		userID.String()).Scan(&email, &verified); err != nil {
		return time.Time{}, err
	}
	if !IsAdminEmail(s.cfg.AdminEmails, email, verified) {
		return now.Add(RefreshTTL), nil
	}
	exp := now.Add(s.cfg.adminRefreshTTL())
	if prev != nil && prev.Before(exp) {
		exp = *prev
	}
	return exp, nil
}

// issueRefresh menulis refresh token baru (hash sha256) pada family.
func (s *Service) issueRefresh(ctx context.Context, tx *db.Tx, userID, family uuid.UUID, method string, prev *time.Time) (string, uuid.UUID, time.Time, error) {
	token, hash, err := authn.NewRefreshToken()
	if err != nil {
		return "", uuid.Nil(), time.Time{}, err
	}
	id := uuid.NewV7()
	now := s.now()
	exp, err := s.refreshExpiry(ctx, tx, userID, now, prev)
	if err != nil {
		return "", uuid.Nil(), time.Time{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO refresh_tokens (id, user_id, family, hash, expires_at, created_at, auth_method)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, NULLIF($7, ''))`,
		id.String(), userID.String(), family.String(), hash, exp, now, method); err != nil {
		return "", uuid.Nil(), time.Time{}, err
	}
	return token, id, exp, nil
}

// startSession membuat family refresh token baru (login) dengan metode masuk.
func (s *Service) startSession(ctx context.Context, tx *db.Tx, userID uuid.UUID, method string) (session, error) {
	family := uuid.NewV7()
	token, _, exp, err := s.issueRefresh(ctx, tx, userID, family, method, nil)
	if err != nil {
		return session{}, err
	}
	return session{userID: userID, family: family, token: token, expires: exp, method: method}, nil
}

// revokeAllSessions mencabut semua family milik user; mengembalikan jumlah token.
func revokeAllSessions(ctx context.Context, tx *db.Tx, userID uuid.UUID, now time.Time) (int64, error) {
	tag, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = $2
		WHERE user_id = $1::uuid AND revoked_at IS NULL`, userID.String(), now)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

type tokenResponse struct {
	AccessToken string     `json:"access_token"`
	TokenType   string     `json:"token_type"`
	ExpiresIn   int        `json:"expires_in"`
	User        meResponse `json:"user"`
}

// writeTokenResponse menandatangani access token (tv terbaru, klaim am =
// metode masuk family), menyetel cookie refresh (bila ada token baru), dan
// menulis TokenResponse.
func (s *Service) writeTokenResponse(w http.ResponseWriter, r *http.Request, sess session) {
	ctx := r.Context()
	me, tv, err := s.loadMe(ctx, s.db.Pool, sess.userID, sess.method)
	if err != nil {
		s.internalError(w, r, "token: load me", err)
		return
	}
	access, _, err := s.jwt.SignSession(sess.userID, tv, sess.method)
	if err != nil {
		s.internalError(w, r, "token: sign", err)
		return
	}
	if sess.token != "" {
		s.cookies.SetRefresh(w, sess.token, sess.expires)
	}
	httpx.JSON(w, http.StatusOK, tokenResponse{
		AccessToken: access,
		TokenType:   "Bearer",
		ExpiresIn:   int(authn.AccessTTL / time.Second),
		User:        me,
	})
}

func (s *Service) refreshUnauthorized(w http.ResponseWriter, r *http.Request) {
	s.cookies.ClearRefresh(w)
	w.Header().Set("WWW-Authenticate", "Bearer")
	httpx.Problem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Sesi Anda sudah berakhir. Silakan masuk kembali.")
}

// handleRefresh merotasi refresh token. Token yang sudah dirotasi dan dipakai
// lagi dalam ReuseWindow dianggap refresh paralel (access token baru tanpa
// cookie baru); di luar jendela dianggap reuse: seluruh family dicabut.
func (s *Service) handleRefresh(w http.ResponseWriter, r *http.Request) {
	raw := s.cookies.ReadRefresh(r)
	if raw == "" || len(raw) > 128 {
		s.refreshUnauthorized(w, r)
		return
	}
	ctx := r.Context()
	hash := authn.HashRefreshToken(raw)
	var (
		sess    session
		ok      bool
		reused  bool
		reuseBy uuid.UUID
	)
	err := s.db.InTx(ctx, func(tx *db.Tx) error {
		var idText, userText, famText, method string
		var rotatedAt, revokedAt *time.Time
		var expiresAt time.Time
		err := tx.QueryRow(ctx, `SELECT id::text, user_id::text, family::text, rotated_at, revoked_at, expires_at,
			COALESCE(auth_method, '') FROM refresh_tokens WHERE hash = $1 FOR UPDATE`, hash).
			Scan(&idText, &userText, &famText, &rotatedAt, &revokedAt, &expiresAt, &method)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		now := s.now()
		if revokedAt != nil || !now.Before(expiresAt) {
			return nil
		}
		uid, fam := parseUUID(userText), parseUUID(famText)
		// Akun demo hanya aktif saat DEMO_MODE=true (kill-switch BL-13).
		var active bool
		if err := tx.QueryRow(ctx, `SELECT email_verified_at IS NOT NULL AND erased_at IS NULL AND (NOT is_demo OR $2)
			FROM users WHERE id = $1::uuid`, userText, s.cfg.DemoMode).Scan(&active); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		if !active {
			return nil
		}
		if rotatedAt != nil {
			if now.Sub(*rotatedAt) <= ReuseWindow {
				sess, ok = session{userID: uid, family: fam, method: method}, true
				return nil
			}
			tag, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = $2 WHERE family = $1::uuid AND revoked_at IS NULL`, famText, now)
			if err != nil {
				return err
			}
			reused, reuseBy = true, uid
			tx.Audit(userEntry(ctx, sourceCore, "auth.refresh.reuse_detected", uid, map[string]any{
				"family": famText, "tokens_revoked": tag.RowsAffected(), "rotated_seconds_ago": int(now.Sub(*rotatedAt) / time.Second),
			}))
			return nil
		}
		// Metode masuk ikut diwariskan; sesi admin tidak diperpanjang melewati token sebelumnya.
		token, newID, exp, err := s.issueRefresh(ctx, tx, uid, fam, method, &expiresAt)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET rotated_at = $2, replaced_by = $3::uuid WHERE id = $1::uuid`,
			idText, now, newID.String()); err != nil {
			return err
		}
		sess, ok = session{userID: uid, family: fam, token: token, expires: exp, method: method}, true
		return nil
	})
	if err != nil {
		s.internalError(w, r, "refresh", err)
		return
	}
	if reused {
		s.log.Warn("auth: reuse refresh token terdeteksi; family dicabut", "user_id", reuseBy.String())
	}
	if !ok {
		s.refreshUnauthorized(w, r)
		return
	}
	s.writeTokenResponse(w, r, sess)
}

// handleLogout mencabut family refresh token pada cookie (bila ada) dan
// menghapus cookie. Selalu 204.
func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	raw := s.cookies.ReadRefresh(r)
	if raw != "" && len(raw) <= 128 {
		ctx := r.Context()
		err := s.db.InTx(ctx, func(tx *db.Tx) error {
			var userText, famText string
			err := tx.QueryRow(ctx, `SELECT user_id::text, family::text FROM refresh_tokens WHERE hash = $1`,
				authn.HashRefreshToken(raw)).Scan(&userText, &famText)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = $2 WHERE family = $1::uuid AND revoked_at IS NULL`, famText, s.now())
			if err != nil {
				return err
			}
			if tag.RowsAffected() > 0 {
				tx.Audit(userEntry(ctx, sourceCore, "auth.logout", parseUUID(userText), map[string]any{"family": famText}))
			}
			return nil
		})
		if err != nil {
			s.internalError(w, r, "logout", err)
			return
		}
	}
	s.cookies.ClearRefresh(w)
	w.WriteHeader(http.StatusNoContent)
}

// handleLogoutAll mencabut semua family dan menaikkan token_version sehingga
// access token yang masih beredar langsung tidak berlaku.
func (s *Service) handleLogoutAll(w http.ResponseWriter, r *http.Request) {
	p, ok := authn.PrincipalFrom(r.Context())
	if !ok {
		httpx.Problem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Silakan masuk terlebih dahulu.")
		return
	}
	ctx := r.Context()
	err := s.db.InTx(ctx, func(tx *db.Tx) error {
		now := s.now()
		if _, err := tx.Exec(ctx, `UPDATE users SET token_version = token_version + 1, updated_at = $2 WHERE id = $1::uuid`,
			p.UserID.String(), now); err != nil {
			return err
		}
		n, err := revokeAllSessions(ctx, tx, p.UserID, now)
		if err != nil {
			return err
		}
		tx.Audit(userEntry(ctx, sourceCore, "auth.logout_all", p.UserID, map[string]any{"sessions_revoked": n}))
		return nil
	})
	if err != nil {
		s.internalError(w, r, "logout-all", err)
		return
	}
	s.cookies.ClearRefresh(w)
	w.WriteHeader(http.StatusNoContent)
}
