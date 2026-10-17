package authn

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Principal adalah pengguna terautentikasi untuk request ini.
type Principal struct {
	UserID   uuid.UUID
	Email    string
	Role     string
	Verified bool
	IsAdmin  bool
	// AuthMethod adalah klaim am access token (MethodPassword, MethodGoogle, atau "").
	AuthMethod string
}

// PrincipalLoader memuat user per request (cek tv, status, admin efektif).
// Diimplementasi paket auth (A2-auth). Kembalikan ErrInvalidToken bila tv
// tidak cocok atau akun nonaktif. Metode masuk sesi tersedia lewat
// AuthMethodFrom(ctx).
type PrincipalLoader interface {
	LoadPrincipal(ctx context.Context, userID uuid.UUID, tv int) (*Principal, error)
}

// OrgMembership memeriksa keanggotaan org. Diimplementasi paket org.
type OrgMembership interface {
	IsMember(ctx context.Context, orgID, userID uuid.UUID) (bool, error)
}

// OrgRoleResolver (opsional) memberi peran anggota (BL-60). member true dan
// role "" berarti admin efektif non-anggota (aksesnya sudah diaudit).
// Implementasi OrgMembership tanpa antarmuka ini diperlakukan sebagai ketua
// (dipakai fake di tes lama).
type OrgRoleResolver interface {
	MemberRole(ctx context.Context, orgID, userID uuid.UUID) (role string, member bool, err error)
}

type ctxKey int

const (
	ctxKeyPrincipal ctxKey = iota + 1
	ctxKeyAuthMethod
)

// WithAuthMethod menyimpan metode masuk sesi (klaim am) di context; dibaca
// PrincipalLoader untuk kebijakan ADMIN_REQUIRE_GOOGLE.
func WithAuthMethod(ctx context.Context, method string) context.Context {
	return context.WithValue(ctx, ctxKeyAuthMethod, method)
}

// AuthMethodFrom mengambil metode masuk sesi ("" bila tidak ada).
func AuthMethodFrom(ctx context.Context) string {
	m, _ := ctx.Value(ctxKeyAuthMethod).(string)
	return m
}

// WithPrincipal menyimpan principal di context (dipakai middleware dan tes).
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	actor := reqctx.Actor{Type: "user", ID: p.UserID.String()}
	if p.IsAdmin {
		actor.Type = "admin"
	}
	return reqctx.WithActor(context.WithValue(ctx, ctxKeyPrincipal, p), actor)
}

// PrincipalFrom mengambil principal dari context.
func PrincipalFrom(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(ctxKeyPrincipal).(*Principal)
	return p, ok && p != nil
}

// Authenticate membaca "Authorization: Bearer <jwt>". Tanpa header, request
// diteruskan tanpa principal (guard policy yang menolak). Token tidak valid
// atau tv tidak cocok menghasilkan 401.
func Authenticate(iss *Issuer, loader PrincipalLoader) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if h == "" {
				next.ServeHTTP(w, r)
				return
			}
			scheme, tok, ok := strings.Cut(h, " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(tok) == "" {
				unauthorized(w, r)
				return
			}
			t, err := iss.ParseToken(strings.TrimSpace(tok))
			if err != nil {
				unauthorized(w, r)
				return
			}
			ctx := WithAuthMethod(r.Context(), t.AuthMethod)
			p, err := loader.LoadPrincipal(ctx, t.UserID, t.TV)
			if err != nil || p == nil {
				if err != nil && !errors.Is(err, ErrInvalidToken) {
					httpx.Problem(w, r, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Layanan sedang sibuk. Silakan coba lagi.")
					return
				}
				unauthorized(w, r)
				return
			}
			if p.AuthMethod == "" {
				p.AuthMethod = t.AuthMethod
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(ctx, p)))
		})
	}
}

func unauthorized(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("WWW-Authenticate", `Bearer`)
	httpx.Problem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Sesi Anda tidak valid atau sudah berakhir. Silakan masuk kembali.")
}

// RequireAuth (policy Participant) menolak request tanpa principal.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := PrincipalFrom(r.Context()); !ok {
			unauthorized(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireAdmin (policy Admin) hanya meloloskan admin efektif.
func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := PrincipalFrom(r.Context())
		if !ok {
			unauthorized(w, r)
			return
		}
		if !p.IsAdmin {
			httpx.Problem(w, r, http.StatusForbidden, "FORBIDDEN", "Anda tidak memiliki akses ke halaman ini.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// OrgParam adalah nama URL param org yang dibaca RequireOrgMember.
const OrgParam = "orgID"

// RequireOrgMember (policy OrgMember) meloloskan anggota org pada URL param
// {orgID}. Non-anggota mendapat 404 agar keberadaan org tidak bocor. Peran
// anggota disimpan sebagai httpx.OrgAccess untuk pemeriksa peran (HandleOrg).
func RequireOrgMember(m OrgMembership) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFrom(r.Context())
			if !ok {
				unauthorized(w, r)
				return
			}
			orgID, err := uuid.Parse(chi.URLParam(r, OrgParam))
			if err != nil {
				httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
				return
			}
			var role string
			var member bool
			if rr, ok := m.(OrgRoleResolver); ok {
				role, member, err = rr.MemberRole(r.Context(), orgID, p.UserID)
			} else {
				member, err = m.IsMember(r.Context(), orgID, p.UserID)
				role = string(httpx.RoleKetua)
			}
			if err != nil {
				httpx.Problem(w, r, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Layanan sedang sibuk. Silakan coba lagi.")
				return
			}
			if !member {
				httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
				return
			}
			parsed, known := httpx.ParseRole(role)
			access := httpx.OrgAccess{Role: parsed, Member: known, Admin: p.IsAdmin}
			next.ServeHTTP(w, r.WithContext(httpx.WithOrgAccess(r.Context(), access)))
		})
	}
}

// Cookie refresh token: __Host-ebh_rt di https, ebh_rt di http (dev).
type Cookies struct {
	Secure bool
}

// RefreshCookieName mengembalikan nama cookie refresh token.
func (c Cookies) RefreshCookieName() string {
	if c.Secure {
		return "__Host-ebh_rt"
	}
	return "ebh_rt"
}

// SetRefresh menulis cookie refresh (HttpOnly, SameSite=Lax, Path=/).
func (c Cookies) SetRefresh(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     c.RefreshCookieName(),
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   c.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearRefresh menghapus cookie refresh.
func (c Cookies) ClearRefresh(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     c.RefreshCookieName(),
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   c.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ReadRefresh membaca token dari cookie refresh ("" bila tidak ada).
func (c Cookies) ReadRefresh(r *http.Request) string {
	ck, err := r.Cookie(c.RefreshCookieName())
	if err != nil {
		return ""
	}
	return ck.Value
}

// Guards membangun guard httpx untuk policy yang butuh autentikasi.
// Internal ditolak di API publik (404); rute internal dilayani listener lain.
func Guards(m OrgMembership) map[httpx.Policy]httpx.Guard {
	g := map[httpx.Policy]httpx.Guard{
		httpx.Participant: RequireAuth,
		httpx.Admin:       RequireAdmin,
		httpx.Internal: func(http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Alamat yang Anda minta tidak ditemukan.")
			})
		},
	}
	if m != nil {
		g[httpx.OrgMember] = RequireOrgMember(m)
	} else {
		// Belum di-wire (A2-auth): tolak agar tidak terbuka tanpa sengaja.
		g[httpx.OrgMember] = func(http.Handler) http.Handler {
			return RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				httpx.Problem(w, r, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Layanan sedang sibuk. Silakan coba lagi.")
			}))
		}
	}
	return g
}
