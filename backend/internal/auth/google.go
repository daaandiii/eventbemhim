package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

const (
	sourceGoogle    = "google-oidc"
	callbackPath    = "/api/v1/auth/google/callback"
	loginErrorPath  = "/login?error="
	maxOAuthCookie  = 4096
	providerGoogle  = "google"
	oauthCookieHost = "__Host-ebh_oauth"
	oauthCookieDev  = "ebh_oauth"
)

// googleClient memegang provider OIDC yang di-lazy-init (galat tidak di-cache).
type googleClient struct {
	issuer       string
	clientID     string
	clientSecret string
	redirectURL  string
	http         *http.Client

	mu       sync.Mutex
	provider *oidc.Provider
}

func newGoogleClient(cfg Config, hc *http.Client) *googleClient {
	return &googleClient{
		issuer:       cfg.GoogleIssuer,
		clientID:     cfg.GoogleClientID,
		clientSecret: cfg.GoogleClientSecret,
		redirectURL:  cfg.BaseURL.Abs(callbackPath),
		http:         hc,
	}
}

func (g *googleClient) ctx(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, g.http)
}

func (g *googleClient) get(ctx context.Context) (*oidc.Provider, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.provider != nil {
		return g.provider, nil
	}
	p, err := oidc.NewProvider(g.ctx(ctx), g.issuer)
	if err != nil {
		return nil, err
	}
	g.provider = p
	return p, nil
}

func (g *googleClient) oauth(p *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     g.clientID,
		ClientSecret: g.clientSecret,
		RedirectURL:  g.redirectURL,
		Endpoint:     p.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
	}
}

// oauthState disimpan terenkripsi (AES-GCM) di cookie OAuth selama 10 menit.
type oauthState struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	ReturnTo string `json:"r"`
	Expires  int64  `json:"e"`
}

func (s *Service) oauthCookieName() string {
	if s.cookies.Secure {
		return oauthCookieHost
	}
	return oauthCookieDev
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *Service) googleUnavailable(w http.ResponseWriter, r *http.Request) {
	httpx.Problem(w, r, http.StatusServiceUnavailable, "GOOGLE_UNAVAILABLE", "Masuk dengan Google sedang tidak tersedia. Silakan masuk dengan email dan kata sandi.")
}

// handleGoogleLogin menyetel cookie OAuth (state + nonce + PKCE verifier)
// lalu redirect ke Google dengan prompt=select_account.
func (s *Service) handleGoogleLogin(w http.ResponseWriter, r *http.Request) {
	if s.google == nil || s.sealer == nil {
		s.googleUnavailable(w, r)
		return
	}
	returnTo, ok := SafeReturnTo(r.URL.Query().Get("return_to"))
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_RETURN_TO", "Alamat tujuan setelah masuk tidak diizinkan.")
		return
	}
	p, err := s.google.get(r.Context())
	if err != nil {
		s.log.Warn("auth: provider OIDC tidak bisa dimuat", "error", err.Error())
		s.googleUnavailable(w, r)
		return
	}
	state, err := randomToken()
	if err != nil {
		s.internalError(w, r, "google: state", err)
		return
	}
	nonce, err := randomToken()
	if err != nil {
		s.internalError(w, r, "google: nonce", err)
		return
	}
	st := oauthState{State: state, Nonce: nonce, Verifier: oauth2.GenerateVerifier(), ReturnTo: returnTo,
		Expires: s.now().Add(OAuthCookieTTL).Unix()}
	sealed, err := s.sealer.Seal(s.oauthCookieName(), st)
	if err != nil {
		s.internalError(w, r, "google: seal", err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: s.oauthCookieName(), Value: sealed, Path: "/", MaxAge: int(OAuthCookieTTL / time.Second),
		HttpOnly: true, Secure: s.cookies.Secure, SameSite: http.SameSiteLaxMode,
	})
	authURL := s.google.oauth(p).AuthCodeURL(state,
		oidc.Nonce(nonce),
		oauth2.S256ChallengeOption(st.Verifier),
		oauth2.SetAuthURLParam("prompt", "select_account"),
	)
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s *Service) clearOAuthCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: s.oauthCookieName(), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.cookies.Secure, SameSite: http.SameSiteLaxMode,
	})
}

func (s *Service) redirectLoginError(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, s.cfg.BaseURL.Abs(loginErrorPath+url.QueryEscape(code)), http.StatusFound)
}

// googleClaims adalah klaim id_token yang dipakai (picture sengaja tidak disimpan).
type googleClaims struct {
	Email         string `json:"email"`
	EmailVerified any    `json:"email_verified"`
	Name          string `json:"name"`
	HD            string `json:"hd"`
}

func (c googleClaims) verified() bool {
	switch v := c.EmailVerified.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(v, "true")
	}
	return false
}

// GoogleIdentity adalah identitas hasil verifikasi id_token.
type GoogleIdentity struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	HD            string
}

func (s *Service) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	if s.google == nil || s.sealer == nil {
		s.googleUnavailable(w, r)
		return
	}
	ctx := r.Context()
	q := r.URL.Query()
	ck, err := r.Cookie(s.oauthCookieName())
	s.clearOAuthCookie(w) // sekali pakai
	var st oauthState
	if err != nil || len(ck.Value) > maxOAuthCookie || s.sealer.Open(s.oauthCookieName(), ck.Value, &st) != nil ||
		s.now().Unix() > st.Expires || st.State == "" {
		s.auditStandalone(ctx, withDetails(entry(ctx, sourceGoogle, "auth.google.rejected"), map[string]any{"reason": "state_cookie"}))
		s.redirectLoginError(w, r, "google_state")
		return
	}
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(st.State)) != 1 {
		s.auditStandalone(ctx, withDetails(entry(ctx, sourceGoogle, "auth.google.rejected"), map[string]any{"reason": "state_mismatch"}))
		s.redirectLoginError(w, r, "google_state")
		return
	}
	if q.Get("error") != "" || q.Get("code") == "" {
		s.redirectLoginError(w, r, "google_cancelled")
		return
	}
	ident, err := s.exchangeGoogle(ctx, q.Get("code"), st)
	if err != nil {
		s.log.Warn("auth: verifikasi Google gagal", "error", err.Error())
		s.auditStandalone(ctx, withDetails(entry(ctx, sourceGoogle, "auth.google.rejected"), map[string]any{"reason": "token_invalid"}))
		s.redirectLoginError(w, r, "google_failed")
		return
	}
	sess, reject, err := s.applyGoogleLogin(ctx, ident, s.cookies.ReadRefresh(r))
	if err != nil {
		s.internalError(w, r, "google: login", err)
		return
	}
	if reject != "" {
		s.redirectLoginError(w, r, reject)
		return
	}
	s.cookies.SetRefresh(w, sess.token, sess.expires)
	http.Redirect(w, r, s.cfg.BaseURL.Abs(st.ReturnTo), http.StatusFound)
}

func withDetails(e auditEntry, d map[string]any) auditEntry {
	e.Details = d
	return e
}

// exchangeGoogle menukar code (PKCE), memverifikasi id_token (issuer,
// audience, tanda tangan, exp) dan nonce secara manual.
func (s *Service) exchangeGoogle(ctx context.Context, code string, st oauthState) (GoogleIdentity, error) {
	p, err := s.google.get(ctx)
	if err != nil {
		return GoogleIdentity{}, err
	}
	tok, err := s.google.oauth(p).Exchange(s.google.ctx(ctx), code, oauth2.VerifierOption(st.Verifier))
	if err != nil {
		return GoogleIdentity{}, fmt.Errorf("exchange: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok || raw == "" {
		return GoogleIdentity{}, errors.New("id_token tidak ada")
	}
	idt, err := p.Verifier(&oidc.Config{ClientID: s.google.clientID}).Verify(s.google.ctx(ctx), raw)
	if err != nil {
		return GoogleIdentity{}, fmt.Errorf("verify: %w", err)
	}
	// go-oidc tidak memeriksa nonce: wajib dicek manual.
	if subtle.ConstantTimeCompare([]byte(idt.Nonce), []byte(st.Nonce)) != 1 {
		return GoogleIdentity{}, errors.New("nonce tidak cocok")
	}
	var c googleClaims
	if err := idt.Claims(&c); err != nil {
		return GoogleIdentity{}, fmt.Errorf("claims: %w", err)
	}
	email, ok := NormalizeEmail(c.Email)
	if !ok || idt.Subject == "" {
		return GoogleIdentity{}, errors.New("klaim email/sub tidak valid")
	}
	return GoogleIdentity{Subject: idt.Subject, Email: email, EmailVerified: c.verified(), Name: c.Name, HD: c.HD}, nil
}

// LinkAction adalah keputusan kebijakan penautan akun Google (§8.1).
type LinkAction int

const (
	ActLogin                  LinkAction = iota + 1 // sub sudah tertaut
	ActCreate                                       // email belum ada + email_verified
	ActLink                                         // tautkan ke akun yang sudah ada
	ActTakeover                                     // akun belum terverifikasi diambil alih
	ActRejectEmailUnverified                        // email_verified = false
	ActRejectNeedPassword                           // akun berpassword: login dengan password dulu
	ActRejectNotAuthoritative                       // Google tidak otoritatif atas email
	ActRejectOtherGoogle                            // akun sudah tertaut ke akun Google lain
	ActRejectErased                                 // akun sudah dihapus
)

// LinkInput adalah fakta yang dipakai DecideLink.
type LinkInput struct {
	EmailVerified bool
	Authoritative bool
	SubLinked     bool       // sub ini sudah tertaut ke suatu user
	Existing      *LinkUser  // user dengan email sama (nil bila tidak ada)
	SessionUser   *uuid.UUID // pemilik refresh cookie yang masih aktif
}

// LinkUser adalah ringkasan akun dengan email sama.
type LinkUser struct {
	ID          uuid.UUID
	Verified    bool
	HasPassword bool
	HasGoogle   bool
	Erased      bool
}

// DecideLink menerapkan tabel kebijakan penautan akun Google.
func DecideLink(in LinkInput) LinkAction {
	if !in.EmailVerified {
		return ActRejectEmailUnverified
	}
	if in.SubLinked {
		return ActLogin
	}
	u := in.Existing
	if u == nil {
		return ActCreate
	}
	if u.Erased {
		return ActRejectErased
	}
	if u.HasGoogle {
		return ActRejectOtherGoogle
	}
	sessionIsOwner := in.SessionUser != nil && *in.SessionUser == u.ID
	if !u.Verified {
		if in.Authoritative {
			return ActTakeover
		}
		return ActRejectNotAuthoritative
	}
	if u.HasPassword {
		if sessionIsOwner {
			return ActLink
		}
		return ActRejectNeedPassword
	}
	if in.Authoritative || sessionIsOwner {
		return ActLink
	}
	return ActRejectNotAuthoritative
}

// rejectCode memetakan keputusan tolak ke kode galat halaman /login.
func rejectCode(a LinkAction) string {
	switch a {
	case ActRejectEmailUnverified:
		return "google_email_unverified"
	case ActRejectNeedPassword:
		return "google_link_requires_password"
	case ActRejectNotAuthoritative:
		return "google_not_authoritative"
	case ActRejectOtherGoogle:
		return "google_other_account"
	case ActRejectErased:
		return "account_unavailable"
	}
	return "google_failed"
}

// googleTarget mengembalikan id user yang akan mendapat sesi dari keputusan
// penautan ("" untuk akun baru atau keputusan tolak).
func googleTarget(a LinkAction, linkedID, emailUserID string) string {
	switch a {
	case ActLogin:
		return linkedID
	case ActLink, ActTakeover:
		return emailUserID
	}
	return ""
}

var linkActionNames = map[LinkAction]string{
	ActLogin: "login", ActCreate: "create", ActLink: "link", ActTakeover: "takeover",
	ActRejectEmailUnverified: "email_unverified", ActRejectNeedPassword: "needs_password_login",
	ActRejectNotAuthoritative: "not_authoritative", ActRejectOtherGoogle: "other_google_account", ActRejectErased: "erased",
}

// applyGoogleLogin menjalankan kebijakan penautan dalam satu transaksi dan
// mengembalikan sesi baru, atau kode tolak.
func (s *Service) applyGoogleLogin(ctx context.Context, id GoogleIdentity, refreshCookie string) (session, string, error) {
	var sess session
	var reject string
	err := s.db.InTx(ctx, func(tx *db.Tx) error {
		now := s.now()
		in := LinkInput{EmailVerified: id.EmailVerified, Authoritative: GoogleAuthoritative(id.Email, id.EmailVerified, id.HD)}
		var linkedText string
		err := tx.QueryRow(ctx, `SELECT user_id::text FROM identities WHERE provider = $1 AND subject = $2 FOR UPDATE`,
			providerGoogle, id.Subject).Scan(&linkedText)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		default:
			in.SubLinked = true
		}
		var u LinkUser
		var uText string
		err = tx.QueryRow(ctx, `SELECT u.id::text, u.email_verified_at IS NOT NULL, u.password_hash IS NOT NULL,
			EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id AND i.provider = 'google'), u.erased_at IS NOT NULL
			FROM users u WHERE u.email = $1 FOR UPDATE`, id.Email).Scan(&uText, &u.Verified, &u.HasPassword, &u.HasGoogle, &u.Erased)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		default:
			u.ID = parseUUID(uText)
			in.Existing = &u
		}
		if refreshCookie != "" && len(refreshCookie) <= 128 {
			var sText string
			err := tx.QueryRow(ctx, `SELECT user_id::text FROM refresh_tokens
				WHERE hash = $1 AND revoked_at IS NULL AND expires_at > $2`, authn.HashRefreshToken(refreshCookie), now).Scan(&sText)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err == nil {
				sid := parseUUID(sText)
				in.SessionUser = &sid
			}
		}
		action := DecideLink(in)
		details := map[string]any{"decision": linkActionNames[action], "authoritative": in.Authoritative}
		// Kill-switch data demo (BL-13): akun is_demo tidak bisa masuk lewat Google
		// saat DEMO_MODE=false; kode tolak sama dengan akun yang tidak tersedia.
		if target := googleTarget(action, linkedText, uText); target != "" && !s.cfg.DemoMode {
			var demo bool
			if err := tx.QueryRow(ctx, `SELECT is_demo FROM users WHERE id = $1::uuid`, target).Scan(&demo); err != nil {
				return err
			}
			if demo {
				reject = rejectCode(ActRejectErased)
				details["reason"] = "demo_disabled"
				tx.Audit(withDetails(userEntry(ctx, sourceGoogle, "auth.google.rejected", parseUUID(target), nil), details))
				return nil
			}
		}
		var uid uuid.UUID
		switch action {
		case ActLogin:
			uid = parseUUID(linkedText)
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT erased_at IS NULL FROM users WHERE id = $1::uuid`, linkedText).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				reject = rejectCode(ActRejectErased)
				tx.Audit(withDetails(userEntry(ctx, sourceGoogle, "auth.google.rejected", uid, nil), details))
				return nil
			}
			if _, err := tx.Exec(ctx, `UPDATE identities SET last_login_at = $3, email = $4 WHERE provider = $1 AND subject = $2`,
				providerGoogle, id.Subject, now, id.Email); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE users SET email_verified_at = COALESCE(email_verified_at, $2) WHERE id = $1::uuid`, linkedText, now); err != nil {
				return err
			}
		case ActCreate:
			name, ok := CleanName(id.Name)
			if !ok {
				name = strings.SplitN(id.Email, "@", 2)[0]
				if n, ok := CleanName(name); ok {
					name = n
				} else {
					name = "Pengguna Google"
				}
			}
			var newText string
			if err := tx.QueryRow(ctx, `INSERT INTO users (email, full_name, created_via, email_verified_at, created_at, updated_at)
				VALUES ($1, $2, 'google', $3, $3, $3) RETURNING id::text`, id.Email, name, now).Scan(&newText); err != nil {
				return err
			}
			uid = parseUUID(newText)
			if err := s.insertIdentity(ctx, tx, uid, id, now); err != nil {
				return err
			}
			tx.Audit(withDetails(userEntry(ctx, sourceGoogle, "auth.register", uid, nil), map[string]any{"created_via": "google"}))
		case ActLink, ActTakeover:
			uid = u.ID
			if action == ActTakeover {
				// Akun belum terverifikasi dengan email sama: sandi dihapus, sesi dan OTP dicabut.
				// Konfirmasi usia dari pendaftar sebelumnya juga tidak berlaku (diminta ulang lewat /me).
				if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = NULL, email_verified_at = $2,
					token_version = token_version + 1, failed_login_count = 0, failed_login_window_start = NULL,
					adult_confirmed_at = NULL, updated_at = $2 WHERE id = $1::uuid`, uText, now); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `DELETE FROM login_throttle WHERE user_id = $1::uuid`, uText); err != nil {
					return err
				}
				n, err := revokeAllSessions(ctx, tx, uid, now)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE auth_codes SET used_at = $2, code_enc = NULL WHERE user_id = $1::uuid AND used_at IS NULL`, uText, now); err != nil {
					return err
				}
				// Profil dan consent diisi oleh pendaftar yang belum terbukti pemilik
				// email: nama diganti dari Google, NPM dikosongkan, consent ditarik.
				if name, ok := CleanName(id.Name); ok {
					if _, err := tx.Exec(ctx, `UPDATE users SET full_name = $2 WHERE id = $1::uuid`, uText, name); err != nil {
						return err
					}
				}
				if _, err := tx.Exec(ctx, `UPDATE users SET npm = NULL WHERE id = $1::uuid`, uText); err != nil {
					return err
				}
				withdrawn, err := withdrawAllConsents(ctx, tx, uid, now)
				if err != nil {
					return err
				}
				tx.Audit(withDetails(userEntry(ctx, sourceGoogle, "auth.google.takeover", uid, nil),
					map[string]any{"sessions_revoked": n, "consents_withdrawn": withdrawn}))
			} else if _, err := tx.Exec(ctx, `UPDATE users SET email_verified_at = COALESCE(email_verified_at, $2), updated_at = $2
				WHERE id = $1::uuid`, uText, now); err != nil {
				return err
			}
			if err := s.insertIdentity(ctx, tx, uid, id, now); err != nil {
				return err
			}
			if err := tx.Emit(outbox.Event{Type: outbox.AuthGoogleLinked, AggregateType: "user", AggregateID: uid.String(),
				Payload: map[string]any{"user_id": uid.String()}}); err != nil {
				return err
			}
			tx.Audit(withDetails(userEntry(ctx, sourceGoogle, "auth.google.linked", uid, nil), details))
		default:
			reject = rejectCode(action)
			e := entry(ctx, sourceGoogle, "auth.google.rejected")
			if in.Existing != nil {
				e = userEntry(ctx, sourceGoogle, "auth.google.rejected", in.Existing.ID, nil)
			}
			tx.Audit(withDetails(e, details))
			return nil
		}
		var err2 error
		if sess, err2 = s.startSession(ctx, tx, uid, authn.MethodGoogle); err2 != nil {
			return err2
		}
		// Peta baru: details di atas sudah dirujuk entri audit lain (diserialisasi saat flush).
		tx.Audit(withDetails(userEntry(ctx, sourceGoogle, "auth.login", uid, nil), map[string]any{
			"method": "google", "decision": linkActionNames[action], "family": sess.family.String(),
		}))
		return nil
	})
	if err != nil {
		return session{}, "", err
	}
	return sess, reject, nil
}

func (s *Service) insertIdentity(ctx context.Context, tx *db.Tx, userID uuid.UUID, id GoogleIdentity, now time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO identities (user_id, provider, subject, email, created_at, last_login_at)
		VALUES ($1::uuid, $2, $3, $4, $5, $5)`, userID.String(), providerGoogle, id.Subject, id.Email, now)
	return err
}

// withdrawAllConsents menambah baris granted=false untuk setiap purpose tingkat
// akun (privacy_notice, promotion, adult_confirmation) yang statusnya masih
// granted (append-only). Persetujuan per dokumen/pendaftaran (mis. terms S&K
// saat checkout) bukan persetujuan akun dan tidak disentuh. Mengembalikan daftar purpose.
func withdrawAllConsents(ctx context.Context, tx *db.Tx, userID uuid.UUID, now time.Time) ([]string, error) {
	rows, err := loadConsents(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	latest := map[string]ConsentRow{}
	var order []string
	for _, c := range rows {
		if !KnownPurpose(c.Purpose) && c.Purpose != PurposeAdultConfirmation {
			continue
		}
		if _, seen := latest[c.Purpose]; !seen {
			order = append(order, c.Purpose)
		}
		latest[c.Purpose] = c
	}
	var out []string
	for _, p := range order {
		c := latest[p]
		if !c.Granted {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version, created_at)
			VALUES ($1::uuid, $2, false, $3, $4)`, userID.String(), p, c.Version, now); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// handleGoogleUnlink memutus tautan Google; hanya bila akun punya kata sandi
// agar pengguna tidak terkunci dari akunnya sendiri.
func (s *Service) handleGoogleUnlink(w http.ResponseWriter, r *http.Request) {
	p, ok := s.principal(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var conflict string
	err := s.db.InTx(ctx, func(tx *db.Tx) error {
		var hasPassword bool
		if err := tx.QueryRow(ctx, `SELECT password_hash IS NOT NULL FROM users WHERE id = $1::uuid FOR UPDATE`,
			p.UserID.String()).Scan(&hasPassword); err != nil {
			return err
		}
		if !hasPassword {
			conflict = "Atur kata sandi terlebih dahulu lewat menu lupa kata sandi sebelum memutus tautan Google."
			return nil
		}
		tag, err := tx.Exec(ctx, `DELETE FROM identities WHERE user_id = $1::uuid AND provider = $2`, p.UserID.String(), providerGoogle)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			conflict = "Akun Anda tidak terhubung dengan Google."
			return nil
		}
		tx.Audit(userEntry(ctx, sourceGoogle, "auth.google.unlinked", p.UserID, nil))
		return nil
	})
	if err != nil {
		s.internalError(w, r, "google unlink", err)
		return
	}
	if conflict != "" {
		httpx.Problem(w, r, http.StatusConflict, "UNLINK_NOT_ALLOWED", conflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
