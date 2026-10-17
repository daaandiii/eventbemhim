//go:build integration

package ops

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

// Rincian email per status/alasan, kartu peringatan, dan invarian email_blocked_24h (BL-41)
// pada skema hasil migrasi dengan role app.
func TestEmailBreakdownSQL(t *testing.T) {
	pool, _ := testutil.StartPostgres(t)
	ctx := t.Context()
	ins := func(status, reason string, age time.Duration) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO email_log (id, template, to_masked, to_hash, status, suppress_reason, created_at)
			VALUES ($1::uuid, 'ticket_ready', 'a***@kampus.ac.id', 'h', $2, nullif($3, ''), now() - make_interval(secs => $4))`,
			uuid.NewV7().String(), status, reason, age.Seconds()); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		ins("sent", "", time.Hour)
	}
	ins("failed", "", 2*time.Hour)
	ins("deferred", "global_quota", 10*time.Minute)
	ins("deferred", "max_sends", 30*time.Minute)
	ins("suppressed", "not_allowlisted", time.Hour)
	ins("suppressed", "not_allowlisted", 3*time.Hour)
	ins("suppressed", "delivery_log", time.Hour)
	ins("suppressed", "reserved_domain", time.Hour)
	ins("suppressed", "not_allowlisted", 30*time.Hour) // di luar jendela 24 jam

	flowOf := func(s *Service, key string) int64 {
		for _, f := range s.Flows(ctx) {
			if f.Key == key {
				return f.Count
			}
		}
		t.Fatalf("flow %s hilang", key)
		return 0
	}
	sandbox := NewService(deps.Deps{DB: db.New(pool, nil, nil)}, env(nil))
	if n := flowOf(sandbox, "email_blocked_24h"); n != 3 { // 2 not_allowlisted + 1 max_sends
		t.Fatalf("email_blocked_24h sandbox = %d, mau 3", n)
	}
	prod := NewService(deps.Deps{DB: db.New(pool, nil, nil)}, env(map[string]string{"TRIPAY_BASE_URL": "https://tripay.co.id/api"}))
	if n := flowOf(prod, "email_blocked_24h"); n != 4 { // + mode log di produksi
		t.Fatalf("email_blocked_24h produksi = %d, mau 4", n)
	}

	b, err := sandbox.EmailBreakdown(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, e := range b {
		got[e.Status+":"+e.Reason] = e.Count
		if e.Label == "" || (e.Level != "info" && e.Level != "warning") {
			t.Errorf("rincian tanpa label/level: %+v", e)
		}
	}
	want := map[string]int64{"sent:": 3, "failed:": 1, "deferred:global_quota": 1, "deferred:max_sends": 1,
		"suppressed:not_allowlisted": 2, "suppressed:delivery_log": 1, "suppressed:reserved_domain": 1}
	if len(got) != len(want) {
		t.Fatalf("rincian = %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %d, mau %d (semua: %v)", k, got[k], v, got)
		}
	}

	// Respons /admin/integrations/flows: emails_24h lama tetap ada (kompatibel), plus rincian dan kartu.
	rec := httptest.NewRecorder()
	prod.handleFlows(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/integrations/flows", nil))
	var out struct {
		Emails    map[string]int64 `json:"emails_24h"`
		Breakdown []EmailReason    `json:"email_breakdown_24h"`
		Warnings  []EmailWarning   `json:"email_warnings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
		t.Fatalf("flows: %d %v", rec.Code, err)
	}
	if out.Emails["sent"] != 3 || out.Emails["suppressed"] != 4 || out.Emails["deferred"] != 2 || len(out.Breakdown) != 7 {
		t.Fatalf("emails_24h = %v, rincian %d", out.Emails, len(out.Breakdown))
	}
	keys := map[string]string{}
	for _, w := range out.Warnings {
		keys[w.Key] = w.Level
	}
	wantCards := map[string]string{"failed": "warning", "deferred:global_quota": "info", "deferred:max_sends": "warning",
		"suppressed:not_allowlisted": "warning", "suppressed:delivery_log": "warning"}
	if len(keys) != len(wantCards) {
		t.Fatalf("kartu = %v", keys)
	}
	for k, lvl := range wantCards {
		if keys[k] != lvl {
			t.Errorf("kartu %s = %q, mau %q", k, keys[k], lvl)
		}
	}
}
