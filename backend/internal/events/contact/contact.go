// Package contact: kontak panitia yang tampil ke peserta (BL-29). Event boleh
// punya narahubung sendiri; bila kosong, kontak org dipakai. Paket daun tanpa
// dependensi internal agar bisa dipakai events, regview (data tiket), dan
// mailer (Reply-To) tanpa siklus impor.
package contact

import (
	"context"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// Batas panjang (rune/byte) yang sama dengan CHECK migrasi 00110.
const (
	NameMin      = 2
	NameMax      = 80
	EmailMax     = 254
	GroupLinkMax = 300
)

// Fields adalah empat kolom kontak di tabel events atau organizations
// (contact_name, contact_whatsapp, contact_email, group_link). nil = kosong.
type Fields struct {
	Name      *string
	WhatsApp  *string
	Email     *string
	GroupLink *string
}

// IsZero bernilai true bila keempat kolom kosong.
func (f Fields) IsZero() bool {
	return f.Name == nil && f.WhatsApp == nil && f.Email == nil && f.GroupLink == nil
}

func (f Fields) hasPerson() bool { return f.Name != nil || f.WhatsApp != nil || f.Email != nil }

// Contact adalah kontak terselesaikan (skema EventContact).
type Contact struct {
	Name        *string `json:"name"`
	WhatsApp    *string `json:"whatsapp"`     // E.164, mis. +6281234567890
	WhatsAppURL *string `json:"whatsapp_url"` // https://wa.me/6281234567890
	Email       *string `json:"email"`
	GroupLink   *string `json:"group_link"`
}

// Resolve menggabungkan kontak event dan org. Narahubung (nama, WhatsApp,
// email) diambil utuh dari event bila salah satunya terisi, selain itu dari
// org; tidak dicampur agar nama dan nomor selalu milik orang yang sama.
// Tautan grup memakai milik event, lalu milik org. nil bila semuanya kosong.
func Resolve(event, org Fields) *Contact {
	src := event
	if !event.hasPerson() {
		src = org
	}
	c := &Contact{Name: src.Name, WhatsApp: src.WhatsApp, Email: src.Email, GroupLink: event.GroupLink}
	if c.GroupLink == nil {
		c.GroupLink = org.GroupLink
	}
	if c.WhatsApp != nil {
		u := "https://wa.me/" + strings.TrimPrefix(*c.WhatsApp, "+")
		c.WhatsAppURL = &u
	}
	if c.Name == nil && c.WhatsApp == nil && c.Email == nil && c.GroupLink == nil {
		return nil
	}
	return c
}

// Columns mengembalikan delapan kolom kontak (event lalu org) untuk SELECT,
// mis. Columns("e", "o"); pasangannya Dest.
func Columns(eventAlias, orgAlias string) string {
	col := func(a string) string {
		return a + ".contact_name, " + a + ".contact_whatsapp, " + a + ".contact_email, " + a + ".group_link"
	}
	return col(eventAlias) + ", " + col(orgAlias)
}

// Dest mengembalikan tujuan Scan untuk Columns, berurutan.
func Dest(event, org *Fields) []any {
	return []any{&event.Name, &event.WhatsApp, &event.Email, &event.GroupLink,
		&org.Name, &org.WhatsApp, &org.Email, &org.GroupLink}
}

// Querier dipenuhi *pgxpool.Pool, pgx.Tx, dan *db.Tx.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Load membaca kontak terselesaikan satu event (mis. untuk Reply-To email atau
// data tiket). Event tidak ada: pgx.ErrNoRows. Kontak kosong: (nil, nil).
func Load(ctx context.Context, q Querier, eventID string) (*Contact, error) {
	var ev, org Fields
	err := q.QueryRow(ctx, `SELECT `+Columns("e", "o")+`
		FROM events e JOIN organizations o ON o.id = e.org_id WHERE e.id = $1::uuid`, eventID).Scan(Dest(&ev, &org)...)
	if err != nil {
		return nil, err
	}
	return Resolve(ev, org), nil
}

// NormalizeName merapikan spasi nama narahubung; 2 sampai 80 karakter tanpa
// karakter kontrol atau format (mis. zero-width).
func NormalizeName(s string) (string, bool) {
	if !utf8.ValidString(s) {
		return "", false
	}
	s = strings.Join(strings.Fields(s), " ")
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return "", false
		}
	}
	if n := utf8.RuneCountInString(s); n < NameMin || n > NameMax {
		return "", false
	}
	return s, true
}

// nsnRe: nomor seluler Indonesia tanpa awalan (8xx…, total 9 sampai 12 digit).
var nsnRe = regexp.MustCompile(`^8[0-9]{8,11}$`)

// NormalizeWhatsApp menormalkan nomor WhatsApp seluler Indonesia ke E.164
// (+628…). Menerima 08…, 628…, atau +628…, boleh berisi spasi, titik, tanda
// hubung, atau kurung.
func NormalizeWhatsApp(s string) (string, bool) {
	s = strings.TrimSpace(s)
	plus := strings.HasPrefix(s, "+")
	var b strings.Builder
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
		case r == ' ' || r == '-' || r == '.' || r == '(' || r == ')':
		default:
			return "", false
		}
	}
	d := b.String()
	switch {
	case strings.HasPrefix(d, "62"):
		d = d[2:]
	case strings.HasPrefix(d, "0") && !plus:
		d = d[1:]
	default:
		return "", false
	}
	if !nsnRe.MatchString(d) {
		return "", false
	}
	return "+62" + d, true
}

// NormalizeEmail memeriksa alamat email polos (tanpa nama tampilan), maksimal
// 254 karakter, dengan domain bertitik.
func NormalizeEmail(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) < 3 || len(s) > EmailMax || strings.ContainsAny(s, " \t\r\n<>") {
		return "", false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Name != "" || a.Address != s {
		return "", false
	}
	at := strings.LastIndexByte(s, '@')
	if at < 1 {
		return "", false
	}
	domain := s[at+1:]
	if !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", false
	}
	return s, true
}

// NormalizeGroupLink memeriksa tautan grup (WhatsApp, Telegram, dan lainnya):
// wajib https:// dengan host bertitik, tanpa kredensial, maksimal 300 karakter.
func NormalizeGroupLink(s string) (string, bool) {
	s = strings.TrimSpace(s)
	const scheme = "https://"
	if len(s) <= len(scheme) || len(s) > GroupLinkMax || !strings.EqualFold(s[:len(scheme)], scheme) {
		return "", false
	}
	s = scheme + s[len(scheme):]
	if strings.ContainsAny(s, " \t\r\n<>\"'`\\") {
		return "", false
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" {
		return "", false
	}
	h := u.Hostname()
	if h == "" || !strings.Contains(h, ".") || strings.HasPrefix(h, ".") || strings.HasSuffix(h, ".") {
		return "", false
	}
	return s, true
}
