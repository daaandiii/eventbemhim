//go:build integration

package certificate

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
	"github.com/daaandiii/eventbemhim/backend/internal/webhooks"
)

const testKey = "k1:000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

var whSecret = []byte("whsec_rahasia-uji-integrasi-absensi")

func randCode(n int) string {
	var b strings.Builder
	for range n {
		i, _ := rand.Int(rand.Reader, big.NewInt(int64(len(crockford))))
		b.WriteByte(crockford[i.Int64()])
	}
	return b.String()
}

type seed struct {
	t     *testing.T
	conn  *pgx.Conn
	orgID string
}

func (s seed) one(sql string, args ...any) string {
	s.t.Helper()
	var id string
	if err := s.conn.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		s.t.Fatalf("seed: %v\n%s", err, sql)
	}
	return id
}

func (s seed) exec(sql string, args ...any) {
	s.t.Helper()
	if _, err := s.conn.Exec(context.Background(), sql, args...); err != nil {
		s.t.Fatalf("seed exec: %v\n%s", err, sql)
	}
}

func (s seed) event(title string) string {
	return s.one(`INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity, venue, cert_signatories, published_at)
		VALUES ($1::uuid, $2, 'published', now() - interval '1 hour', now() + interval '1 hour', 100, 'Aula',
		'[{"name":"Ketua BEM","role":"Ketua"}]', now()) RETURNING id::text`, s.orgID, title)
}

// participant membuat user + registrasi confirmed + tiket issued; mengembalikan (regID, ticketID).
func (s seed) participant(eventID, name string) (string, string) {
	uid := s.one(`INSERT INTO users (email, full_name) VALUES ($1, $2) RETURNING id::text`,
		strings.ToLower(randCode(10))+"@contoh.ac.id", name)
	reg := s.one(`INSERT INTO registrations (event_id, org_id, user_id, status, certificate_name, confirmed_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'confirmed', $4, now()) RETURNING id::text`, eventID, s.orgID, uid, name)
	tk := s.one(`INSERT INTO tickets (registration_id, event_id, org_id, user_id, code, short_code, absensi_synced_version)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, 1) RETURNING id::text`,
		reg, eventID, s.orgID, uid, randCode(32), randCode(8))
	return reg, tk
}

func webhookBody(t *testing.T, typ, ticketRef, eventRef, scanID string, scannedAt time.Time) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"type": typ, "timestamp": time.Now().UTC(), "data": map[string]any{
		"ticket_ref": ticketRef, "scan_id": scanID, "client_scan_id": uuid.NewV4().String(), "event_ref": eventRef,
		"scanned_at": scannedAt.UTC(), "received_at": time.Now().UTC(), "device_label": "Gerbang A",
		"entry_method": "qr", "result": map[bool]string{true: "VALID", false: "DUPLIKAT"}[typ == "scan.accepted"],
		"reason": nil,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func sendWebhook(t *testing.T, h http.Handler, id string, body []byte) (int, webhooks.Result) {
	t.Helper()
	ts := time.Now().Unix()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/absensi", strings.NewReader(string(body)))
	req.Header.Set(webhooks.HeaderID, id)
	req.Header.Set(webhooks.HeaderTimestamp, strconv.FormatInt(ts, 10))
	req.Header.Set(webhooks.HeaderSignature, webhooks.Sign(whSecret, id, ts, body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var res webhooks.Result
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	return rec.Code, res
}

func count(t *testing.T, q *pgx.Conn, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := q.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v\n%s", err, sql)
	}
	return n
}

func TestAttendanceToCertificateFlow(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	kr, err := audit.ParseKeys(testKey)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	base, err := platform.ParseBaseURL("https://bemhim.dandi.biz.id")
	if err != nil {
		t.Fatal(err)
	}
	d := deps.Deps{DB: db.New(pg.App, audit.NewChain(kr, log), log), Log: log, Clock: deps.SystemClock{},
		Cfg: platform.Config{PublicBaseURL: base}}
	owner := testutil.Conn(t, pg.OwnerDSN)
	s := seed{t: t, conn: owner}
	s.orgID = s.one(`INSERT INTO organizations (slug, name, short_code) VALUES ('bem-ft', 'BEM Fakultas Teknik', 'BEMFT') RETURNING id::text`)
	e1, e2 := s.event("Seminar Integrasi Sistem"), s.event("Lokakarya Event-Driven")
	reg1, t1 := s.participant(e1, "Siti Nurhaliza")
	_, t2 := s.participant(e1, "Budi Santoso")
	reg3, t3 := s.participant(e1, "Raden Ajeng Kartini Djojoadhiningrat Sosroningrat Purwodiningrat Hadiningrat II")
	reg4, t4 := s.participant(e2, "Andi Wijaya")

	wh := &webhooks.Handler{D: d, Verifier: webhooks.Verifier{Secrets: [][]byte{whSecret}}}

	// 1) scan.accepted tercatat; replay webhook-id = 1 efek; scan sama lewat id lain = duplikat.
	body := webhookBody(t, webhooks.EventScanAccepted, t1, e1, "scan-1", time.Now())
	if code, res := sendWebhook(t, wh, "msg_a1", body); code != 200 || res.Status != "recorded" {
		t.Fatalf("webhook pertama: %d %+v", code, res)
	}
	if code, res := sendWebhook(t, wh, "msg_a1", body); code != 200 || res.Status != "duplicate" {
		t.Fatalf("replay: %d %+v", code, res)
	}
	if code, res := sendWebhook(t, wh, "msg_a1b", body); code != 200 || res.Status != "duplicate" {
		t.Fatalf("scan sama id lain: %d %+v", code, res)
	}
	if n := count(t, owner, `SELECT count(*) FROM attendances WHERE ticket_id = $1::uuid`, t1); n != 1 {
		t.Fatalf("attendances = %d, want 1", n)
	}
	if n := count(t, owner, `SELECT count(*) FROM outbox WHERE event_type = 'attendance.recorded'`); n != 1 {
		t.Fatalf("outbox attendance.recorded = %d, want 1", n)
	}
	if n := count(t, owner, `SELECT count(*) FROM tickets WHERE id = $1::uuid AND status = 'used'`, t1); n != 1 {
		t.Fatal("tiket harus berstatus used")
	}

	// Tanda tangan salah -> 401, tanpa efek.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/absensi", strings.NewReader(string(body)))
	req.Header.Set(webhooks.HeaderID, "msg_bad")
	req.Header.Set(webhooks.HeaderTimestamp, strconv.FormatInt(time.Now().Unix(), 10))
	req.Header.Set(webhooks.HeaderSignature, "v1,AAAA")
	rec := httptest.NewRecorder()
	wh.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("signature salah: %d", rec.Code)
	}

	// 2) Tiket event lain ditolak (tetap 2xx) -> attendance_rejections.
	if code, res := sendWebhook(t, wh, "msg_w1", webhookBody(t, webhooks.EventScanAccepted, t2, e2, "scan-2", time.Now())); code != 200 || res.Reason != webhooks.RejectWrongEvent {
		t.Fatalf("salah event: %d %+v", code, res)
	}
	if n := count(t, owner, `SELECT count(*) FROM attendance_rejections WHERE reason = 'WRONG_EVENT'`); n != 1 {
		t.Fatalf("rejections = %d", n)
	}
	// 3) scan.rejected hanya ke audit.
	if code, res := sendWebhook(t, wh, "msg_r1", webhookBody(t, webhooks.EventScanRejected, t2, e1, "scan-3", time.Now())); code != 200 || res.Status != "logged" {
		t.Fatalf("scan.rejected: %d %+v", code, res)
	}

	// 4) Tutup E1 manual; fan-out hanya untuk yang hadir; replay pesan tidak menggandakan.
	actor := uuid.MustParse(s.one(`INSERT INTO users (email, full_name) VALUES ('panitia@contoh.ac.id', 'Panitia') RETURNING id::text`))
	orgUUID, e1UUID := uuid.MustParse(s.orgID), uuid.MustParse(e1)
	// E1 masih berlangsung (berakhir +1 jam): tanpa konfirmasi ditolak, tanpa efek.
	if err := CloseManual(ctx, d, orgUUID, e1UUID, actor, CloseOptions{}); !errors.Is(err, ErrEarlyCloseUnconfirmed) {
		t.Fatalf("tutup lebih awal tanpa konfirmasi: %v", err)
	}
	if n := count(t, owner, `SELECT count(*) FROM outbox WHERE event_type = 'event.closed'`); n != 0 {
		t.Fatalf("outbox event.closed = %d sebelum konfirmasi", n)
	}
	if err := CloseManual(ctx, d, orgUUID, e1UUID, actor, CloseOptions{ConfirmEarly: true}); err != nil {
		t.Fatal(err)
	}
	if err := CloseManual(ctx, d, orgUUID, e1UUID, actor, CloseOptions{ConfirmEarly: true}); err != ErrAlreadyClosed {
		t.Fatalf("tutup ulang: %v", err)
	}
	if n, err := FanOut(ctx, d, e1UUID, "msg-close-e1"); err != nil || n != 1 {
		t.Fatalf("fan-out: %d %v", n, err)
	}
	if n, err := FanOut(ctx, d, e1UUID, "msg-close-e1"); err != nil || n != 0 {
		t.Fatalf("fan-out replay: %d %v", n, err)
	}

	// 5) Terbitkan; replay tidak memakan nomor.
	id1, created, skip, err := Issue(ctx, d, uuid.MustParse(reg1), "", "")
	if err != nil || !created || skip != SkipNone {
		t.Fatalf("issue: %v %v %v", created, skip, err)
	}
	if again, created, _, err := Issue(ctx, d, uuid.MustParse(reg1), "", ""); err != nil || created || again != id1 {
		t.Fatalf("replay issue: %s %v %v", again, created, err)
	}
	if err := handle(ctx, d, mq.Message{ID: "msg-req-1", Type: outbox.CertificateRequested,
		Payload: map[string]any{"registration_id": reg1}}); err != nil {
		t.Fatalf("consumer certificate.requested replay: %v", err)
	}
	y, m := Period(time.Now())
	if n := count(t, owner, `SELECT last_seq FROM certificate_counters WHERE org_id = $1::uuid AND year = $2`, s.orgID, y); n != 1 {
		t.Fatalf("counter = %d, want 1 (replay tidak memakan nomor)", n)
	}
	var serial1, code1 string
	if err := owner.QueryRow(ctx, `SELECT serial, verify_code FROM certificates WHERE id = $1::uuid`, id1).Scan(&serial1, &code1); err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("001/SERT/BEMFT/%s/%d", RomanMonth(m), y); serial1 != want {
		t.Fatalf("serial = %q, want %q", serial1, want)
	}

	// 6) Webhook 10 menit setelah close tetap menghasilkan sertifikat (nama 80 karakter).
	s.exec(`UPDATE events SET closed_at = now() - interval '10 minutes' WHERE id = $1::uuid`, e1)
	code, res := sendWebhook(t, wh, "msg_late", webhookBody(t, webhooks.EventScanAccepted, t3, e1, "scan-late", time.Now().Add(-11*time.Minute)))
	if code != 200 || res.Status != "recorded" {
		t.Fatalf("webhook terlambat: %d %+v", code, res)
	}
	if err := handle(ctx, d, mq.Message{ID: "msg-att-late", Type: outbox.AttendanceRecorded,
		Payload: map[string]any{"attendance_id": res.AttendanceID}}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, owner, `SELECT count(*) FROM certificates WHERE registration_id = $1::uuid`, reg3); n != 1 {
		t.Fatal("sertifikat peserta terlambat tidak terbit")
	}

	// 7) Event kedua org yang sama, bulan sama -> nomor berbeda.
	if code, res := sendWebhook(t, wh, "msg_e2", webhookBody(t, webhooks.EventScanAccepted, t4, e2, "scan-e2", time.Now())); code != 200 || res.Status != "recorded" {
		t.Fatalf("webhook e2: %d %+v", code, res)
	}
	if err := CloseManual(ctx, d, orgUUID, uuid.MustParse(e2), actor, CloseOptions{ConfirmEarly: true}); err != nil {
		t.Fatal(err)
	}
	if err := handle(ctx, d, mq.Message{ID: "msg-close-e2", Type: outbox.EventClosed, Payload: map[string]any{"event_id": e2}}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := Issue(ctx, d, uuid.MustParse(reg4), "", ""); err != nil {
		t.Fatal(err)
	}
	if n := count(t, owner, `SELECT count(DISTINCT serial) FROM certificates WHERE org_id = $1::uuid`, s.orgID); n != 3 {
		t.Fatalf("nomor seri unik = %d, want 3", n)
	}
	if n := count(t, owner, `SELECT count(*) FROM certificate_files WHERE pdf IS NOT NULL AND size_bytes > 10000`); n != 3 {
		t.Fatalf("file PDF = %d, want 3", n)
	}

	// 8) Terbit ulang: nomor seri & kode tetap, versi naik, bytea lama dikosongkan.
	if v, err := Reissue(ctx, d, orgUUID, uuid.MustParse(id1), actor, ReissueOptions{ReasonCode: "name_correction"}); err != nil || v != 2 {
		t.Fatalf("reissue: %d %v", v, err)
	}
	if n := count(t, owner, `SELECT count(*) FROM certificate_files WHERE certificate_id = $1::uuid AND pdf IS NOT NULL`, id1); n != 1 {
		t.Fatalf("hanya versi terbaru yang menyimpan bytea, dapat %d", n)
	}

	// 9) /verify publik: hanya nama, event, tanggal, status; noindex.
	reg := httpx.NewRegistrar(chi.NewRouter(), authn.Guards(nil))
	Register(reg, d)
	rec = httptest.NewRecorder()
	reg.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/verify/"+strings.ToLower(code1), nil))
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("X-Robots-Tag"), "noindex") {
		t.Fatalf("verify: %d %s", rec.Code, rec.Body.String())
	}
	var vr map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &vr)
	// Verifikasi publik hanya memuat status, nama, judul event, dan tanggal
	// (bidang kontrak recipient_name/event_title/event_date berisi nilai yang sama).
	allowed := map[string]bool{"status": true, "name": true, "event": true, "date": true,
		"recipient_name": true, "event_title": true, "event_date": true}
	for k := range vr {
		if !allowed[k] {
			t.Fatalf("verify membocorkan bidang %q: %v", k, vr)
		}
	}
	if vr["status"] != "valid" || vr["name"] != "Siti Nurhaliza" || vr["recipient_name"] != "Siti Nurhaliza" ||
		vr["event_title"] != vr["event"] || vr["event_date"] != vr["date"] {
		t.Fatalf("verify body: %v", vr)
	}
	rec = httptest.NewRecorder()
	reg.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/verify/"+strings.Repeat("0", 26), nil))
	if rec.Code != 404 {
		t.Fatalf("kode tak dikenal: %d", rec.Code)
	}

	// 10) Rantai audit tetap utuh.
	vres, err := audit.Verify(ctx, pg.App, kr)
	if err != nil || !vres.Valid() || vres.Head.Seq == 0 {
		t.Fatalf("audit: %+v %v", vres, err)
	}
	if n := count(t, owner, `SELECT count(*) FROM audit_log WHERE action IN ('attendance.recorded','attendance.rejected','scan.rejected','event.closed','certificate.issued','certificate.reissued','webhook.signature_invalid')`); n < 10 {
		t.Fatalf("baris audit domain = %d", n)
	}
}

func TestAutoClose(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	kr, _ := audit.ParseKeys(testKey)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := deps.Deps{DB: db.New(pg.App, audit.NewChain(kr, log), log), Log: log, Clock: deps.SystemClock{}}
	owner := testutil.Conn(t, pg.OwnerDSN)
	s := seed{t: t, conn: owner}
	s.orgID = s.one(`INSERT INTO organizations (slug, name, short_code) VALUES ('him-ti', 'HIMTI', 'HIMTI') RETURNING id::text`)
	due := s.one(`INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity, close_grace)
		VALUES ($1::uuid, 'Lewat', 'published', now() - interval '5 hours', now() - interval '3 hours', 10, '2 hours') RETURNING id::text`, s.orgID)
	s.one(`INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity, close_grace)
		VALUES ($1::uuid, 'Belum', 'published', now() - interval '2 hours', now() - interval '1 hour', 10, '2 hours') RETURNING id::text`, s.orgID)
	n, err := AutoCloseOnce(ctx, d)
	if err != nil || n != 1 {
		t.Fatalf("auto-close: %d %v", n, err)
	}
	if n, _ := AutoCloseOnce(ctx, d); n != 0 {
		t.Fatalf("auto-close kedua harus 0, dapat %d", n)
	}
	if c := count(t, owner, `SELECT count(*) FROM outbox WHERE event_type = 'event.closed' AND aggregate_id = $1`, due); c != 1 {
		t.Fatalf("outbox event.closed = %d", c)
	}
}
