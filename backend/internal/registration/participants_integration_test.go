//go:build integration

package registration_test

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	_ "github.com/jackc/pgx/v5/stdlib" // driver database/sql "pgx" untuk goose
	"github.com/pressly/goose/v3"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/payment"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/registration"
	"github.com/daaandiii/eventbemhim/backend/migrations"
)

// Tes integrasi jalur E1 siap produksi: daftar peserta >50 dengan paginasi,
// pencarian nama/email/kode tiket, filter kehadiran (BL-17); ekspor CSV/JSON
// yang diaudit fail-closed (BL-18); dan kasus pengembalian dana di journey
// serta regview (BL-44, perluasan skenario PaidAfterExpired lewat mesin status
// paket payment yang asli).

func (e *env) raw(method, path string, user uuid.UUID) (int, []byte, http.Header) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/api/v1"+path, nil)
	if user != uuid.Nil() {
		req.Header.Set("X-Test-User", user.String())
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes(), rec.Header()
}

func (e *env) one(sql string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		e.t.Fatalf("query %q: %v", sql, err)
	}
	return s
}

// publishedEvent membuat event published lewat SQL (mulai 2 hari lagi).
func (e *env) publishedEvent(org uuid.UUID, slug string, capacity int, price int64, requiresNPM bool) string {
	e.t.Helper()
	return e.one(`INSERT INTO events (org_id, slug, title, status, starts_at, ends_at, capacity, price_idr, requires_npm, published_at)
		VALUES ($1::uuid, $2, $3, 'published', now() + interval '2 days', now() + interval '2 days 3 hours', $4, $5, $6, now())
		RETURNING id::text`, org.String(), slug, "Seminar "+slug, capacity, price, requiresNPM)
}

// pendingReg membuat registrasi pending_payment berbayar.
func (e *env) pendingReg(event string, org, user uuid.UUID) string {
	e.t.Helper()
	return e.one(`INSERT INTO registrations (event_id, org_id, user_id, status, hold_until, amount_idr)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'pending_payment', now() + interval '15 minutes', 25000) RETURNING id::text`,
		event, org.String(), user.String())
}

// unpaid membuat attempt UNPAID (Rp25.000 + biaya pelanggan Rp4.250); superseded
// untuk attempt lama yang sudah diganti metode.
func (e *env) unpaid(reg, event string, org uuid.UUID, superseded bool) (id, ref string) {
	e.t.Helper()
	ref = payment.NewMerchantRef()
	var sup any
	if superseded {
		sup = time.Now()
	}
	id = e.one(`INSERT INTO payments (registration_id, event_id, org_id, merchant_ref, method, status, amount, fee_customer,
			total_amount, expires_at, superseded_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 'BRIVA', 'UNPAID', 25000, 4250, 29250, now() + interval '1 hour', $5)
		RETURNING id::text`, reg, event, org.String(), ref, sup)
	return id, ref
}

func csvRecords(t *testing.T, body []byte) [][]string {
	t.Helper()
	s := string(body)
	if !strings.HasPrefix(s, "\xEF\xBB\xBF") {
		t.Fatalf("CSV tanpa BOM: %q", s[:min(len(s), 40)])
	}
	recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(s, "\xEF\xBB\xBF"))).ReadAll()
	if err != nil {
		t.Fatalf("CSV rusak: %v", err)
	}
	return recs
}

func colIndex(t *testing.T, header []string, name string) int {
	t.Helper()
	for i, h := range header {
		if h == name {
			return i
		}
	}
	t.Fatalf("kolom %q tidak ada di %v", name, header)
	return -1
}

// listAll menelusuri semua halaman daftar peserta dan mengembalikan item.
func (e *env) listAll(path string, user uuid.UUID) []map[string]any {
	e.t.Helper()
	var out []map[string]any
	cursor := ""
	for page := 0; page < 20; page++ {
		p := path
		if cursor != "" {
			p += "&cursor=" + cursor
		}
		code, body, _ := e.do("GET", p, user, nil)
		if code != http.StatusOK {
			e.t.Fatalf("GET %s: %d %v", p, code, body)
		}
		for _, it := range body["items"].([]any) {
			out = append(out, it.(map[string]any))
		}
		next, _ := body["pagination"].(map[string]any)["next_cursor"].(string)
		if next == "" {
			return out
		}
		cursor = next
	}
	e.t.Fatal("paginasi tidak berhenti")
	return nil
}

// failClosedRouter merangkai registration dengan DB tanpa rantai audit: setiap
// tulis audit gagal (audit.ErrNoChain), seperti DB audit yang sedang bermasalah.
func failClosedRouter(e *env) http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	base, _ := platform.ParseBaseURL("http://127.0.0.1:3017")
	d := deps.Deps{Cfg: platform.Config{PublicBaseURL: base}, Log: log, DB: db.New(e.pool, nil, log), Clock: deps.SystemClock{}}
	root := chi.NewRouter()
	root.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if s := r.Header.Get("X-Test-User"); s != "" {
				r = r.WithContext(authn.WithPrincipal(r.Context(), &authn.Principal{UserID: uuid.MustParse(s), Role: "participant", Verified: true}))
			}
			next.ServeHTTP(w, r)
		})
	})
	reg := httpx.NewRegistrar(root, authn.Guards(membership{e.pool}))
	registration.Register(reg, d)
	return root
}

func TestParticipantsPanelExportAndRefundsIntegration(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	panitia := e.user("panitia.e1@bem.test", "")
	panitiaLain := e.user("panitia.e1@hima.test", "")
	orgID := e.org("bem-e1", "BEME1", panitia)
	orgLain := e.org("hima-e1", "HIMAE1", panitiaLain)
	evID := e.publishedEvent(orgID, "seminar-e1", 200, 0, true)
	ev := "/orgs/" + orgID.String() + "/events/" + evID

	// 60 peserta confirmed bertiket; i=0 (Budi, lupa HP) mendaftar paling awal
	// sehingga di luar 50 terbaru dan belum hadir. Hadir: i>0 kelipatan 3
	// (19 orang); i=3 lewat panel dan bersertifikat.
	const n, nHadir = 60, 19
	short := func(i int) string { return fmt.Sprintf("KD%06d", i) }
	base := time.Now().Add(-3 * time.Hour).UTC().Truncate(time.Second)
	regs := make([]string, n)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("Peserta Uji %02d", i)
		switch i {
		case 0:
			name = "Budi Lupa HP"
		case 1:
			name = `=HYPERLINK("http://evil.test")`
		}
		u := uuid.NewV7()
		e.exec(`INSERT INTO users (id, email, full_name, email_verified_at, npm) VALUES ($1::uuid, $2, $3, now(), $4)`,
			u.String(), fmt.Sprintf("uji%02d@kampus.test", i), name, fmt.Sprintf("21060%05d", i))
		regs[i] = uuid.NewV7().String()
		at := base.Add(time.Duration(i) * time.Minute)
		// npm_required = true: setara pendaftaran lewat API saat event mewajibkan NPM.
		e.exec(`INSERT INTO registrations (id, event_id, org_id, user_id, status, amount_idr, confirmed_at, created_at, certificate_name, npm_required)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'confirmed', 0, $5, $5, $6, true)`, regs[i], evID, orgID.String(), u.String(), at, name)
		tk := uuid.NewV7().String()
		e.exec(`INSERT INTO tickets (id, registration_id, event_id, org_id, user_id, code, short_code, version, absensi_synced_version)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, $7, 1, 1)`,
			tk, regs[i], evID, orgID.String(), u.String(), fmt.Sprintf("%032d", i), short(i))
		if i > 0 && i%3 == 0 {
			src, method := "absensi", "qr"
			if i == 3 {
				src, method = "panel", "panel"
			}
			e.exec(`INSERT INTO attendances (ticket_id, registration_id, event_id, org_id, source, entry_method, scanned_at)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7)`, tk, regs[i], evID, orgID.String(), src, method, at.Add(time.Hour))
			e.exec(`UPDATE tickets SET status = 'used', used_at = $2 WHERE id = $1::uuid`, tk, at.Add(time.Hour))
		}
		if i == 3 {
			e.exec(`INSERT INTO certificates (registration_id, event_id, org_id, user_id, serial, verify_code, recipient_name)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'BEME1-2026-0001', 'VERIFYE1KODE0001', $5)`,
				regs[i], evID, orgID.String(), u.String(), name)
		}
	}
	// Satu pendaftar kedaluwarsa (tanpa tiket) untuk filter status ekspor.
	late := e.user("kedaluwarsa.e1@kampus.test", "")
	e.exec(`INSERT INTO registrations (event_id, org_id, user_id, status, amount_idr, created_at, expired_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'expired', 0, $4, now())`, evID, orgID.String(), late.String(), base.Add(-time.Hour))

	t.Run("BL-17 paginasi lebih dari 50", func(t *testing.T) {
		code, body, _ := e.do("GET", ev+"/participants", panitia, nil)
		if code != 200 || len(body["items"].([]any)) != 50 {
			t.Fatalf("halaman 1: %d %d", code, len(body["items"].([]any)))
		}
		all := e.listAll(ev+"/participants?limit=50", panitia)
		if len(all) != n+1 {
			t.Fatalf("total semua halaman = %d, mau %d", len(all), n+1)
		}
		seen := map[string]bool{}
		for _, it := range all {
			id := it["registration_id"].(string)
			if seen[id] {
				t.Fatalf("registrasi %s muncul dua kali lintas halaman", id)
			}
			seen[id] = true
		}
	})

	t.Run("BL-17 filter kehadiran lintas halaman", func(t *testing.T) {
		none := e.listAll(ev+"/participants?status=confirmed&attendance=none&limit=15", panitia)
		if len(none) != n-nHadir {
			t.Fatalf("belum hadir = %d, mau %d", len(none), n-nHadir)
		}
		for _, it := range none {
			if it["checked_in_at"] != nil || str(it, "journey", "code") == "checked_in" {
				t.Fatalf("filter none memuat peserta hadir: %v", it)
			}
		}
		present := e.listAll(ev+"/participants?attendance=present&limit=7", panitia)
		if len(present) != nHadir {
			t.Fatalf("hadir = %d, mau %d", len(present), nHadir)
		}
		for _, it := range present {
			if it["checked_in_at"] == nil {
				t.Fatalf("filter present tanpa checked_in_at: %v", it)
			}
		}
		code, body, _ := e.do("GET", ev+"/participants?attendance=hadir", panitia, nil)
		if code != 400 || str(body, "code") != "INVALID_QUERY" {
			t.Fatalf("attendance tidak dikenal harus 400: %d %v", code, body)
		}
	})

	t.Run("BL-17 cari nama, email, dan kode tiket di luar 50 terbaru", func(t *testing.T) {
		for _, q := range []string{"budi", "uji00%40kampus", "kd00-0000", "KD000000"} {
			code, body, _ := e.do("GET", ev+"/participants?status=confirmed&attendance=none&q="+q, panitia, nil)
			items := body["items"].([]any)
			if code != 200 || len(items) != 1 || str(items[0].(map[string]any), "registration_id") != regs[0] {
				t.Fatalf("q=%s: %d %v", q, code, body)
			}
		}
		// Kode tiket hanya cocok utuh; sebagian tidak membocorkan daftar kode.
		code, body, _ := e.do("GET", ev+"/participants?q=KD00000", panitia, nil)
		if code != 200 || len(body["items"].([]any)) != 0 {
			t.Fatalf("kode sebagian tidak boleh cocok: %d %v", code, body)
		}
		// Peserta i=3 sudah hadir: hilang dari attendance=none, ada di present.
		_, body, _ = e.do("GET", ev+"/participants?attendance=none&q="+short(3), panitia, nil)
		if len(body["items"].([]any)) != 0 {
			t.Fatalf("peserta hadir muncul di attendance=none: %v", body)
		}
		_, body, _ = e.do("GET", ev+"/participants?attendance=present&q="+short(3), panitia, nil)
		if len(body["items"].([]any)) != 1 {
			t.Fatalf("peserta hadir tidak ditemukan lewat kode: %v", body)
		}
		if code, _, _ := e.do("GET", ev+"/participants?q=budi", panitiaLain, nil); code != 404 {
			t.Fatalf("panitia org lain harus 404: %d", code)
		}
		if code, _, _ := e.do("GET", "/orgs/"+orgLain.String()+"/events/"+evID+"/participants?q=budi", panitiaLain, nil); code != 404 {
			t.Fatalf("event org lain lewat org sendiri harus 404: %d", code)
		}
	})

	exports := 0
	t.Run("BL-18 ekspor CSV ber-BOM dengan NPM", func(t *testing.T) {
		code, body, hdr := e.raw("GET", ev+"/participants/export", panitia)
		exports++
		if code != 200 || !strings.HasPrefix(hdr.Get("Content-Type"), "text/csv") || hdr.Get("Cache-Control") != "no-store" ||
			!strings.Contains(hdr.Get("Content-Disposition"), `attachment; filename="peserta-seminar-e1-`) {
			t.Fatalf("ekspor: %d %v %s", code, hdr, body)
		}
		recs := csvRecords(t, body)
		if len(recs) != n+2 {
			t.Fatalf("baris CSV = %d, mau %d (header + %d)", len(recs), n+2, n+1)
		}
		h := recs[0]
		iName, iNPM, iStatus, iCode := colIndex(t, h, "Nama di sertifikat"), colIndex(t, h, "NPM"), colIndex(t, h, "Status"), colIndex(t, h, "Kode tiket")
		iHadir, iEntry, iSerial, iPay := colIndex(t, h, "Hadir"), colIndex(t, h, "Metode masuk"), colIndex(t, h, "Nomor sertifikat"), colIndex(t, h, "Metode bayar")
		byCode := map[string][]string{}
		for _, r := range recs[1:] {
			byCode[r[iCode]] = r
		}
		if r := byCode[short(1)]; r == nil || r[iName] != `'=HYPERLINK("http://evil.test")` {
			t.Fatalf("formula injection tidak dinetralkan: %v", r)
		}
		r0 := byCode[short(0)]
		if r0 == nil || r0[iName] != "Budi Lupa HP" || r0[iNPM] != "2106000000" || r0[iStatus] != "Terkonfirmasi" ||
			r0[iHadir] != "Tidak" || r0[iEntry] != "" || r0[iPay] != "Gratis" {
			t.Fatalf("baris Budi: %v", r0)
		}
		if r3 := byCode[short(3)]; r3 == nil || r3[iHadir] != "Ya" || r3[iEntry] != "Panel panitia" || r3[iSerial] != "BEME1-2026-0001" {
			t.Fatalf("baris hadir lewat panel: %v", r3)
		}
		if r6 := byCode[short(6)]; r6 == nil || r6[iHadir] != "Ya" || r6[iEntry] != "QR" || r6[colIndex(t, h, "Waktu hadir (WIB)")] == "" {
			t.Fatalf("baris hadir lewat QR: %v", r6)
		}
		if r := byCode[""]; r == nil || r[iStatus] != "Kedaluwarsa" || r[iHadir] != "Tidak" {
			t.Fatalf("baris kedaluwarsa: %v", r)
		}
		if strings.Contains(string(body), "kampus.test") {
			t.Fatal("ekspor tidak boleh memuat email")
		}
	})

	t.Run("BL-18 filter status dan kehadiran", func(t *testing.T) {
		code, body, _ := e.raw("GET", ev+"/participants/export?status=confirmed&attended=true", panitia)
		exports++
		recs := csvRecords(t, body)
		if code != 200 || len(recs) != nHadir+1 {
			t.Fatalf("hadir: %d baris %d", code, len(recs))
		}
		iHadir := colIndex(t, recs[0], "Hadir")
		for _, r := range recs[1:] {
			if r[iHadir] != "Ya" {
				t.Fatalf("attended=true memuat yang belum hadir: %v", r)
			}
		}
		code, body, _ = e.raw("GET", ev+"/participants/export?status=confirmed&attended=false", panitia)
		exports++
		if recs := csvRecords(t, body); code != 200 || len(recs) != n-nHadir+1 {
			t.Fatalf("belum hadir: %d baris %d", code, len(recs))
		}
		for _, q := range []string{"attended=ya", "format=xlsx", "status=lunas"} {
			if code, _, _ := e.raw("GET", ev+"/participants/export?"+q, panitia); code != 400 {
				t.Fatalf("%s harus 400: %d", q, code)
			}
		}
		if code, _, _ := e.raw("GET", ev+"/participants/export", panitiaLain); code != 404 {
			t.Fatalf("ekspor org lain harus 404: %d", code)
		}
		if code, _, _ := e.raw("GET", "/orgs/"+orgLain.String()+"/events/"+evID+"/participants/export", panitiaLain); code != 404 {
			t.Fatalf("ekspor event org lain harus 404: %d", code)
		}
	})

	t.Run("BL-18 format JSON untuk tampilan cetak", func(t *testing.T) {
		code, body, _ := e.raw("GET", ev+"/participants/export?format=json&status=confirmed", panitia)
		exports++
		var out registration.ParticipantExport
		if err := json.Unmarshal(body, &out); err != nil || code != 200 {
			t.Fatalf("json: %d %v %s", code, err, body)
		}
		if !out.NPMIncluded || out.Event.ID != evID || !out.Event.RequiresNPM || len(out.Items) != n {
			t.Fatalf("ringkasan json: %+v (%d item)", out.Event, len(out.Items))
		}
		for i, it := range out.Items {
			if it.No != i+1 || it.NPM == nil {
				t.Fatalf("item %d: %+v", i, it)
			}
			if it.ShortCode != nil && *it.ShortCode == short(0) && (!it.IsFree || it.PaymentMethod != nil || it.Attended || it.CheckedInAt != nil ||
				it.Name != "Budi Lupa HP" || *it.NPM != "2106000000") {
				t.Fatalf("item Budi: %+v", it)
			}
			if it.ShortCode != nil && *it.ShortCode == short(3) && (!it.Attended || it.CheckedInAt == nil || it.EntryMethod == nil ||
				*it.EntryMethod != "panel" || it.CertificateSerial == nil || it.CertificateRevoked) {
				t.Fatalf("item hadir lewat panel: %+v", it)
			}
		}
		// Event tanpa wajib NPM: kolom/field NPM tidak ada.
		ev2 := e.publishedEvent(orgID, "seminar-e1-tanpa-npm", 10, 0, false)
		u := e.user("tanpa.npm@kampus.test", "")
		e.exec(`UPDATE users SET npm = '2106099999' WHERE id = $1::uuid`, u.String())
		e.exec(`INSERT INTO registrations (event_id, org_id, user_id, status, amount_idr, confirmed_at) VALUES ($1::uuid, $2::uuid, $3::uuid, 'confirmed', 0, now())`,
			ev2, orgID.String(), u.String())
		code, body, _ = e.raw("GET", "/orgs/"+orgID.String()+"/events/"+ev2+"/participants/export", panitia)
		if recs := csvRecords(t, body); code != 200 || len(recs) != 2 || strings.Contains(strings.Join(recs[0], ","), "NPM") ||
			strings.Contains(string(body), "2106099999") {
			t.Fatalf("tanpa NPM: %d %v", code, recs)
		}
		code, body, _ = e.raw("GET", "/orgs/"+orgID.String()+"/events/"+ev2+"/participants/export?format=json", panitia)
		var out2 registration.ParticipantExport
		if err := json.Unmarshal(body, &out2); err != nil || code != 200 || out2.NPMIncluded || len(out2.Items) != 1 || out2.Items[0].NPM != nil {
			t.Fatalf("json tanpa NPM: %d %+v", code, out2)
		}
		if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'participants.exported' AND entity_id = $1`, ev2); n != 2 {
			t.Fatalf("audit ekspor event 2 = %d", n)
		}
	})

	t.Run("BL-18 akun terhapus tanpa NPM dan kode tiket", func(t *testing.T) {
		// Meniru hasil /me/erase pada peserta yang sudah hadir (i=9).
		e.exec(`UPDATE users SET full_name = 'Pengguna terhapus', npm = NULL, erased_at = now(),
			email = 'erased-' || id::text || '@erased.invalid'
			WHERE id = (SELECT user_id FROM registrations WHERE id = $1::uuid)`, regs[9])
		e.exec(`UPDATE registrations SET certificate_name = NULL WHERE id = $1::uuid`, regs[9])
		code, body, _ := e.raw("GET", ev+"/participants/export?format=json&attended=true", panitia)
		exports++
		var out registration.ParticipantExport
		if err := json.Unmarshal(body, &out); err != nil || code != 200 || len(out.Items) != nHadir {
			t.Fatalf("json: %d %v %d", code, err, len(out.Items))
		}
		found := false
		for _, it := range out.Items {
			if it.RegistrationID == regs[9] {
				found = true
				if it.Name != "Pengguna terhapus" || it.NPM != nil || it.ShortCode != nil || !it.Attended {
					t.Fatalf("baris akun terhapus: %+v", it)
				}
			}
		}
		if !found || strings.Contains(string(body), short(9)) {
			t.Fatalf("akun terhapus: ditemukan=%v, kode tiket bocor=%v", found, strings.Contains(string(body), short(9)))
		}
	})

	t.Run("BL-18 NPM hanya dari pendaftaran saat event mewajibkan NPM", func(t *testing.T) {
		// requires_npm yang dinyalakan setelah ada pendaftar tidak boleh membuka NPM
		// profil (users.npm) yang tidak pernah diberikan untuk event ini.
		e.exec(`INSERT INTO privacy_notices (version, sha256) VALUES ('uji-e1', $1)`, strings.Repeat("e", 64))
		consent := map[string]any{"adult_confirmed": true, "privacy_notice_version": "uji-e1"}
		evT := e.publishedEvent(orgID, "seminar-e1-npm-belakangan", 10, 0, false)
		pathT := "/orgs/" + orgID.String() + "/events/" + evT
		npmUser := func(email, npm string) uuid.UUID {
			u := e.user(email, "")
			if npm != "" {
				e.exec(`UPDATE users SET npm = $2 WHERE id = $1::uuid`, u.String(), npm)
			}
			return u
		}
		register := func(u uuid.UUID, body map[string]any) string {
			t.Helper()
			code, out, _ := e.do("POST", "/events/"+evT+"/registrations", u, body)
			if code != 201 || str(out, "status") != "confirmed" {
				t.Fatalf("daftar: %d %v", code, out)
			}
			return str(out, "id")
		}
		patchNPM := func(on bool, version int) {
			t.Helper()
			code, out, _ := e.do("PATCH", pathT, panitia, map[string]any{"requires_npm": on, "version": version})
			if code != 200 || out["requires_npm"] != on {
				t.Fatalf("PATCH requires_npm=%v: %d %v", on, code, out)
			}
		}
		exportJSON := func() (registration.ParticipantExport, string) {
			t.Helper()
			code, body, _ := e.raw("GET", pathT+"/participants/export?format=json", panitia)
			var out registration.ParticipantExport
			if err := json.Unmarshal(body, &out); err != nil || code != 200 {
				t.Fatalf("ekspor json: %d %v %s", code, err, body)
			}
			return out, string(body)
		}
		npmOf := func(out registration.ParticipantExport, reg string) *string {
			t.Helper()
			for _, it := range out.Items {
				if it.RegistrationID == reg {
					return it.NPM
				}
			}
			t.Fatalf("registrasi %s tidak ada di ekspor", reg)
			return nil
		}

		// P mendaftar saat NPM belum wajib; NPM profilnya berasal dari keperluan lain.
		regP := register(npmUser("npm.lama.e1@kampus.test", "2106099888"), consent)
		if out, body := exportJSON(); out.NPMIncluded || strings.Contains(body, "2106099888") {
			t.Fatalf("event tanpa wajib NPM: %s", body)
		}
		patchNPM(true, 1)
		// Q mendaftar setelah NPM wajib lewat form; R memakai NPM profilnya.
		regQ := register(npmUser("npm.baru.e1@kampus.test", ""), map[string]any{
			"adult_confirmed": true, "privacy_notice_version": "uji-e1", "npm": "2106099777"})
		regR := register(npmUser("npm.profil.e1@kampus.test", "2106099666"), consent)

		out, body := exportJSON()
		if !out.NPMIncluded || npmOf(out, regP) != nil || strings.Contains(body, "2106099888") {
			t.Fatalf("NPM pendaftar sebelum NPM wajib ikut terekspor: %s", body)
		}
		if v := npmOf(out, regQ); v == nil || *v != "2106099777" {
			t.Fatalf("NPM Q = %v", v)
		}
		if v := npmOf(out, regR); v == nil || *v != "2106099666" {
			t.Fatalf("NPM R = %v", v)
		}
		code, csvBody, _ := e.raw("GET", pathT+"/participants/export", panitia)
		recs := csvRecords(t, csvBody)
		iNPM := colIndex(t, recs[0], "NPM")
		got := []string{}
		for _, r := range recs[1:] {
			got = append(got, r[iNPM])
		}
		slices.Sort(got)
		if code != 200 || strings.Join(got, "|") != "|2106099666|2106099777" || strings.Contains(string(csvBody), "2106099888") {
			t.Fatalf("CSV setelah NPM wajib: %d %v", code, recs)
		}

		// NPM tidak lagi wajib: kolom NPM hilang seluruhnya.
		patchNPM(false, 2)
		if out, body := exportJSON(); out.NPMIncluded || strings.Contains(body, "2106099777") || strings.Contains(body, "2106099666") {
			t.Fatalf("NPM tetap terekspor setelah tidak wajib: %s", body)
		}
		// Dinyalakan lagi: NPM pendaftar lama tetap tidak ikut.
		patchNPM(true, 3)
		out, body = exportJSON()
		if npmOf(out, regP) != nil || strings.Contains(body, "2106099888") || npmOf(out, regQ) == nil || npmOf(out, regR) == nil {
			t.Fatalf("setelah dinyalakan lagi: %s", body)
		}
		// Bukti per pendaftaran tersimpan dan ikut di audit (tanpa NPM).
		if got := e.one(`SELECT string_agg(npm_required::text, ',' ORDER BY created_at, id) FROM registrations WHERE event_id = $1::uuid`, evT); got != "false,true,true" {
			t.Fatalf("npm_required per pendaftaran = %s", got)
		}
		if got := e.one(`SELECT string_agg(details->>'npm_required', ',' ORDER BY seq) FROM audit_log
			WHERE action = 'registration.created' AND event_id = $1::uuid`, evT); got != "false,true,true" {
			t.Fatalf("audit registration.created npm_required = %s", got)
		}
		if got := e.one(`SELECT details->>'npm_rows' FROM audit_log WHERE action = 'participants.exported' AND entity_id = $1
			ORDER BY seq DESC LIMIT 1`, evT); got != "2" {
			t.Fatalf("audit npm_rows = %s, mau 2", got)
		}
	})

	t.Run("BL-18 audit ekspor tercatat tanpa PII", func(t *testing.T) {
		if got := e.count(`SELECT count(*) FROM audit_log WHERE action = 'participants.exported' AND entity_id = $1
			AND org_id = $2::uuid AND event_id = $1::uuid AND actor_id = $3`, evID, orgID.String(), panitia.String()); got != exports {
			t.Fatalf("audit participants.exported = %d, mau %d", got, exports)
		}
		if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'participants.exported'
			AND (details_text LIKE '%Budi%' OR details_text LIKE '%21060%' OR details_text LIKE '%KD0%')`); n != 0 {
			t.Fatal("details audit ekspor memuat PII")
		}
		if e.one(`SELECT details->>'rows' FROM audit_log WHERE action = 'participants.exported' AND entity_id = $1 ORDER BY seq LIMIT 1`, evID) != "61" {
			t.Fatal("details.rows ekspor pertama harus 61")
		}
	})

	t.Run("BL-18 audit gagal berarti tanpa unduhan", func(t *testing.T) {
		before := e.count(`SELECT count(*) FROM audit_log WHERE action = 'participants.exported'`)
		h := failClosedRouter(e)
		for _, q := range []string{"", "?format=json"} {
			req := httptest.NewRequest("GET", "/api/v1"+ev+"/participants/export"+q, nil)
			req.Header.Set("X-Test-User", panitia.String())
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			b := rec.Body.String()
			if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Header().Get("Content-Type"), "problem+json") ||
				strings.Contains(b, "Budi") || strings.Contains(b, short(0)) || strings.HasPrefix(b, "\xEF\xBB\xBF") {
				t.Fatalf("audit gagal%s: %d %s", q, rec.Code, b)
			}
		}
		if after := e.count(`SELECT count(*) FROM audit_log WHERE action = 'participants.exported'`); after != before {
			t.Fatalf("audit bertambah saat gagal: %d -> %d", before, after)
		}
	})

	// BL-44: refund lewat mesin status payment yang asli (ApplyProviderStatus).
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	kr, err := audit.ParseKeys(testKey)
	if err != nil {
		t.Fatal(err)
	}
	svc := &payment.Service{DB: db.New(e.pool, audit.NewChain(kr, log), log), Log: log}
	paid := func(t *testing.T, ref string) {
		t.Helper()
		out, _, err := svc.ApplyProviderStatus(ctx, payment.Update{MerchantRef: ref, Status: "PAID", Actor: payment.ActorProvider})
		if err != nil || out != payment.OutcomeProcessed {
			t.Fatalf("PAID %s: %s %v", ref, out, err)
		}
	}

	t.Run("BL-44 PaidAfterExpired kuota penuh: journey refund, bukan daftar lagi", func(t *testing.T) {
		evPaid := e.publishedEvent(orgID, "workshop-e1-kuota", 1, 25000, false)
		u2, u3 := e.user("telat.e1@kampus.test", ""), e.user("kursi.e1@kampus.test", "")
		r2 := e.pendingReg(evPaid, orgID, u2)
		p2, ref2 := e.unpaid(r2, evPaid, orgID, false)
		e.exec(`UPDATE registrations SET status = 'expired', expired_at = now(), hold_until = NULL WHERE id = $1::uuid`, r2)
		e.pendingReg(evPaid, orgID, u3) // mengambil satu-satunya kursi
		paid(t, ref2)
		if e.one(`SELECT status FROM registrations WHERE id = $1::uuid`, r2) != "expired" ||
			e.one(`SELECT reason || '/' || status FROM refunds WHERE payment_id = $1::uuid`, p2) != "late_payment_full/pending" {
			t.Fatal("prasyarat: PAID terlambat saat kuota penuh harus jadi refund late_payment_full")
		}

		code, body, _ := e.do("GET", "/me/registrations/"+r2, u2, nil)
		if code != 200 || str(body, "status") != "expired" || str(body, "journey", "code") != "expired" ||
			str(body, "journey", "reason") != "refund_pending" || str(body, "journey", "next_action", "kind") != "none" {
			t.Fatalf("journey refund pending: %d %v", code, body["journey"])
		}
		rf := body["refunds"].([]any)
		if len(rf) != 1 {
			t.Fatalf("refunds: %v", body["refunds"])
		}
		f := rf[0].(map[string]any)
		if f["reason"] != "late_payment_full" || f["status"] != "pending" || f["amount_idr"].(float64) != 25000 ||
			f["payment_total_idr"].(float64) != 29250 || f["payment_id"] != p2 || f["merchant_ref"] != ref2 || f["completed_at"] != nil {
			t.Fatalf("isi refund: %v", f)
		}
		code, body, _ = e.do("GET", "/events/"+evPaid, u2, nil)
		if code != 200 || str(body, "viewer", "journey", "reason") != "refund_pending" {
			t.Fatalf("viewer event: %d %v", code, body["viewer"])
		}

		// Panitia mencatat dana sudah dikembalikan (catatan internal tidak ikut ke peserta).
		e.exec(`UPDATE refunds SET status = 'completed', completed_at = now(), method = 'manual_transfer',
			note = 'Transfer BCA rekening rahasia' WHERE payment_id = $1::uuid`, p2)
		code, body, _ = e.do("GET", "/me/registrations/"+r2, u2, nil)
		f = body["refunds"].([]any)[0].(map[string]any)
		if code != 200 || str(body, "journey", "reason") != "refund_completed" || str(body, "journey", "next_action", "kind") != "register_again" ||
			f["status"] != "completed" || f["completed_at"] == nil {
			t.Fatalf("journey refund selesai: %d %v %v", code, body["journey"], f)
		}
		code, list, _ := e.do("GET", "/me/registrations", u2, nil)
		if code != 200 || strings.Contains(fmt.Sprint(list), "rahasia") || len(list["items"].([]any)[0].(map[string]any)["refunds"].([]any)) != 1 {
			t.Fatalf("daftar milik peserta: %d %v", code, list)
		}
		if f["decision_note"] != nil || body["payment_under_review"] != false {
			t.Fatalf("completed tanpa decision_note, tanpa tinjauan: %v %v", f, body["payment_under_review"])
		}

		// Keputusan "tidak dikembalikan": alasan panitia ikut sebagai decision_note,
		// metode/catatan internal lain tidak.
		e.exec(`UPDATE refunds SET status = 'declined', completed_at = NULL, method = NULL, decided_at = now(),
			note = 'Pembayaran masuk setelah event selesai' WHERE payment_id = $1::uuid`, p2)
		code, body, _ = e.do("GET", "/me/registrations/"+r2, u2, nil)
		f = body["refunds"].([]any)[0].(map[string]any)
		if code != 200 || f["status"] != "declined" || f["decision_note"] != "Pembayaran masuk setelah event selesai" ||
			str(body, "journey", "reason") != "refund_declined" || f["method"] != nil || f["note"] != nil {
			t.Fatalf("refund declined: %d %v %v", code, body["journey"], f)
		}
	})

	t.Run("BL-44 pembayaran ganda pada registrasi confirmed", func(t *testing.T) {
		evDup := e.publishedEvent(orgID, "workshop-e1-ganda", 10, 25000, false)
		u4 := e.user("ganda.e1@kampus.test", "")
		r4 := e.pendingReg(evDup, orgID, u4)
		pA, refA := e.unpaid(r4, evDup, orgID, true) // attempt lama (ganti metode)
		pB, refB := e.unpaid(r4, evDup, orgID, false)
		paid(t, refB)
		paid(t, refA)
		code, body, _ := e.do("GET", "/me/registrations/"+r4, u4, nil)
		if code != 200 || str(body, "status") != "confirmed" || str(body, "journey", "code") != "ticket_pending" ||
			body["journey"].(map[string]any)["reason"] != nil || str(body, "payment", "id") != pB {
			t.Fatalf("registrasi confirmed: %d %v", code, body)
		}
		rf := body["refunds"].([]any)
		if len(rf) != 1 || rf[0].(map[string]any)["reason"] != "duplicate_payment" || rf[0].(map[string]any)["payment_id"] != pA ||
			rf[0].(map[string]any)["status"] != "pending" {
			t.Fatalf("info pembayaran ganda: %v", body["refunds"])
		}
		code, body, _ = e.do("GET", "/orgs/"+orgID.String()+"/participants/"+u4.String()+"/360", panitia, nil)
		if code != 200 || len(body["registrations"].([]any)[0].(map[string]any)["registration"].(map[string]any)["refunds"].([]any)) != 1 {
			t.Fatalf("360 refunds: %d %v", code, body["registrations"])
		}
		code, body, _ = e.do("GET", "/me/activity", u4, nil)
		if code != 200 || !strings.Contains(fmt.Sprint(body["items"]), "refund.created") {
			t.Fatalf("aktivitas peserta tanpa refund.created: %d %v", code, body["items"])
		}
	})

	t.Run("BL-44 batal sendiri lalu bayar telat, dan event dibatalkan", func(t *testing.T) {
		evFull := e.publishedEvent(orgID, "workshop-e1-batal", 1, 25000, false)
		u5, u6 := e.user("batal.e1@kampus.test", ""), e.user("pengganti.e1@kampus.test", "")
		r5 := e.pendingReg(evFull, orgID, u5)
		_, ref5 := e.unpaid(r5, evFull, orgID, false)
		e.exec(`UPDATE registrations SET status = 'cancelled', cancel_reason = 'user_cancelled', cancelled_at = now(), hold_until = NULL
			WHERE id = $1::uuid`, r5)
		e.pendingReg(evFull, orgID, u6)
		paid(t, ref5)
		code, body, _ := e.do("GET", "/me/registrations/"+r5, u5, nil)
		if code != 200 || str(body, "journey", "code") != "cancelled" || str(body, "journey", "reason") != "refund_pending" ||
			str(body, "journey", "next_action", "kind") != "none" {
			t.Fatalf("batal lalu bayar telat: %d %v", code, body["journey"])
		}

		evX := e.publishedEvent(orgID, "workshop-e1-dibatalkan", 5, 25000, false)
		u7 := e.user("eventbatal.e1@kampus.test", "")
		r7 := e.pendingReg(evX, orgID, u7)
		_, ref7 := e.unpaid(r7, evX, orgID, false)
		e.exec(`UPDATE registrations SET status = 'cancelled', cancel_reason = 'event_cancelled', cancelled_at = now(), hold_until = NULL
			WHERE id = $1::uuid`, r7)
		e.exec(`UPDATE events SET status = 'cancelled', cancelled_at = now() WHERE id = $1::uuid`, evX)
		paid(t, ref7)
		code, body, _ = e.do("GET", "/me/registrations/"+r7, u7, nil)
		rf, _ := body["refunds"].([]any)
		if code != 200 || str(body, "journey", "reason") != "event_cancelled" || str(body, "journey", "next_action", "kind") != "none" ||
			len(rf) != 1 || rf[0].(map[string]any)["reason"] != "event_cancelled" {
			t.Fatalf("event dibatalkan: %d %v %v", code, body["journey"], body["refunds"])
		}
	})

	res, err := audit.Verify(ctx, e.pool, kr)
	if err != nil || res.FirstBrokenSeq != 0 {
		t.Fatalf("rantai audit rusak: %+v %v", res, err)
	}
}

// npmRequiredMigration adalah versi migrasi 00121_registration_npm_required.
const npmRequiredMigration = 121

// rerunNPMRequiredMigration menjalankan Down lalu Up migrasi 00121 sebagai owner,
// meniru deploy pertama di DB produksi yang sudah berisi pendaftaran.
func (e *env) rerunNPMRequiredMigration() {
	e.t.Helper()
	ctx := context.Background()
	sqlDB, err := sql.Open("pgx", e.owner)
	if err != nil {
		e.t.Fatal(err)
	}
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := p.ApplyVersion(ctx, npmRequiredMigration, false); err != nil {
		e.t.Fatalf("down 00121: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'registrations' AND column_name = 'npm_required'`); n != 0 {
		e.t.Fatal("kolom npm_required masih ada setelah Down")
	}
	if _, err := p.ApplyVersion(ctx, npmRequiredMigration, true); err != nil {
		e.t.Fatalf("up 00121: %v", err)
	}
	// Koneksi app lama bisa menyimpan rencana query sebelum DDL.
	e.pool.Reset()
}

// TestNPMRequiredBackfillIntegration menguji backfill migrasi 00121 atas data yang
// dibuat lewat jalur produksi (POST pendaftaran, PATCH event, audit asli):
// pendaftaran lama hanya ditandai NPM wajib bila audit membuktikannya.
func TestNPMRequiredBackfillIntegration(t *testing.T) {
	e := setup(t)
	e.exec(`INSERT INTO privacy_notices (version, sha256) VALUES ('uji-e1', $1)`, strings.Repeat("e", 64))
	consent := map[string]any{"adult_confirmed": true, "privacy_notice_version": "uji-e1"}
	panitia := e.user("panitia.backfill@bem.test", "")
	orgID := e.org("bem-backfill", "BEMBF", panitia)

	nUser := 0
	newParticipant := func() uuid.UUID {
		nUser++
		u := e.user(fmt.Sprintf("backfill%02d@kampus.test", nUser), "")
		e.exec(`UPDATE users SET npm = $2 WHERE id = $1::uuid`, u.String(), fmt.Sprintf("21061%05d", nUser))
		return u
	}
	register := func(ev string) string {
		t.Helper()
		code, out, _ := e.do("POST", "/events/"+ev+"/registrations", newParticipant(), consent)
		if code != 201 {
			t.Fatalf("daftar: %d %v", code, out)
		}
		return str(out, "id")
	}
	versions := map[string]int{}
	patchNPM := func(ev string, on bool) {
		t.Helper()
		versions[ev]++
		code, out, _ := e.do("PATCH", "/orgs/"+orgID.String()+"/events/"+ev, panitia,
			map[string]any{"requires_npm": on, "version": versions[ev]})
		if code != 200 {
			t.Fatalf("PATCH requires_npm=%v: %d %v", on, code, out)
		}
	}

	evA := e.publishedEvent(orgID, "backfill-a", 10, 0, true) // wajib NPM sejak dibuat
	evB := e.publishedEvent(orgID, "backfill-b", 10, 0, false)
	evC := e.publishedEvent(orgID, "backfill-c", 10, 0, true)
	evD := e.publishedEvent(orgID, "backfill-d", 10, 0, true)
	evE := e.publishedEvent(orgID, "backfill-e", 10, 0, true)
	regs := map[string]string{}
	regs["A1"] = register(evA)
	regs["B1"] = register(evB) // sebelum NPM wajib
	patchNPM(evB, true)
	regs["B2"] = register(evB)
	regs["C1"] = register(evC)
	patchNPM(evC, false) // event kini tidak mewajibkan NPM
	regs["D1"] = e.one(`INSERT INTO registrations (event_id, org_id, user_id, status, amount_idr, confirmed_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'confirmed', 0, now()) RETURNING id::text`, evD, orgID.String(), newParticipant().String())
	regs["E1"] = register(evE)
	patchNPM(evE, false)
	patchNPM(evE, true) // dua perubahan setelah E1: konservatif, tidak ditandai
	regs["E2"] = register(evE)

	flags := func() string {
		t.Helper()
		out := []string{}
		for _, k := range []string{"A1", "B1", "B2", "C1", "D1", "E1", "E2"} {
			out = append(out, k+"="+e.one(`SELECT npm_required::text FROM registrations WHERE id = $1::uuid`, regs[k]))
		}
		return strings.Join(out, ",")
	}
	if got, want := flags(), "A1=true,B1=false,B2=true,C1=true,D1=false,E1=true,E2=true"; got != want {
		t.Fatalf("npm_required saat daftar = %s, mau %s", got, want)
	}

	e.rerunNPMRequiredMigration()
	if got, want := flags(), "A1=true,B1=false,B2=true,C1=false,D1=false,E1=false,E2=true"; got != want {
		t.Fatalf("npm_required hasil backfill = %s, mau %s", got, want)
	}

	// Ekspor setelah backfill: NPM hanya untuk pendaftaran yang terbukti saat NPM wajib.
	code, body, _ := e.raw("GET", "/orgs/"+orgID.String()+"/events/"+evB+"/participants/export?format=json", panitia)
	var out registration.ParticipantExport
	if err := json.Unmarshal(body, &out); err != nil || code != 200 || !out.NPMIncluded || len(out.Items) != 2 {
		t.Fatalf("ekspor event B: %d %v %s", code, err, body)
	}
	for _, it := range out.Items {
		if (it.RegistrationID == regs["B1"]) != (it.NPM == nil) {
			t.Fatalf("ekspor event B baris %s: npm=%v", it.RegistrationID, it.NPM)
		}
	}
}

// BL-58: attempt yang ditahan untuk ditinjau tidak tertutup attempt aktif yang
// lebih baru, payment_under_review true, dan journey tidak mengajak membayar.
func TestPaymentUnderReviewIntegration(t *testing.T) {
	e := setup(t)
	panitia := e.user("panitia.rv@bem.test", "")
	orgID := e.org("bem-rv", "BEMRV", panitia)
	ev := e.publishedEvent(orgID, "seminar-rv", 10, 25000, false)
	u := e.user("tinjau.rv@kampus.test", "")
	reg := e.pendingReg(ev, orgID, u)

	code, body, _ := e.do("GET", "/me/registrations/"+reg, u, nil)
	if code != 200 || body["payment_under_review"] != false || str(body, "journey", "next_action", "kind") != "pay" {
		t.Fatalf("awal: %d %v %v", code, body["payment_under_review"], body["journey"])
	}

	held, _ := e.unpaid(reg, ev, orgID, false)
	e.exec(`UPDATE payments SET status = 'EXPIRED', needs_review = true, review_reason = 'amount_mismatch',
		review_flagged_at = now(), created_at = now() - interval '10 minutes' WHERE id = $1::uuid`, held)
	newer, _ := e.unpaid(reg, ev, orgID, false)

	code, body, _ = e.do("GET", "/me/registrations/"+reg, u, nil)
	if code != 200 || body["payment_under_review"] != true || str(body, "payment", "id") != held ||
		str(body, "journey", "code") != "awaiting_payment" || str(body, "journey", "reason") != "payment_under_review" ||
		str(body, "journey", "next_action", "kind") != "none" {
		t.Fatalf("ditinjau: %d %v %v %v", code, body["payment_under_review"], body["payment"], body["journey"])
	}
	pv, err := payment.LatestForRegistration(context.Background(), e.pool, reg)
	if err != nil || pv == nil || pv.ID != held || !pv.UnderReview {
		t.Fatalf("LatestForRegistration harus attempt ditinjau: %v %+v", err, pv)
	}

	// Tinjauan selesai: attempt aktif kembali terpilih dan ajakan bayar muncul lagi.
	e.exec(`UPDATE payments SET needs_review = false, review_resolution = 'dismissed', review_resolved_at = now() WHERE id = $1::uuid`, held)
	code, body, _ = e.do("GET", "/me/registrations/"+reg, u, nil)
	if code != 200 || body["payment_under_review"] != false || str(body, "payment", "id") != newer ||
		str(body, "journey", "next_action", "kind") != "pay" {
		t.Fatalf("setelah tinjauan: %d %v %v %v", code, body["payment_under_review"], body["payment"], body["journey"])
	}
	pv, err = payment.LatestForRegistration(context.Background(), e.pool, reg)
	if err != nil || pv == nil || pv.ID != newer {
		t.Fatalf("LatestForRegistration harus attempt aktif: %v %+v", err, pv)
	}
}
