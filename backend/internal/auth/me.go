package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

// membershipView mengikuti skema Membership.
type membershipView struct {
	OrgID   string    `json:"org_id"`
	OrgSlug string    `json:"org_slug"`
	OrgName string    `json:"org_name"`
	Role    string    `json:"role"`
	AddedAt time.Time `json:"added_at"`
}

// meResponse mengikuti skema Me (User + is_admin, memberships, consents).
type meResponse struct {
	ID            string           `json:"id"`
	Email         string           `json:"email"`
	FullName      string           `json:"full_name"`
	NPM           *string          `json:"npm"`
	Role          string           `json:"role"`
	EmailVerified bool             `json:"email_verified"`
	HasPassword   bool             `json:"has_password"`
	GoogleLinked  bool             `json:"google_linked"`
	IsDemo        bool             `json:"is_demo"`
	CreatedAt     time.Time        `json:"created_at"`
	ErasedAt      *time.Time       `json:"erased_at"`
	IsAdmin       bool             `json:"is_admin"`
	Memberships   []membershipView `json:"memberships"`
	Consents      []ConsentView    `json:"consents"`
	// PrivacyConsentRequired: belum ada persetujuan aktif untuk pemberitahuan
	// privasi yang berlaku (mis. akun dari login Google pertama, atau versi baru).
	PrivacyConsentRequired bool `json:"privacy_consent_required"`
	// AdultConfirmationRequired: akun belum menyatakan usia >= 18 tahun atau menikah.
	AdultConfirmationRequired bool `json:"adult_confirmation_required"`
	// ActivePrivacyNoticeVersion: versi yang berlaku sekarang (null bila belum ada).
	ActivePrivacyNoticeVersion *string `json:"active_privacy_notice_version"`
	// AdminRequiresGoogle: email ada di ADMIN_EMAILS tetapi peran admin tidak
	// aktif karena ADMIN_REQUIRE_GOOGLE dan sesi ini bukan hasil login Google.
	AdminRequiresGoogle bool `json:"admin_requires_google"`
}

var errUserNotFound = errors.New("pengguna tidak ditemukan")

// effectiveAdmin: email di ADMIN_EMAILS dan terverifikasi; bila requireGoogle,
// hanya pada sesi hasil login Google (klaim am).
func effectiveAdmin(admins []string, email string, verified, requireGoogle bool, method string) bool {
	return IsAdminEmail(admins, email, verified) && (!requireGoogle || method == authn.MethodGoogle)
}

// privacyConsentRequired bernilai true bila baris consent privacy_notice
// terbaru (rows urut waktu naik) bukan persetujuan aktif untuk versi active.
func privacyConsentRequired(rows []ConsentRow, active string) bool {
	if active == "" {
		return false
	}
	var latest *ConsentRow
	for i := range rows {
		if rows[i].Purpose == PurposePrivacyNotice {
			latest = &rows[i]
		}
	}
	return latest == nil || !latest.Granted || latest.Version != active
}

// activeNoticeSQL memilih versi pemberitahuan privasi yang berlaku pada waktu $1;
// sama dengan aturan pendaftaran event (registration.create).
const activeNoticeSQL = `SELECT version FROM privacy_notices WHERE effective_at <= $1
	ORDER BY effective_at DESC, created_at DESC LIMIT 1`

// loadMe memuat profil lengkap beserta token_version. Peran yang dilaporkan
// adalah peran efektif untuk sesi dengan metode masuk method (admin hanya bila
// email di ADMIN_EMAILS dan terverifikasi, serta sesi Google bila ADMIN_REQUIRE_GOOGLE).
func (s *Service) loadMe(ctx context.Context, q querier, userID uuid.UUID, method string) (meResponse, int, error) {
	var m meResponse
	var tv int
	var verifiedAt *time.Time
	var adultConfirmed bool
	err := q.QueryRow(ctx, `SELECT u.id::text, u.email::text, u.full_name, u.npm, u.email_verified_at,
		u.password_hash IS NOT NULL,
		EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id AND i.provider = 'google'),
		u.is_demo, u.created_at, u.erased_at, u.token_version, u.adult_confirmed_at IS NOT NULL
		FROM users u WHERE u.id = $1::uuid`, userID.String()).
		Scan(&m.ID, &m.Email, &m.FullName, &m.NPM, &verifiedAt, &m.HasPassword, &m.GoogleLinked,
			&m.IsDemo, &m.CreatedAt, &m.ErasedAt, &tv, &adultConfirmed)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, 0, errUserNotFound
	}
	if err != nil {
		return m, 0, err
	}
	m.EmailVerified = verifiedAt != nil
	m.IsAdmin = effectiveAdmin(s.cfg.AdminEmails, m.Email, m.EmailVerified, s.cfg.AdminRequireGoogle, method)
	m.AdminRequiresGoogle = !m.IsAdmin && IsAdminEmail(s.cfg.AdminEmails, m.Email, m.EmailVerified)
	m.AdultConfirmationRequired = !adultConfirmed
	m.Role = "participant"
	if m.IsAdmin {
		m.Role = "admin"
	}
	var active string
	if err := q.QueryRow(ctx, activeNoticeSQL, s.now()).Scan(&active); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return m, 0, err
	}
	if active != "" {
		m.ActivePrivacyNoticeVersion = &active
	}
	m.Memberships = []membershipView{}
	rows, err := q.Query(ctx, `SELECT o.id::text, o.slug::text, o.name, om.role, om.added_at
		FROM org_members om JOIN organizations o ON o.id = om.org_id
		WHERE om.user_id = $1::uuid ORDER BY o.name`, userID.String())
	if err != nil {
		return m, 0, err
	}
	for rows.Next() {
		var v membershipView
		if err := rows.Scan(&v.OrgID, &v.OrgSlug, &v.OrgName, &v.Role, &v.AddedAt); err != nil {
			rows.Close()
			return m, 0, err
		}
		m.Memberships = append(m.Memberships, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return m, 0, err
	}
	cs, err := loadConsents(ctx, q, userID)
	if err != nil {
		return m, 0, err
	}
	m.Consents = FoldConsents(cs)
	m.PrivacyConsentRequired = privacyConsentRequired(cs, active)
	return m, tv, nil
}

func loadConsents(ctx context.Context, q querier, userID uuid.UUID) ([]ConsentRow, error) {
	rows, err := q.Query(ctx, `SELECT purpose, granted, notice_version, created_at FROM consents
		WHERE user_id = $1::uuid ORDER BY created_at, id`, userID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConsentRow
	for rows.Next() {
		var c ConsentRow
		if err := rows.Scan(&c.Purpose, &c.Granted, &c.Version, &c.At); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) principal(w http.ResponseWriter, r *http.Request) (*authn.Principal, bool) {
	p, ok := authn.PrincipalFrom(r.Context())
	if !ok {
		httpx.Problem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Silakan masuk terlebih dahulu.")
	}
	return p, ok
}

func (s *Service) handleGetMe(w http.ResponseWriter, r *http.Request) {
	p, ok := s.principal(w, r)
	if !ok {
		return
	}
	me, _, err := s.loadMe(r.Context(), s.db.Pool, p.UserID, p.AuthMethod)
	if errors.Is(err, errUserNotFound) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Akun tidak ditemukan.")
		return
	}
	if err != nil {
		s.internalError(w, r, "me", err)
		return
	}
	httpx.JSON(w, http.StatusOK, me)
}

// optString membedakan field absen, null, dan berisi.
type optString struct {
	Set   bool
	Null  bool
	Value string
}

func (o *optString) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Null = true
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}

type meUpdate struct {
	FullName *string   `json:"full_name"`
	NPM      optString `json:"npm"`
}

func (s *Service) handlePatchMe(w http.ResponseWriter, r *http.Request) {
	p, ok := s.principal(w, r)
	if !ok {
		return
	}
	var req meUpdate
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	var fields []string
	var name, npm *string
	if req.FullName != nil {
		n, ok := CleanName(*req.FullName)
		if !ok {
			invalid(w, r, "Nama lengkap harus 2 sampai 120 karakter.")
			return
		}
		name = &n
		fields = append(fields, "full_name")
	}
	if req.NPM.Set {
		v := ""
		if !req.NPM.Null {
			var ok bool
			if v, ok = CleanNPM(req.NPM.Value); !ok {
				invalid(w, r, "NPM maksimal 20 karakter.")
				return
			}
		}
		npm = &v
		fields = append(fields, "npm")
	}
	ctx := r.Context()
	var me meResponse
	err := s.db.InTx(ctx, func(tx *db.Tx) error {
		if len(fields) > 0 {
			if _, err := tx.Exec(ctx, `UPDATE users SET
				full_name = COALESCE($2, full_name),
				npm = CASE WHEN $3::boolean THEN NULLIF($4, '') ELSE npm END,
				updated_at = $5 WHERE id = $1::uuid AND erased_at IS NULL`,
				p.UserID.String(), name, npm != nil, deref(npm), s.now()); err != nil {
				return err
			}
			tx.Audit(userEntry(ctx, sourceCore, "user.profile.updated", p.UserID, map[string]any{"fields": fields}))
		}
		var err error
		me, _, err = s.loadMe(ctx, tx, p.UserID, p.AuthMethod)
		return err
	})
	if errors.Is(err, errUserNotFound) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Akun tidak ditemukan.")
		return
	}
	if err != nil {
		s.internalError(w, r, "patch me", err)
		return
	}
	httpx.JSON(w, http.StatusOK, me)
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// handleWithdrawConsent menambah baris consents granted=false (append-only).
func (s *Service) handleWithdrawConsent(w http.ResponseWriter, r *http.Request) {
	p, ok := s.principal(w, r)
	if !ok {
		return
	}
	purpose := chi.URLParam(r, "purpose")
	if !KnownPurpose(purpose) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Jenis persetujuan tidak ditemukan.")
		return
	}
	ctx := r.Context()
	var (
		view     ConsentView
		conflict bool
	)
	err := s.db.InTx(ctx, func(tx *db.Tx) error {
		// Kunci baris user agar dua penarikan bersamaan tidak sama-sama lolos.
		var one int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM users WHERE id = $1::uuid FOR UPDATE`, p.UserID.String()).Scan(&one); err != nil {
			return err
		}
		var granted bool
		var version string
		err := tx.QueryRow(ctx, `SELECT granted, notice_version FROM consents
			WHERE user_id = $1::uuid AND purpose = $2 ORDER BY created_at DESC, id DESC LIMIT 1`,
			p.UserID.String(), purpose).Scan(&granted, &version)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !granted) {
			conflict = true
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version, created_at)
			VALUES ($1::uuid, $2, false, $3, $4)`, p.UserID.String(), purpose, version, s.now()); err != nil {
			return err
		}
		tx.Audit(userEntry(ctx, sourceCore, "consent.withdrawn", p.UserID, map[string]any{"purpose": purpose, "notice_version": version}))
		cs, err := loadConsents(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		for _, v := range FoldConsents(cs) {
			if v.Purpose == purpose {
				view = v
			}
		}
		return nil
	})
	if err != nil {
		s.internalError(w, r, "withdraw consent", err)
		return
	}
	if conflict {
		httpx.Problem(w, r, http.StatusConflict, "CONSENT_NOT_ACTIVE", "Persetujuan ini sudah ditarik atau belum pernah diberikan.")
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}

// Loader mengimplementasi authn.PrincipalLoader: memuat user per request
// untuk memeriksa token_version, status akun, dan admin efektif.
type Loader struct {
	q             querier
	admins        []string
	allowDemo     bool
	requireGoogle bool
}

// RequireGoogleForAdmin mengatur ADMIN_REQUIRE_GOOGLE: dengan true, peran admin
// hanya efektif bila access token berasal dari sesi login Google (klaim am).
func (l *Loader) RequireGoogleForAdmin(on bool) *Loader {
	l.requireGoogle = on
	return l
}

// NewLoader membuat Loader di atas pool aplikasi. Akun is_demo ditolak
// kecuali AllowDemo(true) (DEMO_MODE=true).
func NewLoader(pool *pgxpool.Pool, adminEmails []string) *Loader {
	return &Loader{q: pool, admins: adminEmails}
}

// AllowDemo mengatur apakah token akun is_demo diterima (DEMO_MODE). Dengan
// false, token akun demo yang masih beredar langsung tidak berlaku.
func (l *Loader) AllowDemo(on bool) *Loader {
	l.allowDemo = on
	return l
}

// LoadPrincipal mengembalikan authn.ErrInvalidToken bila user tidak ada,
// sudah dihapus, belum terverifikasi, tv tidak cocok (logout-all/reset), atau
// akun demo saat DEMO_MODE=false.
func (l *Loader) LoadPrincipal(ctx context.Context, userID uuid.UUID, tv int) (*authn.Principal, error) {
	var email string
	var verified, erased, demo bool
	var curTV int
	err := l.q.QueryRow(ctx, `SELECT email::text, email_verified_at IS NOT NULL, erased_at IS NOT NULL, is_demo, token_version
		FROM users WHERE id = $1::uuid`, userID.String()).Scan(&email, &verified, &erased, &demo, &curTV)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, authn.ErrInvalidToken
	}
	if err != nil {
		return nil, err
	}
	if erased || !verified || curTV != tv || (demo && !l.allowDemo) {
		return nil, authn.ErrInvalidToken
	}
	method := authn.AuthMethodFrom(ctx)
	p := &authn.Principal{UserID: userID, Email: email, Role: "participant", Verified: verified, AuthMethod: method}
	if effectiveAdmin(l.admins, email, verified, l.requireGoogle, method) {
		p.IsAdmin, p.Role = true, "admin"
	}
	return p, nil
}
