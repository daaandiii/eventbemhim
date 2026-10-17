//go:build integration

package admin_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/admin"
	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/auth"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/org"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

const adminEmail = "admin.dsr@example.com"

// BL-80: permintaan hak subjek dicatat, dipantau tenggatnya, lalu diekspor atau
// dihapus atas nama subjek dengan logika /me/export dan /me/erase; semua diaudit.
func TestDSRAdminFlow(t *testing.T) {
	t.Setenv("AUTH_CODE_KEY", strings.Repeat("ab", 32))
	pg := testutil.Start(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	kr, err := audit.ParseKeys("k1:" + strings.Repeat("cd", 32))
	if err != nil {
		t.Fatal(err)
	}
	d := db.New(pg.App, audit.NewChain(kr, log), log)
	base, _ := platform.ParseBaseURL("http://localhost:3017")
	iss, err := authn.NewIssuer("j1:"+strings.Repeat("ef", 32), base.String(), base.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	dp := deps.Deps{Cfg: platform.Config{PublicBaseURL: base, AdminEmails: []string{adminEmail}}, Log: log, DB: d, JWT: iss,
		Clock: deps.SystemClock{}, HTTP: &http.Client{Timeout: 5 * time.Second}}
	r := chi.NewRouter()
	r.Use(authn.Authenticate(iss, auth.NewLoader(pg.App, dp.Cfg.AdminEmails)))
	reg := httpx.NewRegistrar(r, authn.Guards(org.NewMembership(d)))
	admin.Register(reg, dp)
	if err := reg.CheckPolicies(); err != nil {
		t.Fatal(err)
	}

	newUser := func(email string) (uuid.UUID, string) {
		t.Helper()
		var id string
		if err := pg.App.QueryRow(ctx, `INSERT INTO users (email, full_name, password_hash, email_verified_at, adult_confirmed_at)
			VALUES ($1, 'Uji DSR', 'x', now(), now()) RETURNING id::text`, email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		uid := uuid.MustParse(id)
		tok, _, err := iss.Sign(uid, 0)
		if err != nil {
			t.Fatal(err)
		}
		return uid, tok
	}
	adminID, adminTok := newUser(adminEmail)
	subjectID, subjectTok := newUser("subjek@example.com")
	payingID, _ := newUser("masih.bayar@example.com")
	_, userTok := newUser("peserta@example.com")
	if _, err := pg.App.Exec(ctx, `INSERT INTO refresh_tokens (user_id, family, hash, expires_at) VALUES ($1, gen_random_uuid(), '\x01', now() + interval '1 day')`,
		subjectID.String()); err != nil {
		t.Fatal(err)
	}

	do := func(method, path, tok string, body any) (*httptest.ResponseRecorder, map[string]any) {
		t.Helper()
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		}
		req := httptest.NewRequest(method, "/api/v1"+path, rd)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec, out
	}
	want := func(rec *httptest.ResponseRecorder, body map[string]any, status int, code, what string) {
		t.Helper()
		if rec.Code != status || (code != "" && body["code"] != code) {
			t.Fatalf("%s: %d %s, mau %d %s", what, rec.Code, rec.Body.String(), status, code)
		}
	}
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := pg.App.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Otorisasi: anon 401, peserta 403.
	rec, body := do("GET", "/admin/dsr-requests", "", nil)
	want(rec, body, 401, "", "anon")
	rec, body = do("GET", "/admin/dsr-requests", userTok, nil)
	want(rec, body, 403, "", "peserta")

	// Validasi pembuatan.
	for _, c := range []struct {
		body   map[string]any
		status int
		code   string
	}{
		{map[string]any{"kind": "access"}, 400, "INVALID_SUBJECT"},
		{map[string]any{"email": "subjek@example.com", "user_id": subjectID.String(), "kind": "access"}, 400, "INVALID_SUBJECT"},
		{map[string]any{"email": "subjek@example.com", "kind": "hapus"}, 400, "INVALID_KIND"},
		{map[string]any{"email": "tidak.ada@example.com", "kind": "access"}, 404, "SUBJECT_NOT_FOUND"},
		{map[string]any{"email": "subjek@example.com", "kind": "access", "received_at": time.Now().Add(time.Hour)}, 400, "INVALID_RECEIVED_AT"},
		{map[string]any{"email": "subjek@example.com", "kind": "access", "note": strings.Repeat("x", 1001)}, 400, "INVALID_NOTE"},
	} {
		rec, body := do("POST", "/admin/dsr-requests", adminTok, c.body)
		want(rec, body, c.status, c.code, "validasi")
	}

	// 1. Permintaan akses (diterima 4 hari lalu = lewat tenggat).
	received := time.Now().Add(-96 * time.Hour).UTC().Truncate(time.Second)
	rec, access := do("POST", "/admin/dsr-requests", adminTok, map[string]any{"email": "Subjek@Example.com", "kind": "access",
		"received_at": received, "note": "Diterima lewat email pengendali."})
	want(rec, access, 201, "", "buat permintaan akses")
	accessID := access["id"].(string)
	due, _ := time.Parse(time.RFC3339Nano, access["due_at"].(string))
	if access["status"] != "received" || access["user_id"] != subjectID.String() || access["subject_email"] != "subjek@example.com" ||
		!due.Equal(received.Add(72*time.Hour)) || access["overdue"] != true || access["created_by"] != adminID.String() {
		t.Fatalf("permintaan akses = %v", access)
	}
	rec, list := do("GET", "/admin/dsr-requests?status=open", adminTok, nil)
	want(rec, list, 200, "", "daftar")
	summary := list["summary"].(map[string]any)
	if len(list["items"].([]any)) != 1 || summary["open"] != float64(1) || summary["overdue"] != float64(1) {
		t.Fatalf("daftar = %v", list)
	}
	rec, body = do("GET", "/admin/dsr-requests?status=aneh", adminTok, nil)
	want(rec, body, 400, "INVALID_STATUS", "status aneh")
	rec, body = do("GET", "/admin/dsr-requests/"+uuid.NewV7().String(), adminTok, nil)
	want(rec, body, 404, "NOT_FOUND", "permintaan tidak ada")
	rec, body = do("GET", "/admin/dsr-requests/bukan-uuid", adminTok, nil)
	want(rec, body, 404, "NOT_FOUND", "id rusak")

	// Ekspor atas nama subjek: isi = /me/export, audit user.data_exported pelaku admin.
	rec, exp := do("GET", "/admin/dsr-requests/"+accessID+"/export", adminTok, nil)
	want(rec, exp, 200, "", "ekspor")
	if !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment;") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("header ekspor = %v", rec.Header())
	}
	if u := exp["user"].(map[string]any); u["email"] != "subjek@example.com" || u["id"] != subjectID.String() {
		t.Fatalf("ekspor user = %v", exp["user"])
	}
	if count(`SELECT count(*) FROM audit_log WHERE action = 'user.data_exported' AND actor_type = 'admin' AND actor_id = $1
		AND subject_user_id = $2::uuid AND details->>'dsr_id' = $3`, adminID.String(), subjectID.String(), accessID) != 1 {
		t.Fatal("audit ekspor atas nama subjek tidak sesuai")
	}

	// Status: diproses -> tolak tanpa catatan ditolak -> selesai -> final.
	rec, body = do("PATCH", "/admin/dsr-requests/"+accessID, adminTok, map[string]any{"status": "in_progress"})
	want(rec, body, 200, "", "diproses")
	if body["handled_by"] != adminID.String() || body["handled_by_email"] != adminEmail {
		t.Fatalf("handled_by = %v", body)
	}
	rec, body = do("PATCH", "/admin/dsr-requests/"+accessID, adminTok, map[string]any{"status": "received"})
	want(rec, body, 422, "INVALID_TRANSITION", "mundur ke diterima")
	rec, body = do("PATCH", "/admin/dsr-requests/"+accessID, adminTok, map[string]any{"status": "rejected", "note": ""})
	want(rec, body, 422, "NOTE_REQUIRED", "tolak tanpa alasan")
	rec, body = do("PATCH", "/admin/dsr-requests/"+accessID, adminTok, map[string]any{"status": "completed"})
	want(rec, body, 200, "", "selesai")
	if body["resolved_at"] == nil || body["overdue"] != false {
		t.Fatalf("selesai = %v", body)
	}
	rec, body = do("PATCH", "/admin/dsr-requests/"+accessID, adminTok, map[string]any{"note": "ubah"})
	want(rec, body, 409, "DSR_CLOSED", "ubah permintaan final")
	rec, body = do("GET", "/admin/dsr-requests/"+accessID+"/export", adminTok, nil)
	want(rec, body, 409, "DSR_CLOSED", "ekspor permintaan final")

	// 2. Penghapusan: jenis harus erasure; pembayaran berjalan menahan penghapusan.
	rec, access2 := do("POST", "/admin/dsr-requests", adminTok, map[string]any{"user_id": subjectID.String(), "kind": "access"})
	want(rec, access2, 201, "", "permintaan akses kedua")
	rec, body = do("POST", "/admin/dsr-requests/"+access2["id"].(string)+"/erase", adminTok, map[string]any{"confirm": "HAPUS"})
	want(rec, body, 409, "DSR_KIND_MISMATCH", "hapus lewat permintaan akses")

	var orgID, eventID, regID string
	if err := pg.App.QueryRow(ctx, `INSERT INTO organizations (slug, name, short_code) VALUES ('bem-dsr', 'BEM DSR', 'BEMDSR') RETURNING id::text`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	if err := pg.App.QueryRow(ctx, `INSERT INTO events (org_id, slug, title, status, starts_at, ends_at, capacity, price_idr, published_at)
		VALUES ($1, 'seminar-dsr', 'Seminar DSR', 'published', now() + interval '2 days', now() + interval '2 days 3 hours', 20, 25000, now())
		RETURNING id::text`, orgID).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	if err := pg.App.QueryRow(ctx, `INSERT INTO registrations (event_id, org_id, user_id, status, hold_until, amount_idr)
		VALUES ($1, $2, $3, 'pending_payment', now() + interval '15 minutes', 25000) RETURNING id::text`, eventID, orgID, payingID.String()).Scan(&regID); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.App.Exec(ctx, `INSERT INTO payments (registration_id, event_id, org_id, merchant_ref, method, status, amount)
		VALUES ($1, $2, $3, 'EBH-' || replace(gen_random_uuid()::text, '-', ''), 'QRIS', 'UNPAID', 25000)`, regID, eventID, orgID); err != nil {
		t.Fatal(err)
	}
	rec, paying := do("POST", "/admin/dsr-requests", adminTok, map[string]any{"email": "masih.bayar@example.com", "kind": "erasure"})
	want(rec, paying, 201, "", "permintaan hapus (masih bayar)")
	rec, body = do("POST", "/admin/dsr-requests/"+paying["id"].(string)+"/erase", adminTok, map[string]any{"confirm": "HAPUS"})
	want(rec, body, 409, "PAYMENT_IN_PROGRESS", "hapus saat pembayaran berjalan")
	if count(`SELECT count(*) FROM users WHERE id = $1::uuid AND erased_at IS NULL`, payingID.String()) != 1 ||
		count(`SELECT count(*) FROM dsr_requests WHERE id = $1::uuid AND status = 'received'`, paying["id"]) != 1 {
		t.Fatal("penghapusan yang gagal harus dibatalkan seluruhnya")
	}

	rec, erasure := do("POST", "/admin/dsr-requests", adminTok, map[string]any{"email": "subjek@example.com", "kind": "erasure"})
	want(rec, erasure, 201, "", "permintaan hapus")
	erasureID := erasure["id"].(string)
	rec, body = do("POST", "/admin/dsr-requests/"+erasureID+"/erase", adminTok, map[string]any{"confirm": "hapus"})
	want(rec, body, 422, "CONFIRMATION_REQUIRED", "tanpa konfirmasi")
	rec, body = do("POST", "/admin/dsr-requests/"+erasureID+"/erase", adminTok, map[string]any{"confirm": "HAPUS"})
	want(rec, body, 200, "", "hapus atas nama subjek")
	if body["status"] != "completed" || body["subject_erased"] != true || body["subject_email"] != nil || body["handled_by"] != adminID.String() {
		t.Fatalf("permintaan setelah hapus = %v", body)
	}
	if count(`SELECT count(*) FROM users WHERE id = $1::uuid AND erased_at IS NOT NULL AND email LIKE 'erased-%' AND password_hash IS NULL`, subjectID.String()) != 1 ||
		count(`SELECT count(*) FROM refresh_tokens WHERE user_id = $1::uuid`, subjectID.String()) != 0 {
		t.Fatal("akun subjek harus dianonimkan dan sesinya dicabut")
	}
	if count(`SELECT count(*) FROM outbox WHERE event_type = 'user.erased' AND payload->>'user_id' = $1 AND payload ? 'email_enc'`, subjectID.String()) != 1 {
		t.Fatal("outbox user.erased (dengan email_enc untuk pemberitahuan) tidak ada")
	}
	if count(`SELECT count(*) FROM audit_log WHERE action = 'user.erased' AND actor_type = 'admin' AND actor_id = $1
		AND subject_user_id = $2::uuid AND details->>'dsr_id' = $3 AND details->>'on_behalf' = 'true'`, adminID.String(), subjectID.String(), erasureID) != 1 {
		t.Fatal("audit user.erased atas nama subjek tidak sesuai")
	}
	rec, body = do("GET", "/admin/dsr-requests", subjectTok, nil)
	want(rec, body, 401, "", "token subjek setelah dihapus")
	rec, body = do("POST", "/admin/dsr-requests/"+erasureID+"/erase", adminTok, map[string]any{"confirm": "HAPUS"})
	want(rec, body, 409, "DSR_CLOSED", "hapus ulang permintaan final")
	rec, again := do("POST", "/admin/dsr-requests", adminTok, map[string]any{"user_id": subjectID.String(), "kind": "erasure"})
	want(rec, again, 201, "", "permintaan hapus untuk akun terhapus")
	rec, body = do("POST", "/admin/dsr-requests/"+again["id"].(string)+"/erase", adminTok, map[string]any{"confirm": "HAPUS"})
	want(rec, body, 409, "ALREADY_ERASED", "akun sudah terhapus")

	// Audit admin dan bukti permintaan yang tidak bisa dihapus aplikasi.
	for _, a := range []string{"admin.dsr.created", "admin.dsr.listed", "admin.dsr.updated"} {
		if count(`SELECT count(*) FROM audit_log WHERE action = $1 AND actor_type = 'admin'`, a) == 0 {
			t.Fatalf("audit %s tidak ada", a)
		}
	}
	if count(`SELECT count(*) FROM audit_log WHERE action LIKE 'admin.dsr.%' AND details::text LIKE '%Diterima lewat email%'`) != 0 {
		t.Fatal("catatan bebas tidak boleh masuk audit")
	}
	for _, q := range []string{`DELETE FROM dsr_requests`, `TRUNCATE dsr_requests`} {
		if _, err := pg.App.Exec(ctx, q); testutil.PgCode(err) != testutil.CodeInsufficientPrivilege {
			t.Fatalf("%s: mau 42501, dapat %v", q, err)
		}
	}
	res, err := audit.Verify(ctx, pg.App, kr)
	if err != nil || res.FirstBrokenSeq != 0 {
		t.Fatalf("rantai audit rusak: %+v %v", res, err)
	}
}
