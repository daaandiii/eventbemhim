//go:build integration

package events

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/absensiclient"
	"github.com/daaandiii/eventbemhim/backend/internal/absensisync"
	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

// fakeGates meniru GET /absensi/api/v1/devices mitra: satu perangkat aktif
// dengan masa berlaku tetap (until) dan satu perangkat dicabut.
type fakeGates struct {
	until atomic.Value // time.Time
	fail  atomic.Bool
	calls atomic.Int32
}

func (f *fakeGates) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.calls.Add(1)
	if f.fail.Load() || !strings.HasSuffix(r.URL.Path, "/devices") {
		http.Error(w, `{"code":"INTERNAL"}`, http.StatusInternalServerError)
		return
	}
	until := f.until.Load().(time.Time)
	revoked := until.Add(-time.Hour)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(absensiclient.DeviceList{Items: []absensiclient.Device{
		{ID: "11111111-1111-4111-8111-111111111111", EventRef: r.URL.Query().Get("event_ref"), Label: "Gerbang A",
			Status: "active", ValidFrom: until.Add(-12 * time.Hour), ValidUntil: until},
		{ID: "22222222-2222-4222-8222-222222222222", EventRef: r.URL.Query().Get("event_ref"), Label: "Gerbang lama",
			Status: "revoked", ValidFrom: until.Add(-12 * time.Hour), ValidUntil: until, RevokedAt: &revoked},
	}})
}

// recordingPasses meniru PUT /passes mitra dan menyimpan permintaan terakhir.
type recordingPasses struct{ last absensiclient.PassUpsert }

func (r *recordingPasses) PutPass(_ context.Context, _ string, in absensiclient.PassUpsert) (*absensiclient.PassUpsertResult, error) {
	r.last = in
	return &absensiclient.PassUpsertResult{}, nil
}

func warningCodes(t *testing.T, out map[string]any) string {
	t.Helper()
	var codes []string
	ws, _ := out["warnings"].([]any)
	for _, w := range ws {
		m, _ := w.(map[string]any)
		code, _ := m["code"].(string)
		codes = append(codes, code)
		if msg, _ := m["message"].(string); msg == "" || strings.Contains(msg, "—") {
			t.Fatalf("pesan peringatan %s kosong atau memuat em-dash: %q", code, msg)
		}
	}
	return strings.Join(codes, ",")
}

// TestSiklusEventKontakSlugJadwal: kontak event/org (BL-29), pagar slug, outbox
// jadwal/lokasi/batal dengan versi, versi tiket naik saat jendela pass bergeser,
// peringatan harga dan perangkat gerbang (BL-31, validasi harga).
func TestSiklusEventKontakSlugJadwal(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	owner := testutil.Conn(t, pg.OwnerDSN)
	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := owner.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
		return id
	}
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := owner.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("count: %v\n%s", err, sql)
		}
		return n
	}
	org := one(`INSERT INTO organizations (slug, name, short_code) VALUES ('bem-kontak', 'BEM Kontak', 'BEMK') RETURNING id::text`)
	panitia := one(`INSERT INTO users (email, full_name) VALUES ('panitia@kontak.id', 'Panitia') RETURNING id::text`)

	gates := &fakeGates{}
	srv := httptest.NewServer(gates)
	defer srv.Close()
	abs, err := absensiclient.New(srv.URL, "kunci-uji")
	if err != nil {
		t.Fatal(err)
	}
	kr, _ := audit.ParseKeys(testKey)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := deps.Deps{DB: db.New(pg.App, audit.NewChain(kr, log), log), Log: log, Clock: deps.SystemClock{}, Absensi: abs}
	p := &authn.Principal{UserID: uuid.MustParse(panitia), Role: "participant", Verified: true}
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
	ver := func(m map[string]any) string { return strconv.Itoa(int(m["version"].(float64))) }

	// 1) Kontak org (cadangan) dinormalkan; nomor non-Indonesia ditolak.
	code, out := call("PUT", "/orgs/"+org+"/contact", `{"contact_name":" Sekretariat  BEM ","contact_whatsapp":"0812-1111-2222",
		"contact_email":"bem@unipi.ac.id","group_link":"https://chat.whatsapp.com/orgbem"}`)
	if code != 200 || out["contact_whatsapp"] != "+6281211112222" || out["contact_name"] != "Sekretariat BEM" {
		t.Fatalf("PUT kontak org: %d %v", code, out)
	}
	if code, out = call("PUT", "/orgs/"+org+"/contact", `{"contact_whatsapp":"+1 202 555 0100"}`); code != 422 || out["code"] != "INVALID_CONTACT_WHATSAPP" {
		t.Fatalf("WA asing: %d %v", code, out)
	}
	if code, out = call("GET", "/orgs/"+org+"/contact", ""); code != 200 || out["contact_email"] != "bem@unipi.ac.id" {
		t.Fatalf("GET kontak org: %d %v", code, out)
	}

	// 2) Harga: 1..999 ditolak; di bawah Rp10.000 diterima dengan peringatan VA.
	starts := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Minute)
	ends := starts.Add(3 * time.Hour)
	body := func(slug string, price int, extra string) string {
		return `{"slug":"` + slug + `","title":"Seminar Kontak","venue":"Aula A","starts_at":"` + starts.Format(time.RFC3339) +
			`","ends_at":"` + ends.Format(time.RFC3339) + `","capacity":50,"price_idr":` + strconv.Itoa(price) + extra + `}`
	}
	if code, out = call("POST", "/orgs/"+org+"/events", body("seminar-murah", 500, "")); code != 422 || out["code"] != "INVALID_PRICE" {
		t.Fatalf("harga 500: %d %v", code, out)
	}
	if code, out = call("POST", "/orgs/"+org+"/events", body("seminar-email", 5000, `,"contact_email":"bukan email"`)); code != 422 ||
		out["code"] != "INVALID_CONTACT_EMAIL" {
		t.Fatalf("email salah: %d %v", code, out)
	}
	code, out = call("POST", "/orgs/"+org+"/events", body("seminar-kontak", 5000, ""))
	if code != 201 || warningCodes(t, out) != WarnPriceNoVA {
		t.Fatalf("buat event Rp5.000: %d %v", code, out)
	}
	ev := out["id"].(string)
	path := "/orgs/" + org + "/events/" + ev
	if c, _ := out["contact"].(map[string]any); c == nil || c["name"] != "Sekretariat BEM" || out["contact_name"] != nil {
		t.Fatalf("kontak cadangan org: %v", out)
	}

	// 3) Terbitkan; slug sama tetap boleh (form panel selalu mengirim slug), slug baru 409.
	code, out = call("PATCH", path, `{"status":"published","slug":"seminar-kontak","version":`+ver(out)+`}`)
	if code != 200 || out["status"] != "published" {
		t.Fatalf("terbitkan: %d %v", code, out)
	}
	if code, out2 := call("PATCH", path, `{"slug":"seminar-baru","version":`+ver(out)+`}`); code != 409 || out2["code"] != "SLUG_LOCKED" {
		t.Fatalf("slug setelah terbit: %d %v", code, out2)
	}

	// 4) Narahubung event menggantikan narahubung org; tautan grup tetap cadangan org.
	code, out = call("PATCH", path, `{"contact_name":"Rina","contact_whatsapp":"081233334444","version":`+ver(out)+`}`)
	if code != 200 || out["contact_whatsapp"] != "+6281233334444" {
		t.Fatalf("kontak event: %d %v", code, out)
	}
	code, pub := call("GET", "/events/seminar-kontak", "")
	c, _ := pub["contact"].(map[string]any)
	if code != 200 || c == nil || c["name"] != "Rina" || c["email"] != nil || c["group_link"] != "https://chat.whatsapp.com/orgbem" ||
		c["whatsapp_url"] != "https://wa.me/6281233334444" {
		t.Fatalf("kontak publik: %d %v", code, pub["contact"])
	}

	// 5) Peserta dengan tiket tersinkron; jadwal diundur sehari.
	user := one(`INSERT INTO users (email, full_name) VALUES ('peserta@kontak.id', 'Peserta') RETURNING id::text`)
	regID := one(`INSERT INTO registrations (event_id, org_id, user_id, status, amount_idr, confirmed_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'confirmed', 5000, now()) RETURNING id::text`, ev, org, user)
	ticket := one(`INSERT INTO tickets (registration_id, event_id, org_id, user_id, code, short_code, absensi_synced_version)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'ABCDEFGHJKMNPQRSTVWXYZ0123456789', 'ABCDEFGH', 1) RETURNING id::text`,
		regID, ev, org, user)
	gates.until.Store(ends.Add(2 * time.Hour)) // perangkat dibuat dengan jendela bawaan lama
	newEnds := ends.Add(24 * time.Hour)
	code, out = call("PATCH", path, `{"starts_at":"`+starts.Add(24*time.Hour).Format(time.RFC3339)+`","ends_at":"`+
		newEnds.Format(time.RFC3339)+`","version":`+ver(out)+`}`)
	if code != 200 {
		t.Fatalf("undur jadwal: %d %v", code, out)
	}
	if got := warningCodes(t, out); got != WarnPriceNoVA+","+WarnTicketWindowsResync+","+WarnGateDevicesExpire {
		t.Fatalf("peringatan undur jadwal = %q", got)
	}
	evVer := int(out["version"].(float64))
	if n := count(`SELECT count(*) FROM outbox WHERE event_type = 'event.rescheduled' AND aggregate_id = $1
		AND (payload->>'version')::int = $2 AND payload->>'event_id' = $1`, ev, evVer); n != 1 {
		t.Fatalf("outbox event.rescheduled versi %d = %d", evVer, n)
	}
	if n := count(`SELECT version FROM tickets WHERE id = $1::uuid`, ticket); n != 2 {
		t.Fatalf("versi tiket = %d, mau 2 (pass disinkron ulang)", n)
	}
	if n := count(`SELECT count(*) FROM tickets WHERE id = $1::uuid AND absensi_synced_version < version`, ticket); n != 1 {
		t.Fatal("tiket harus masuk antrean sweeper absensi-sync")
	}
	// Alur sinkron yang ada: sweeper absensi-sync mengirim PUT pass berversi dengan jendela baru
	// (valid_from = starts_at - 3 jam, valid_until = ends_at + close_grace).
	passes := &recordingPasses{}
	syncer := &absensisync.Service{DB: d.DB, Client: passes, Log: log, GateOpenBefore: 3 * time.Hour}
	if n, err := syncer.SweepOnce(ctx, 50); err != nil || n != 1 {
		t.Fatalf("sweeper: %d %v", n, err)
	}
	got := passes.last
	if got.Version != 2 || !got.ValidFrom.Equal(starts.Add(24*time.Hour).Add(-3*time.Hour)) || !got.ValidUntil.Equal(newEnds.Add(2*time.Hour)) {
		t.Fatalf("PUT pass: versi %d, jendela %v s.d. %v", got.Version, got.ValidFrom, got.ValidUntil)
	}
	if n := count(`SELECT absensi_synced_version FROM tickets WHERE id = $1::uuid`, ticket); n != 2 {
		t.Fatalf("absensi_synced_version = %d, mau 2", n)
	}

	// 6) Simpan ulang form tanpa perubahan (semua field dikirim): tanpa outbox, versi tiket tetap.
	same := `{"title":"Seminar Kontak","slug":"seminar-kontak","venue":"Aula A","starts_at":"` + starts.Add(24*time.Hour).Format(time.RFC3339) +
		`","ends_at":"` + newEnds.Format(time.RFC3339) + `","capacity":50,"price_idr":5000,"version":` + ver(out) + `}`
	if code, out = call("PATCH", path, same); code != 200 || strings.Contains(warningCodes(t, out), WarnTicketWindowsResync) {
		t.Fatalf("simpan tanpa perubahan: %d %v", code, out)
	}
	if n := count(`SELECT count(*) FROM outbox WHERE aggregate_id = $1 AND event_type LIKE 'event.%'`, ev); n != 1 {
		t.Fatalf("outbox event.* = %d, mau tetap 1", n)
	}
	if n := count(`SELECT version FROM tickets WHERE id = $1::uuid`, ticket); n != 2 {
		t.Fatalf("versi tiket berubah tanpa perubahan jadwal: %d", n)
	}

	// 7) Lokasi berubah: event.venue_changed; masa tenggang berubah: tiket naik tanpa event.rescheduled.
	if code, out = call("PATCH", path, `{"venue":"Aula B","version":`+ver(out)+`}`); code != 200 {
		t.Fatalf("ubah lokasi: %d %v", code, out)
	}
	if n := count(`SELECT count(*) FROM outbox WHERE event_type = 'event.venue_changed' AND aggregate_id = $1`, ev); n != 1 {
		t.Fatalf("outbox event.venue_changed = %d", n)
	}
	gates.fail.Store(true)
	if code, out = call("PATCH", path, `{"close_grace_minutes":180,"version":`+ver(out)+`}`); code != 200 ||
		!strings.Contains(warningCodes(t, out), WarnGateDevicesUnknown) {
		t.Fatalf("ubah masa tenggang (mitra gagal): %d %v", code, out)
	}
	if n := count(`SELECT version FROM tickets WHERE id = $1::uuid`, ticket); n != 3 {
		t.Fatalf("versi tiket setelah ubah masa tenggang = %d, mau 3", n)
	}
	if n := count(`SELECT count(*) FROM outbox WHERE event_type = 'event.rescheduled' AND aggregate_id = $1`, ev); n != 1 {
		t.Fatalf("masa tenggang bukan perubahan jadwal untuk peserta: %d", n)
	}

	// 8) Event lama berharga Rp500 tetap bisa disunting (peringatan), lalu dibatalkan → event.cancelled.
	legacy := one(`INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity, price_idr, created_by, published_at)
		VALUES ($1::uuid, 'Lama', 'published', now() + interval '3 day', now() + interval '4 day', 10, 500, $2::uuid, now())
		RETURNING id::text`, org, panitia)
	lpath := "/orgs/" + org + "/events/" + legacy
	if code, out = call("PATCH", lpath, `{"title":"Lama Disunting","version":1}`); code != 200 || warningCodes(t, out) != WarnPriceBelowMinimum {
		t.Fatalf("sunting event lama: %d %v", code, out)
	}
	if code, out = call("PATCH", lpath, `{"status":"cancelled","version":`+ver(out)+`}`); code != 200 || out["status"] != "cancelled" {
		t.Fatalf("batal event: %d %v", code, out)
	}
	if n := count(`SELECT count(*) FROM outbox WHERE event_type = 'event.cancelled' AND aggregate_id = $1 AND payload->>'event_id' = $1`, legacy); n != 1 {
		t.Fatalf("outbox event.cancelled = %d", n)
	}

	// 9) Audit utuh, tanpa nilai kontak (PII) di details.
	vres, err := audit.Verify(ctx, pg.App, kr)
	if err != nil || !vres.Valid() {
		t.Fatalf("audit: %+v %v", vres, err)
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE action = 'org.contact_updated'`); n != 1 {
		t.Fatalf("audit org.contact_updated = %d", n)
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE details_text LIKE '%+6281%' OR details_text LIKE '%Rina%'
		OR details_text LIKE '%unipi.ac.id%'`); n != 0 {
		t.Fatalf("details audit memuat nilai kontak (%d baris)", n)
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE action = 'event.updated' AND details_text LIKE '%contact_whatsapp%'`); n < 1 {
		t.Fatal("audit event.updated harus mencatat nama field kontak")
	}
}
