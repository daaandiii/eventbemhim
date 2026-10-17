//go:build integration

package attendance

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/absensiclient"
	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

const testKey = "k1:000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

// fakeAbsensi meniru endpoint perangkat & check-in mitra.
func fakeAbsensi(t *testing.T, eventID string, checkins *atomic.Int32) *httptest.Server {
	devID := "0190a0b0-0000-7000-8000-0000000000d1"
	mux := http.NewServeMux()
	mux.HandleFunc("POST /absensi/api/v1/devices", func(w http.ResponseWriter, r *http.Request) {
		var in absensiclient.DeviceCreate
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.EventRef != eventID || in.Label == "" || !in.ValidUntil.After(in.ValidFrom) {
			w.WriteHeader(422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(absensiclient.DeviceCreated{Device: absensiclient.Device{ID: devID, EventRef: in.EventRef,
			Label: in.Label, Status: "pending_enroll", ValidFrom: in.ValidFrom, ValidUntil: in.ValidUntil, CreatedAt: time.Now()},
			EnrollToken: "tok-rahasia", EnrollCode: "ABCD2345", EnrollExpiresAt: time.Now().Add(15 * time.Minute)})
	})
	mux.HandleFunc("GET /absensi/api/v1/devices", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		items := []absensiclient.Device{}
		if r.URL.Query().Get("event_ref") == eventID {
			items = append(items, absensiclient.Device{ID: devID, EventRef: eventID, Label: "Gerbang A", Status: "active"})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "pagination": map[string]any{}})
	})
	mux.HandleFunc("DELETE /absensi/api/v1/devices/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /absensi/api/v1/passes/{ref}/checkin", func(w http.ResponseWriter, r *http.Request) {
		checkins.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"result": "VALID", "scan_id": "s", "client_scan_id": "c",
			"event_ref": eventID, "entry_method": "manual", "scanned_at": time.Now(), "received_at": time.Now()})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestPanelAttendanceFlow(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	owner := testutil.Conn(t, pg.OwnerDSN)
	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := owner.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v", err)
		}
		return id
	}
	org := one(`INSERT INTO organizations (slug, name, short_code) VALUES ('bem', 'BEM', 'BEM') RETURNING id::text`)
	otherOrg := one(`INSERT INTO organizations (slug, name, short_code) VALUES ('lain', 'Lain', 'LAIN') RETURNING id::text`)
	ev := one(`INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity) VALUES ($1::uuid, 'Seminar', 'published',
		now() - interval '1 hour', now() + interval '1 hour', 10) RETURNING id::text`, org)
	panitia := one(`INSERT INTO users (email, full_name) VALUES ('p@x.id', 'Panitia') RETURNING id::text`)
	uid := one(`INSERT INTO users (email, full_name) VALUES ('u@x.id', 'Peserta Satu') RETURNING id::text`)
	reg := one(`INSERT INTO registrations (event_id, org_id, user_id, status) VALUES ($1::uuid, $2::uuid, $3::uuid, 'confirmed') RETURNING id::text`, ev, org, uid)
	one(`INSERT INTO tickets (registration_id, event_id, org_id, user_id, short_code) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'ABCD2345') RETURNING id::text`, reg, ev, org, uid)

	var checkins atomic.Int32
	srv := fakeAbsensi(t, ev, &checkins)
	cli, err := absensiclient.New(srv.URL, "kunci-uji")
	if err != nil {
		t.Fatal(err)
	}
	kr, _ := audit.ParseKeys(testKey)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	base, _ := platform.ParseBaseURL("https://bemhim.dandi.biz.id")
	d := deps.Deps{DB: db.New(pg.App, audit.NewChain(kr, log), log), Log: log, Clock: deps.SystemClock{},
		Cfg: platform.Config{PublicBaseURL: base}, Absensi: cli}
	p := &authn.Principal{UserID: uuid.MustParse(panitia), Role: "participant", Verified: true}
	inject := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithPrincipal(r.Context(), p)))
		})
	}
	reg2 := httpx.NewRegistrar(chi.NewRouter(), map[httpx.Policy]httpx.Guard{httpx.OrgMember: httpx.KetuaGuard(inject), httpx.Participant: inject,
		httpx.Admin: inject, httpx.Internal: inject})
	Register(reg2, d)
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
		reg2.Router().ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	evPath := "/orgs/" + org + "/events/" + ev

	// Gerbang: buat, daftar, cabut; org lain 404.
	code, out := call("POST", evPath+"/gates", `{"label":"Gerbang A"}`)
	if code != 201 || out["enroll_token"] != "tok-rahasia" || !strings.HasSuffix(out["enroll_url"].(string), "/absensi/pasang#t=tok-rahasia") {
		t.Fatalf("buat gerbang: %d %v", code, out)
	}
	if code, out = call("GET", evPath+"/gates", ""); code != 200 || len(out["items"].([]any)) != 1 {
		t.Fatalf("daftar gerbang: %d %v", code, out)
	}
	if code, _ = call("DELETE", evPath+"/gates/0190a0b0-0000-7000-8000-0000000000d1", ""); code != 204 {
		t.Fatalf("cabut gerbang: %d", code)
	}
	if code, _ = call("DELETE", evPath+"/gates/0190a0b0-0000-7000-8000-0000000000ff", ""); code != 404 {
		t.Fatalf("cabut perangkat asing: %d", code)
	}
	if code, _ = call("GET", "/orgs/"+otherOrg+"/events/"+ev+"/gates", ""); code != 404 {
		t.Fatalf("event org lain harus 404: %d", code)
	}

	// Sinkronkan ulang gerbang: 202 + jumlah tiket, putaran latar memanggil resyncFn, diaudit; org lain 404.
	var resynced atomic.Int32
	orig := resyncFn
	resyncFn = func(_ context.Context, _ deps.Deps, eventID string) (int, error) {
		if eventID == ev {
			resynced.Add(1)
		}
		return 1, nil
	}
	t.Cleanup(func() { resyncFn = orig })
	if code, out = call("POST", evPath+"/gates/resync", ""); code != 202 || out["queued"] != float64(1) {
		t.Fatalf("resync gerbang: %d %v", code, out)
	}
	resyncWG.Wait()
	if resynced.Load() != 1 {
		t.Fatalf("resyncFn dipanggil %d kali", resynced.Load())
	}
	var resyncAudits int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'gates.resync_requested' AND entity_id = $1`, ev).Scan(&resyncAudits); err != nil || resyncAudits != 1 {
		t.Fatalf("audit resync: %d %v", resyncAudits, err)
	}
	if code, _ = call("POST", "/orgs/"+otherOrg+"/events/"+ev+"/gates/resync", ""); code != 404 {
		t.Fatalf("resync event org lain harus 404: %d", code)
	}

	// Check-in manual: alasan wajib, sukses sekali, kedua 409.
	if code, _ = call("POST", evPath+"/attendances/manual", `{"registration_id":"`+reg+`","reason":"x"}`); code != 422 {
		t.Fatalf("alasan pendek: %d", code)
	}
	if code, out = call("POST", evPath+"/attendances/manual", `{"registration_id":"`+reg+`","reason":"HP peserta mati"}`); code != 201 {
		t.Fatalf("manual: %d %v", code, out)
	}
	if code, _ = call("POST", evPath+"/attendances/manual", `{"registration_id":"`+reg+`","reason":"HP peserta mati"}`); code != 409 {
		t.Fatalf("manual kedua: %d", code)
	}
	if checkins.Load() != 1 {
		t.Fatalf("sinkron ke mitra = %d, want 1", checkins.Load())
	}
	code, out = call("GET", evPath+"/attendance-summary", "")
	if code != 200 || out["attended"].(float64) != 1 || out["confirmed"].(float64) != 1 || out["not_attended"].(float64) != 0 {
		t.Fatalf("summary: %d %v", code, out)
	}
	var src, method string
	if err := owner.QueryRow(ctx, `SELECT source, entry_method FROM attendances WHERE registration_id = $1::uuid`, reg).Scan(&src, &method); err != nil || src != "panel" || method != "panel" {
		t.Fatalf("attendance panel: %s %s %v", src, method, err)
	}
	var n int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE event_type = 'attendance.recorded'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("outbox: %d %v", n, err)
	}
}
