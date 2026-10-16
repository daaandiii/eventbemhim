package platform

import (
	"errors"
	"net/url"
	"strings"
)

// BaseURL adalah PUBLIC_BASE_URL yang sudah divalidasi. Semua URL absolut
// (redirect_uri Google, callback/return Tripay, isi email, QR /verify) wajib
// dibuat lewat Abs.
type BaseURL struct {
	u *url.URL
}

// ParseBaseURL memvalidasi PUBLIC_BASE_URL: skema http/https, ada host,
// tanpa query/fragment. Trailing slash dibuang.
func ParseBaseURL(raw string) (BaseURL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return BaseURL{}, errors.New("PUBLIC_BASE_URL kosong")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return BaseURL{}, errors.New("PUBLIC_BASE_URL tidak valid")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return BaseURL{}, errors.New("PUBLIC_BASE_URL harus berskema http atau https")
	}
	if u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return BaseURL{}, errors.New("PUBLIC_BASE_URL harus berupa origin tanpa userinfo, query, atau fragment")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return BaseURL{u: u}, nil
}

// String mengembalikan base URL tanpa trailing slash.
func (b BaseURL) String() string {
	if b.u == nil {
		return ""
	}
	return b.u.String()
}

// Secure bernilai true bila skema https; menentukan flag Secure cookie
// (tidak pernah dari r.TLS, Host, atau X-Forwarded-*).
func (b BaseURL) Secure() bool { return b.u != nil && b.u.Scheme == "https" }

// Abs menggabungkan base URL dengan path relatif (boleh berisi query).
// Contoh: Abs("/api/v1/auth/google/callback").
func (b BaseURL) Abs(p string) string {
	base := b.String()
	if p == "" {
		return base + "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return base + p
}
