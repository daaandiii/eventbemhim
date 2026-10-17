//go:build integration

package certificate

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

// TestPagarTutupDanKoreksiNama: tutup manual ditolak sebelum mulai, butuh
// confirm_early sebelum selesai (BL-31); daftar sertifikat event dengan filter
// nama perlu dicek dan terbit ulang dengan koreksi nama dalam satu tx (BL-50).
func TestPagarTutupDanKoreksiNama(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	kr, _ := audit.ParseKeys(testKey)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	base, _ := platform.ParseBaseURL("https://bemhim.dandi.biz.id")
	d := deps.Deps{DB: db.New(pg.App, audit.NewChain(kr, log), log), Log: log, Clock: deps.SystemClock{},
		Cfg: platform.Config{PublicBaseURL: base}}
	owner := testutil.Conn(t, pg.OwnerDSN)
	s := seed{t: t, conn: owner}
	s.orgID = s.one(`INSERT INTO organizations (slug, name, short_code) VALUES ('bem-tutup', 'BEM Tutup', 'BEMTP') RETURNING id::text`)
	otherOrg := s.one(`INSERT INTO organizations (slug, name, short_code) VALUES ('him-lain', 'HIM Lain', 'HIML') RETURNING id::text`)
	actor := s.one(`INSERT INTO users (email, full_name) VALUES ('panitia@tutup.id', 'Panitia Tutup') RETURNING id::text`)
	p := &authn.Principal{UserID: uuid.MustParse(actor), Role: "participant", Verified: true}
	inject := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithPrincipal(r.Context(), p)))
		})
	}
	reg := httpx.NewRegistrar(chi.NewRouter(), map[httpx.Policy]httpx.Guard{httpx.OrgMember: httpx.KetuaGuard(inject), httpx.Participant: inject,
		httpx.Admin: inject, httpx.Internal: inject})
	Register(reg, d)
	call := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		var rd io.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, "/api/v1"+path, rd)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		reg.Router().ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	orgPath := "/orgs/" + s.orgID

	// 1) Event belum dimulai: info menandai tidak bisa ditutup; POST ditolak walau dikonfirmasi.
	future := s.one(`INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity, published_at)
		VALUES ($1::uuid, 'Belum Mulai', 'published', now() + interval '1 hour', now() + interval '3 hour', 10, now()) RETURNING id::text`, s.orgID)
	code, out := call("GET", orgPath+"/events/"+future+"/close", "")
	msgs, _ := out["messages"].([]any)
	if code != 200 || out["can_close"] != false || out["early_close"] != false || len(msgs) == 0 ||
		!strings.Contains(msgs[0].(string), "belum dimulai") {
		t.Fatalf("info event belum mulai: %d %v", code, out)
	}
	if code, out = call("POST", orgPath+"/events/"+future+"/close", `{"confirm_early":true}`); code != 409 || out["code"] != "EVENT_NOT_STARTED" {
		t.Fatalf("tutup sebelum mulai: %d %v", code, out)
	}

	// 2) Event berlangsung: confirm_early=false eksplisit selalu 409; dalam mode ketat
	// (CERT_EARLY_CLOSE_STRICT=true) klien lama tanpa field (body kosong, {}, acknowledged) juga 409;
	// dengan confirm_early 200.
	live := s.event("Seminar Berlangsung")
	r1, t1 := s.participant(live, "siti nurhaliza")
	r2, t2 := s.participant(live, "Budi Santoso")
	r3, t3 := s.participant(live, "RADEN AJENG KARTINI")
	for _, x := range [][2]string{{r1, t1}, {r2, t2}, {r3, t3}} {
		s.exec(`INSERT INTO attendances (ticket_id, registration_id, event_id, org_id, source, entry_method, scanned_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'panel', 'manual', now())`, x[1], x[0], live, s.orgID)
	}
	if code, out = call("GET", orgPath+"/events/"+live+"/close", ""); code != 200 || out["can_close"] != true ||
		out["early_close"] != true || out["names_to_check"] != float64(2) {
		t.Fatalf("info event berlangsung: %d %v", code, out)
	}
	t.Setenv("CERT_EARLY_CLOSE_STRICT", "true")
	for _, body := range []string{"", "{}", `{"acknowledged":true}`, `{"confirm_early":false}`} {
		code, out = call("POST", orgPath+"/events/"+live+"/close", body)
		if code != 409 || out["code"] != "EARLY_CLOSE_CONFIRMATION_REQUIRED" || !strings.Contains(out["detail"].(string), "WIB") {
			t.Fatalf("tutup lebih awal body %q: %d %v", body, code, out)
		}
	}
	if code, out = call("POST", orgPath+"/events/"+live+"/close", `{"confirm_early":"ya"}`); code != 400 {
		t.Fatalf("confirm_early bukan boolean: %d %v", code, out)
	}
	if n := count(t, owner, `SELECT count(*) FROM events WHERE id = $1::uuid AND status = 'published'`, live); n != 1 {
		t.Fatal("event tidak boleh tertutup sebelum dikonfirmasi")
	}
	if code, out = call("POST", orgPath+"/events/"+live+"/close", `{"confirm_early":true}`); code != 200 || out["status"] != "closed" {
		t.Fatalf("tutup dengan konfirmasi: %d %v", code, out)
	}
	if n := count(t, owner, `SELECT count(*) FROM audit_log WHERE action = 'event.closed' AND entity_id = $1
		AND details->>'early' = 'true'`, live); n != 1 {
		t.Fatalf("audit event.closed early = %d", n)
	}

	// 2b) Masa kompatibilitas (default): klien lama (web live, e2e) tanpa confirm_early tetap
	// bisa menutup lebih awal; confirm_early=false eksplisit tetap ditolak; audit mencatat "legacy".
	t.Setenv("CERT_EARLY_CLOSE_STRICT", "")
	legacy := s.event("Seminar Klien Lama")
	if code, out = call("POST", orgPath+"/events/"+legacy+"/close", `{"confirm_early":false}`); code != 409 || out["code"] != "EARLY_CLOSE_CONFIRMATION_REQUIRED" {
		t.Fatalf("confirm_early=false masa kompatibilitas: %d %v", code, out)
	}
	if code, out = call("POST", orgPath+"/events/"+legacy+"/close", "{}"); code != 200 || out["status"] != "closed" {
		t.Fatalf("tutup klien lama masa kompatibilitas: %d %v", code, out)
	}
	if n := count(t, owner, `SELECT count(*) FROM audit_log WHERE action = 'event.closed' AND entity_id = $1
		AND details->>'early' = 'true' AND details->>'confirm' = 'legacy'`, legacy); n != 1 {
		t.Fatalf("audit event.closed legacy = %d", n)
	}

	// 3) Event sudah selesai (masa tenggang): body kosong cukup (klien lama tetap jalan).
	past := s.one(`INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity, published_at)
		VALUES ($1::uuid, 'Sudah Selesai', 'published', now() - interval '3 hour', now() - interval '1 hour', 10, now()) RETURNING id::text`, s.orgID)
	if code, out = call("POST", orgPath+"/events/"+past+"/close", ""); code != 200 || out["status"] != "closed" || out["early_close"] != false {
		t.Fatalf("tutup setelah selesai: %d %v", code, out)
	}

	// 4) Terbitkan sertifikat; daftar panel + filter nama perlu dicek.
	ids := map[string]string{}
	for name, regID := range map[string]string{"siti": r1, "budi": r2, "raden": r3} {
		id, created, skip, err := Issue(ctx, d, uuid.MustParse(regID), "", "")
		if err != nil || !created || skip != SkipNone {
			t.Fatalf("issue %s: %v %v %v", name, created, skip, err)
		}
		ids[name] = id
	}
	list := orgPath + "/events/" + live + "/certificates"
	code, out = call("GET", list, "")
	items, _ := out["items"].([]any)
	if code != 200 || len(items) != 3 || out["needs_check_count"] != float64(2) || out["total_count"] != float64(3) {
		t.Fatalf("daftar sertifikat: %d %v", code, out)
	}
	first := items[0].(map[string]any)
	for _, k := range []string{"verify_code", "email", "pdf"} {
		if _, ok := first[k]; ok {
			t.Fatalf("daftar panel membocorkan %q: %v", k, first)
		}
	}
	if code, out = call("GET", list+"?needs_check=true", ""); code != 200 || len(out["items"].([]any)) != 2 {
		t.Fatalf("filter nama perlu dicek: %d %v", code, out)
	}
	for _, it := range out["items"].([]any) {
		if it.(map[string]any)["name_needs_check"] != true {
			t.Fatalf("item terfilter harus name_needs_check: %v", it)
		}
	}
	if code, out = call("GET", list+"?q=budi", ""); code != 200 || len(out["items"].([]any)) != 1 {
		t.Fatalf("cari nama: %d %v", code, out)
	}
	code, out = call("GET", list+"?limit=2", "")
	next, _ := out["pagination"].(map[string]any)["next_cursor"].(string)
	if code != 200 || len(out["items"].([]any)) != 2 || next == "" {
		t.Fatalf("halaman 1: %d %v", code, out)
	}
	if code, out = call("GET", list+"?limit=2&cursor="+next, ""); code != 200 || len(out["items"].([]any)) != 1 {
		t.Fatalf("halaman 2: %d %v", code, out)
	}
	if code, _ = call("GET", list+"?needs_check=mungkin", ""); code != 400 {
		t.Fatalf("needs_check tidak valid: %d", code)
	}
	// Event org lain lewat path org ini: 404.
	otherEv := s.one(`INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity) VALUES ($1::uuid, 'Lain', 'draft',
		now(), now() + interval '1 hour', 5) RETURNING id::text`, otherOrg)
	if code, _ = call("GET", orgPath+"/events/"+otherEv+"/certificates", ""); code != 404 {
		t.Fatalf("event org lain: %d", code)
	}

	// 5) Terbit ulang dengan koreksi nama: registrasi + sertifikat diperbarui dalam satu tx.
	reissue := orgPath + "/certificates/" + ids["siti"] + "/reissue"
	if code, out = call("POST", reissue, `{"reason_code":"name_correction","recipient_name":"x"}`); code != 422 ||
		out["code"] != "INVALID_CERTIFICATE_NAME" {
		t.Fatalf("nama tidak valid: %d %v", code, out)
	}
	if code, _ = call("POST", "/orgs/"+otherOrg+"/certificates/"+ids["siti"]+"/reissue", `{"reason_code":"name_correction"}`); code != 404 {
		t.Fatalf("reissue lewat org lain: %d", code)
	}
	code, out = call("POST", reissue, `{"reason_code":"name_correction","recipient_name":"  Siti   Nurhaliza "}`)
	cert, _ := out["certificate"].(map[string]any)
	if code != 200 || out["version"] != float64(2) || out["certificate_id"] != ids["siti"] || cert == nil ||
		cert["recipient_name"] != "Siti Nurhaliza" || cert["name_needs_check"] != false || cert["current_version"] != float64(2) {
		t.Fatalf("reissue dengan nama: %d %v", code, out)
	}
	var regName, certName string
	if err := owner.QueryRow(ctx, `SELECT r.certificate_name, c.recipient_name FROM certificates c
		JOIN registrations r ON r.id = c.registration_id WHERE c.id = $1::uuid`, ids["siti"]).Scan(&regName, &certName); err != nil ||
		regName != "Siti Nurhaliza" || certName != "Siti Nurhaliza" {
		t.Fatalf("nama tersimpan: %q %q %v", regName, certName, err)
	}
	if n := count(t, owner, `SELECT count(*) FROM audit_log WHERE action = 'certificate.reissued' AND entity_id = $1
		AND details->>'name_changed' = 'true' AND details_text NOT LIKE '%Siti%' AND details_text NOT LIKE '%siti%'`, ids["siti"]); n != 1 {
		t.Fatalf("audit reissue tanpa nilai nama = %d", n)
	}
	// Reissue tanpa nama (klien lama, skrip e2e) tetap jalan dan nama tidak berubah.
	if code, out = call("POST", orgPath+"/certificates/"+ids["budi"]+"/reissue", `{"reason_code":"file_corrupt"}`); code != 200 ||
		out["version"] != float64(2) || out["certificate"].(map[string]any)["recipient_name"] != "Budi Santoso" {
		t.Fatalf("reissue tanpa nama: %d %v", code, out)
	}
	if code, out = call("GET", list, ""); code != 200 || out["needs_check_count"] != float64(1) {
		t.Fatalf("needs_check_count setelah koreksi: %d %v", code, out)
	}

	vres, err := audit.Verify(ctx, pg.App, kr)
	if err != nil || !vres.Valid() {
		t.Fatalf("audit: %+v %v", vres, err)
	}
}
