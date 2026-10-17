//go:build integration

package httpapi

// Tes integrasi ujung ke ujung: HTTP -> service -> Postgres asli (testcontainers)
// -> dispatcher webhook -> server core palsu.
//
// Jalankan dari root repo:
//   bash scripts/agent/heavy.sh sh -c 'cd absensi && go test -tags integration -count=1 ./internal/httpapi/'
// Atau pakai DB yang sudah ada: ABSENSI_TEST_DATABASE_URL='postgres://...'.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/daaandiii/eventbemhim/absensi/internal/ratelimit"
	"github.com/daaandiii/eventbemhim/absensi/internal/service"
	"github.com/daaandiii/eventbemhim/absensi/internal/store"
	"github.com/daaandiii/eventbemhim/absensi/internal/testpg"
	"github.com/daaandiii/eventbemhim/absensi/internal/webhook"
)

const (
	testAPIKey = "kunci-api-core-uji-0123456789abcdef"
	testSecret = "rahasia-webhook-uji-0123456789abcdef"
)

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	os.Exit(runMain(m))
}

func runMain(m *testing.M) int {
	ctx := context.Background()
	logger := slog.New(slog.DiscardHandler)
	dsn, stop, err := testpg.Start(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer stop()
	if err := store.Migrate(ctx, dsn, logger); err != nil {
		fmt.Fprintf(os.Stderr, "migrasi: %v\n", err)
		return 1
	}
	pool, err := store.OpenPool(ctx, dsn, logger)
	if err != nil {
		fmt.Fprintf(os.Stderr, "pool: %v\n", err)
		return 1
	}
	defer pool.Close()
	testPool = pool
	return m.Run()
}

// fakeCore merekam webhook dan membalas status sesuai skrip.
type fakeCore struct {
	mu       sync.Mutex
	reqs     []coreReq
	statuses []int // dipakai berurutan; habis = 204
}

type coreReq struct {
	header http.Header
	body   []byte
}

func (f *fakeCore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.reqs = append(f.reqs, coreReq{header: r.Header.Clone(), body: b})
	status := http.StatusNoContent
	if len(f.statuses) > 0 {
		status, f.statuses = f.statuses[0], f.statuses[1:]
	}
	f.mu.Unlock()
	w.WriteHeader(status)
}

func (f *fakeCore) requests() []coreReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]coreReq(nil), f.reqs...)
}

type env struct {
	t     *testing.T
	svc   *service.Service
	h     http.Handler
	core  *fakeCore
	disp  *webhook.Dispatcher
	clock atomic.Int64 // jam palsu dispatcher (unix nano)
}

func newEnv(t *testing.T, limits *Limits) *env {
	t.Helper()
	ctx := context.Background()
	if _, err := testPool.Exec(ctx, `TRUNCATE webhook_deliveries, scans, passes, enroll_tokens, devices, clients CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	e := &env{t: t, core: &fakeCore{}}
	srv := httptest.NewServer(e.core)
	t.Cleanup(srv.Close)

	e.svc = service.New(testPool, nil)
	if err := e.svc.BootstrapCoreClient(ctx, service.CoreClientConfig{
		APIKey: testAPIKey, WebhookURL: srv.URL + "/api/v1/webhooks/absensi", WebhookSecret: testSecret,
	}); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	e.disp = webhook.NewDispatcher(testPool, nil, webhook.DefaultSchedule())
	e.clock.Store(time.Now().UnixNano())
	e.disp.Now = func() time.Time { return time.Unix(0, e.clock.Load()) }
	if limits == nil {
		limits = &Limits{DeviceRate: ratelimit.NewBucket(1000, 1000), EnrollFailures: ratelimit.NewFailures(1000, time.Minute)}
	}
	e.h = NewRouter(Deps{Svc: e.svc, Limits: limits})
	return e
}

func (e *env) advance(d time.Duration) { e.clock.Add(int64(d)) }

func (e *env) do(method, path string, hdr map[string]string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *env) coreCall(method, path string, body any) *httptest.ResponseRecorder {
	return e.do(method, "/absensi/api/v1"+path, map[string]string{"X-Api-Key": testAPIKey}, body)
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("json (%d): %v: %s", rec.Code, err, rec.Body.String())
	}
	return v
}

func uuid4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

type passBody struct {
	EventRef   string    `json:"event_ref"`
	PassCode   *string   `json:"pass_code"`
	ShortCode  *string   `json:"short_code"`
	ValidFrom  time.Time `json:"valid_from"`
	ValidUntil time.Time `json:"valid_until"`
	Status     string    `json:"status"`
	Version    int64     `json:"version"`
}

func sp(s string) *string { return &s }

func (e *env) putPass(ref string, b passBody) *httptest.ResponseRecorder {
	return e.coreCall(http.MethodPut, "/passes/"+ref, b)
}

func activePass(event, code, short string, version int64) passBody {
	now := time.Now().UTC()
	return passBody{EventRef: event, PassCode: sp(code), ShortCode: sp(short), ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour), Status: "active", Version: version}
}

// newDevice membuat perangkat lewat API lalu memasangnya; mengembalikan id dan kunci.
func (e *env) newDevice(event, label string) (string, string) {
	e.t.Helper()
	now := time.Now().UTC()
	rec := e.coreCall(http.MethodPost, "/devices", map[string]any{
		"event_ref": event, "label": label, "valid_from": now.Add(-time.Hour), "valid_until": now.Add(3 * time.Hour),
	})
	if rec.Code != http.StatusCreated {
		e.t.Fatalf("buat perangkat: %d %s", rec.Code, rec.Body.String())
	}
	created := decode[service.DeviceCreated](e.t, rec)
	rec = e.do(http.MethodPost, "/absensi/api/v1/devices/enroll", nil, map[string]any{"enroll_token": created.EnrollToken})
	if rec.Code != http.StatusCreated {
		e.t.Fatalf("enroll: %d %s", rec.Code, rec.Body.String())
	}
	res := decode[service.EnrollResult](e.t, rec)
	return res.DeviceID, res.DeviceKey
}

func (e *env) scan(key string, body map[string]any) (*httptest.ResponseRecorder, service.ScanResult) {
	e.t.Helper()
	rec := e.do(http.MethodPost, "/absensi/api/v1/scans", map[string]string{"X-Device-Key": key}, body)
	var res service.ScanResult
	if rec.Code == http.StatusOK {
		res = decode[service.ScanResult](e.t, rec)
	}
	return rec, res
}

func scanCode(code string) map[string]any {
	return map[string]any{"client_scan_id": uuid4(), "code": code, "scanned_at": time.Now().UTC()}
}

func countRows(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := testPool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", q, err)
	}
	return n
}

func TestIntegrationAuth(t *testing.T) {
	e := newEnv(t, nil)
	rec := e.do(http.MethodGet, "/absensi/api/v1/status", map[string]string{"X-Api-Key": "kunci-salah-0123456789abcdef"}, nil) // gitleaks:allow nilai dummy tes
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("API key salah = %d", rec.Code)
	}
	rec = e.coreCall(http.MethodGet, "/status", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d %s", rec.Code, rec.Body.String())
	}
	st := decode[service.PartnerStatus](t, rec)
	if st.Status != "ok" || st.DB != "ok" {
		t.Fatalf("status = %+v", st)
	}
	_, res := e.scan("bukan-kunci", scanCode("kode-qr-rahasia-000001"))
	_ = res
	rec, _ = e.scan("bukan-kunci", scanCode("kode-qr-rahasia-000001"))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("kunci perangkat salah = %d", rec.Code)
	}
}

func TestIntegrationPassVersioningAndTombstone(t *testing.T) {
	e := newEnv(t, nil)
	ev, ref := uuid4(), uuid4()
	b := activePass(ev, "kode-qr-rahasia-000001", "AB12CD34", 1)

	rec := e.putPass(ref, b)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT v1 = %d %s", rec.Code, rec.Body.String())
	}
	if r := decode[service.PassUpsertResult](t, rec); !r.Applied || r.Pass.Status != "active" || r.Pass.Version != 1 {
		t.Fatalf("PUT v1 = %+v", r)
	}
	// Versi sama: tidak berubah.
	rec = e.putPass(ref, b)
	if r := decode[service.PassUpsertResult](t, rec); rec.Code != http.StatusOK || r.Applied {
		t.Fatalf("PUT v1 ulang = %d %+v", rec.Code, r)
	}
	// Revoke v2.
	rv := b
	rv.Status, rv.Version = "revoked", 2
	rec = e.putPass(ref, rv)
	if r := decode[service.PassUpsertResult](t, rec); !r.Applied || r.Pass.Status != "revoked" {
		t.Fatalf("PUT revoke = %+v", r)
	}
	// Create basi (v1 active) tidak menghidupkan pass.
	rec = e.putPass(ref, b)
	if r := decode[service.PassUpsertResult](t, rec); r.Applied || r.Pass.Status != "revoked" || r.Pass.Version != 2 {
		t.Fatalf("PUT basi = %+v", r)
	}
	dev, key := e.newDevice(ev, "Gerbang A")
	_ = dev
	if _, res := e.scan(key, scanCode("kode-qr-rahasia-000001")); res.Result != "DICABUT" {
		t.Fatalf("scan pass dicabut = %+v", res)
	}
	// Erase v3: tombstone tanpa kode.
	er := passBody{EventRef: ev, Status: "erased", Version: 3, ValidFrom: b.ValidFrom, ValidUntil: b.ValidUntil}
	rec = e.putPass(ref, er)
	if r := decode[service.PassUpsertResult](t, rec); rec.Code != http.StatusOK || !r.Applied || r.Pass.Status != "erased" {
		t.Fatalf("PUT erase = %d %s", rec.Code, rec.Body.String())
	}
	if n := countRows(t, `SELECT count(*) FROM passes WHERE ticket_ref = $1 AND code_hash IS NULL AND short_code IS NULL AND status = 'erased'`, ref); n != 1 {
		t.Fatal("erase harus mengosongkan code_hash dan short_code")
	}
	if _, res := e.scan(key, scanCode("kode-qr-rahasia-000001")); res.Result != "TIDAK_DIKENAL" {
		t.Fatalf("scan pass dihapus = %+v", res)
	}
	// GET satu pass dan daftar per event.
	rec = e.coreCall(http.MethodGet, "/passes/"+ref, nil)
	if p := decode[service.Pass](t, rec); rec.Code != http.StatusOK || p.Status != "erased" || p.Version != 3 {
		t.Fatalf("GET pass = %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.coreCall(http.MethodGet, "/passes/"+uuid4(), nil); rec.Code != http.StatusNotFound {
		t.Fatalf("GET pass tak ada = %d", rec.Code)
	}
	for i := 0; i < 3; i++ {
		e.putPass(uuid4(), activePass(ev, fmt.Sprintf("kode-qr-rahasia-10000%d", i), fmt.Sprintf("ZZZZZZZ%d", i), 1))
	}
	rec = e.coreCall(http.MethodGet, "/passes?event_ref="+ev+"&limit=2", nil)
	l1 := decode[service.PassList](t, rec)
	if len(l1.Items) != 2 || l1.Pagination.NextCursor == nil {
		t.Fatalf("halaman 1 = %+v", l1)
	}
	rec = e.coreCall(http.MethodGet, "/passes?event_ref="+ev+"&limit=2&after="+*l1.Pagination.NextCursor, nil)
	l2 := decode[service.PassList](t, rec)
	if len(l2.Items) != 2 || l2.Pagination.NextCursor != nil || l2.Items[0].TicketRef <= l1.Items[1].TicketRef {
		t.Fatalf("halaman 2 = %+v", l2)
	}
	// Validasi: kode dipakai tiket lain -> 422; body rusak -> 400.
	dup := activePass(ev, "kode-qr-rahasia-100000", "QQQQQQQQ", 1)
	if rec := e.putPass(uuid4(), dup); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("kode bentrok = %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.coreCall(http.MethodPut, "/passes/"+uuid4(), map[string]any{"event_ref": ev, "x": 1}); rec.Code != http.StatusBadRequest {
		t.Fatalf("field asing = %d", rec.Code)
	}
}

func TestIntegrationScanFlowReplayAndUsedAt(t *testing.T) {
	e := newEnv(t, nil)
	ev, ref := uuid4(), uuid4()
	if rec := e.putPass(ref, activePass(ev, "kode-qr-rahasia-000002", "CD34EF56", 1)); rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d", rec.Code)
	}
	_, keyA := e.newDevice(ev, "Gerbang A")
	_, keyB := e.newDevice(ev, "Gerbang B")

	body := scanCode("kode-qr-rahasia-000002")
	rec, res := e.scan(keyA, body)
	if rec.Code != http.StatusOK || res.Result != "VALID" || res.Replayed || res.EntryMethod != "qr" || res.TicketRef == nil || *res.TicketRef != ref {
		t.Fatalf("scan pertama = %d %s", rec.Code, rec.Body.String())
	}
	// Replay id sama = 1 efek.
	_, rep := e.scan(keyA, body)
	if rep.Result != "VALID" || !rep.Replayed || rep.ScanID != res.ScanID {
		t.Fatalf("replay = %+v", rep)
	}
	if n := countRows(t, `SELECT count(*) FROM scans WHERE pass_id = $1`, ref); n != 1 {
		t.Fatalf("replay membuat %d scan", n)
	}
	if n := countRows(t, `SELECT count(*) FROM webhook_deliveries`); n != 1 {
		t.Fatalf("replay membuat %d webhook", n)
	}
	// Perangkat sama <= 30 dtk: ALREADY_RECORDED.
	if _, r := e.scan(keyA, scanCode("kode-qr-rahasia-000002")); r.Result != "ALREADY_RECORDED" {
		t.Fatalf("scan ulang perangkat sama = %+v", r)
	}
	var usedBefore time.Time
	_ = testPool.QueryRow(context.Background(), `SELECT used_at FROM passes WHERE ticket_ref = $1`, ref).Scan(&usedBefore)
	// PUT versi lebih tinggi (jadwal berubah) tidak mereset used_at.
	b2 := activePass(ev, "kode-qr-rahasia-000002", "CD34EF56", 2)
	rec = e.putPass(ref, b2)
	r2 := decode[service.PassUpsertResult](t, rec)
	if !r2.Applied || r2.Pass.Status != "used" || r2.Pass.UsedAt == nil || !r2.Pass.UsedAt.Equal(usedBefore) {
		t.Fatalf("PUT v2 setelah dipakai = %s", rec.Body.String())
	}
	if r2.Pass.UsedByDeviceLabel == nil || *r2.Pass.UsedByDeviceLabel != "Gerbang A" {
		t.Fatalf("used_by_device_label = %v", r2.Pass.UsedByDeviceLabel)
	}
	// Perangkat lain: DUPLIKAT dengan jam WIB dan label.
	_, dup := e.scan(keyB, map[string]any{"client_scan_id": uuid4(), "short_code": "cd34-ef56", "scanned_at": time.Now().UTC()})
	if dup.Result != "DUPLIKAT" || dup.EntryMethod != "short_code" || !strings.Contains(dup.Message, "WIB di Gerbang A") || dup.FirstUsedDeviceLabel == nil {
		t.Fatalf("DUPLIKAT = %+v", dup)
	}
	// Recent scans untuk panel.
	rec = e.coreCall(http.MethodGet, "/scans/recent?event_ref="+ev, nil)
	recent := decode[struct {
		Items []service.RecentScan `json:"items"`
	}](t, rec)
	if len(recent.Items) != 3 || recent.Items[0].Result != "DUPLIKAT" {
		t.Fatalf("recent = %+v", recent.Items)
	}
}

// TestIntegrationAdoptedQueueResend: antrean pemasangan lama yang dikirim
// ulang UI dengan kunci perangkat baru (BL-52) memakai client_scan_id yang
// sama. Dedupe server per perangkat, jadi pemindaian yang ternyata sudah
// diterima dari perangkat lama dijawab DUPLIKAT (tidak dicatat dua kali), dan
// yang belum pernah sampai dicatat VALID dengan waktu pindai aslinya.
func TestIntegrationAdoptedQueueResend(t *testing.T) {
	e := newEnv(t, nil)
	ev := uuid4()
	refSent, refLost := uuid4(), uuid4()
	e.putPass(refSent, activePass(ev, "kode-qr-rahasia-adopsi-01", "AD0P5101", 1))
	e.putPass(refLost, activePass(ev, "kode-qr-rahasia-adopsi-02", "AD0P5102", 1))
	_, oldKey := e.newDevice(ev, "Gerbang A")
	_, newKey := e.newDevice(ev, "Gerbang A2")
	scannedAt := time.Now().UTC().Add(-20 * time.Minute).Truncate(time.Second)

	// Kiriman lama sampai di server tetapi jawabannya hilang (sinyal putus).
	sent := map[string]any{"client_scan_id": uuid4(), "code": "kode-qr-rahasia-adopsi-01", "scanned_at": scannedAt}
	if _, res := e.scan(oldKey, sent); res.Result != "VALID" {
		t.Fatalf("kiriman lama = %+v", res)
	}
	// Diadopsi perangkat baru: id sama, kunci baru.
	rec, res := e.scan(newKey, sent)
	if rec.Code != http.StatusOK || res.Result != "DUPLIKAT" || res.Replayed ||
		res.FirstUsedDeviceLabel == nil || *res.FirstUsedDeviceLabel != "Gerbang A" {
		t.Fatalf("kirim ulang dengan kunci baru = %d %s", rec.Code, rec.Body.String())
	}
	if _, rep := e.scan(newKey, sent); rep.Result != "DUPLIKAT" || !rep.Replayed {
		t.Fatalf("kirim ulang kedua = %+v", rep)
	}
	if n := countRows(t, `SELECT count(*) FROM scans WHERE pass_id = $1 AND result = 'valid'`, refSent); n != 1 {
		t.Fatalf("pass tercatat hadir %d kali", n)
	}

	// Pemindaian yang belum pernah sampai: VALID dengan waktu pindai asli.
	lost := map[string]any{"client_scan_id": uuid4(), "code": "kode-qr-rahasia-adopsi-02", "scanned_at": scannedAt}
	if _, res := e.scan(newKey, lost); res.Result != "VALID" || !res.ScannedAt.Equal(scannedAt) || res.TicketRef == nil || *res.TicketRef != refLost {
		t.Fatalf("pemindaian tertunda = %+v", res)
	}

	// UI tidak pernah mengadopsi antrean event lain; bila terjadi, server
	// menolak (SALAH_EVENT) dan tidak mencatat hadir.
	_, otherKey := e.newDevice(uuid4(), "Gerbang Event Lain")
	other := map[string]any{"client_scan_id": uuid4(), "code": "kode-qr-rahasia-adopsi-02", "scanned_at": scannedAt}
	if _, res := e.scan(otherKey, other); res.Result != "SALAH_EVENT" {
		t.Fatalf("perangkat event lain = %+v", res)
	}
	if n := countRows(t, `SELECT count(*) FROM scans WHERE result = 'valid'`); n != 2 {
		t.Fatalf("scan VALID = %d, mau 2", n)
	}
}

func TestIntegrationParallelScansOneValid(t *testing.T) {
	e := newEnv(t, nil)
	ev, ref := uuid4(), uuid4()
	e.putPass(ref, activePass(ev, "kode-qr-rahasia-000003", "EF56GH78", 1))
	const n = 8
	keys := make([]string, n)
	for i := range keys {
		_, keys[i] = e.newDevice(ev, fmt.Sprintf("Gerbang %d", i+1))
	}
	var wg sync.WaitGroup
	results := make([]string, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			rec := e.do(http.MethodPost, "/absensi/api/v1/scans", map[string]string{"X-Device-Key": keys[i]}, scanCode("kode-qr-rahasia-000003"))
			var res service.ScanResult
			_ = json.Unmarshal(rec.Body.Bytes(), &res)
			results[i] = res.Result
		}(i)
	}
	close(start)
	wg.Wait()
	valid := 0
	for _, r := range results {
		switch r {
		case "VALID":
			valid++
		case "DUPLIKAT":
		default:
			t.Errorf("hasil tak terduga %q", r)
		}
	}
	if valid != 1 {
		t.Fatalf("VALID = %d, want 1 (%v)", valid, results)
	}
	if c := countRows(t, `SELECT count(*) FROM scans WHERE pass_id = $1 AND result = 'valid'`, ref); c != 1 {
		t.Fatalf("baris valid di DB = %d", c)
	}
}

func TestIntegrationClassifications(t *testing.T) {
	e := newEnv(t, nil)
	ev, other := uuid4(), uuid4()
	now := time.Now().UTC()
	_, key := e.newDevice(ev, "Gerbang A")

	e.putPass(uuid4(), activePass(other, "kode-qr-event-lain-0001", "11111111", 1))
	rv := activePass(ev, "kode-qr-dicabut-000001", "22222222", 1)
	rv.Status = "revoked"
	e.putPass(uuid4(), rv)
	future := activePass(ev, "kode-qr-belum-buka-0001", "33333333", 1)
	future.ValidFrom, future.ValidUntil = now.Add(2*time.Hour), now.Add(4*time.Hour)
	e.putPass(uuid4(), future)
	past := activePass(ev, "kode-qr-kedaluwarsa-001", "44444444", 1)
	past.ValidFrom, past.ValidUntil = now.Add(-4*time.Hour), now.Add(-2*time.Hour)
	e.putPass(uuid4(), past)
	// Antrean offline: dipindai sebelum valid_until, tersinkron sesudahnya.
	late := activePass(ev, "kode-qr-antrean-telat01", "55555555", 1)
	late.ValidFrom, late.ValidUntil = now.Add(-3*time.Hour), now.Add(-time.Minute)
	e.putPass(uuid4(), late)
	e.putPass(uuid4(), activePass(ev, "kode-qr-normalisasi-001", "0011ABCD", 1))

	cases := []struct {
		name string
		body map[string]any
		want string
	}{
		{"salah event", scanCode("kode-qr-event-lain-0001"), "SALAH_EVENT"},
		{"dicabut", scanCode("kode-qr-dicabut-000001"), "DICABUT"},
		{"belum dibuka", scanCode("kode-qr-belum-buka-0001"), "BELUM_DIBUKA"},
		{"kedaluwarsa", scanCode("kode-qr-kedaluwarsa-001"), "KEDALUWARSA"},
		{"tidak dikenal", scanCode("kode-qr-tidak-ada-00001"), "TIDAK_DIKENAL"},
		{"qr format salah", scanCode("pendek"), "INVALID_FORMAT"},
		{"kode pendek huruf U", map[string]any{"client_scan_id": uuid4(), "short_code": "UUUU-1111", "scanned_at": now}, "INVALID_FORMAT"},
		{"antrean telat", map[string]any{"client_scan_id": uuid4(), "code": "kode-qr-antrean-telat01", "scanned_at": now.Add(-5 * time.Minute)}, "VALID"},
		{"normalisasi crockford", map[string]any{"client_scan_id": uuid4(), "short_code": "ooil-abcd", "scanned_at": now}, "VALID"},
	}
	for _, tc := range cases {
		rec, res := e.scan(key, tc.body)
		if rec.Code != http.StatusOK || res.Result != tc.want || res.Message == "" {
			t.Errorf("%s: %d %s, want %s", tc.name, rec.Code, rec.Body.String(), tc.want)
		}
	}
	// Request rusak = 400, bukan hasil.
	if rec, _ := e.scan(key, map[string]any{"client_scan_id": "bukan-uuid", "code": "x", "scanned_at": now}); rec.Code != http.StatusBadRequest {
		t.Fatalf("client_scan_id rusak = %d", rec.Code)
	}
	if rec, _ := e.scan(key, map[string]any{"client_scan_id": uuid4(), "code": "x", "short_code": "y", "scanned_at": now}); rec.Code != http.StatusBadRequest {
		t.Fatalf("code dan short_code bersamaan = %d", rec.Code)
	}
}

func TestIntegrationRateLimits(t *testing.T) {
	// Input manual gagal: hanya TIDAK_DIKENAL/INVALID_FORMAT yang dihitung,
	// 10/menit/perangkat, gagal ke-11 = 429 (BL-69).
	e := newEnv(t, nil)
	ev, other := uuid4(), uuid4()
	now := time.Now().UTC()
	future := activePass(ev, "kode-qr-belum-buka-0009", "66666666", 1)
	future.ValidFrom, future.ValidUntil = now.Add(2*time.Hour), now.Add(4*time.Hour)
	for _, p := range []passBody{
		activePass(ev, "kode-qr-rahasia-000009", "77777777", 1),
		activePass(ev, "kode-qr-rahasia-000010", "88888888", 1),
		activePass(ev, "kode-qr-rahasia-000011", "55555555", 1),
		activePass(other, "kode-qr-event-lain-0009", "99999999", 1),
		future,
	} {
		if rec := e.putPass(uuid4(), p); rec.Code != http.StatusCreated {
			t.Fatalf("PUT pass = %d %s", rec.Code, rec.Body.String())
		}
	}
	_, key := e.newDevice(ev, "Gerbang A")
	_, keyB := e.newDevice(ev, "Gerbang B")
	manual := func(k, short string) (*httptest.ResponseRecorder, service.ScanResult) {
		return e.scan(k, map[string]any{"client_scan_id": uuid4(), "short_code": short, "scanned_at": time.Now().UTC()})
	}
	if _, res := manual(keyB, "88888888"); res.Result != "VALID" {
		t.Fatalf("VALID di Gerbang B = %+v", res)
	}
	// Kode yang terbukti ada (peserta keluar-masuk, salah event, belum
	// berlaku) tidak dihitung: 12 kali berturut-turut tetap dijawab, bukan 429.
	for i, tc := range []struct{ short, want string }{
		{"88888888", "DUPLIKAT"}, {"99999999", "SALAH_EVENT"}, {"66666666", "BELUM_DIBUKA"},
		{"88888888", "DUPLIKAT"}, {"99999999", "SALAH_EVENT"}, {"66666666", "BELUM_DIBUKA"},
		{"88888888", "DUPLIKAT"}, {"99999999", "SALAH_EVENT"}, {"66666666", "BELUM_DIBUKA"},
		{"88888888", "DUPLIKAT"}, {"99999999", "SALAH_EVENT"}, {"66666666", "BELUM_DIBUKA"},
	} {
		if rec, res := manual(key, tc.short); rec.Code != http.StatusOK || res.Result != tc.want {
			t.Fatalf("kode ada ke-%d (%s) = %d %s, mau %s", i+1, tc.short, rec.Code, rec.Body.String(), tc.want)
		}
	}
	// Tebakan: 9 TIDAK_DIKENAL + 1 INVALID_FORMAT = 10 gagal, masih dijawab.
	for i := 0; i < 10; i++ {
		short, want := "ZZZZZZZZ", "TIDAK_DIKENAL"
		if i == 9 {
			short, want = "UUUU-1111", "INVALID_FORMAT"
		}
		rec, res := manual(key, short)
		if rec.Code != http.StatusOK || res.Result != want {
			t.Fatalf("percobaan %d = %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	// Gagal ke-11 dikunci walau kodenya benar (kunci dicek sebelum pencarian).
	rec, _ := manual(key, "77777777")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" ||
		!strings.Contains(rec.Body.String(), `"code":"MANUAL_ENTRY_LOCKED"`) {
		t.Fatalf("percobaan ke-11 = %d (Retry-After %q) %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}
	// Kunci per perangkat: Gerbang B tidak ikut terkunci.
	if rec, res := manual(keyB, "55555555"); rec.Code != http.StatusOK || res.Result != "VALID" {
		t.Fatalf("Gerbang B setelah Gerbang A terkunci = %d %s", rec.Code, rec.Body.String())
	}
	// QR (kamera) tidak terkena batas input manual.
	if _, res := e.scan(key, scanCode("kode-qr-rahasia-000009")); res.Result != "VALID" {
		t.Fatalf("scan QR setelah batas manual = %+v", res)
	}

	// 3 r/s per perangkat dengan batas bawaan.
	e2 := newEnv(t, DefaultLimits())
	_, key2 := e2.newDevice(uuid4(), "Gerbang B")
	codes := []int{}
	var last string
	for i := 0; i < 4; i++ {
		rec, _ := e2.scan(key2, scanCode("kode-qr-tidak-ada-00009"))
		codes = append(codes, rec.Code)
		last = rec.Body.String()
	}
	if codes[0] != 200 || codes[2] != 200 || codes[3] != http.StatusTooManyRequests || !strings.Contains(last, `"code":"RATE_LIMITED"`) {
		t.Fatalf("status 4 permintaan beruntun = %v %s", codes, last)
	}
}

func TestIntegrationDeviceLifecycle(t *testing.T) {
	e := newEnv(t, nil)
	ev := uuid4()
	now := time.Now().UTC()
	rec := e.coreCall(http.MethodPost, "/devices", map[string]any{"event_ref": ev, "label": "Gerbang Utara", "valid_from": now, "valid_until": now.Add(time.Hour)})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST devices = %d %s", rec.Code, rec.Body.String())
	}
	c := decode[service.DeviceCreated](t, rec)
	if c.Device.Status != "pending_enroll" || len(c.EnrollCode) != 8 || c.EnrollExpiresAt.Sub(now) > 16*time.Minute {
		t.Fatalf("perangkat baru = %+v", c)
	}
	// Enroll pakai kode 8 karakter (huruf kecil + tanda hubung dinormalkan).
	code := strings.ToLower(c.EnrollCode[:4] + "-" + c.EnrollCode[4:])
	rec = e.do(http.MethodPost, "/absensi/api/v1/devices/enroll", nil, map[string]any{"enroll_code": code})
	if rec.Code != http.StatusCreated {
		t.Fatalf("enroll kode = %d %s", rec.Code, rec.Body.String())
	}
	en := decode[service.EnrollResult](t, rec)
	if en.DeviceID != c.Device.ID || len(en.DeviceKey) != 43 {
		t.Fatalf("enroll = %+v", en)
	}
	// Sekali pakai.
	if rec := e.do(http.MethodPost, "/absensi/api/v1/devices/enroll", nil, map[string]any{"enroll_token": c.EnrollToken}); rec.Code != http.StatusConflict {
		t.Fatalf("enroll ulang = %d", rec.Code)
	}
	if rec := e.do(http.MethodPost, "/absensi/api/v1/devices/enroll", nil, map[string]any{"enroll_code": "ZZZZZZZZ"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("kode tak dikenal = %d", rec.Code)
	}
	// Token kedaluwarsa.
	rec = e.coreCall(http.MethodPost, "/devices", map[string]any{"event_ref": ev, "label": "Gerbang Selatan", "valid_from": now, "valid_until": now.Add(time.Hour)})
	c2 := decode[service.DeviceCreated](t, rec)
	_, _ = testPool.Exec(context.Background(), `UPDATE enroll_tokens SET expires_at = now() - interval '1 minute' WHERE device_id = $1`, c2.Device.ID)
	if rec := e.do(http.MethodPost, "/absensi/api/v1/devices/enroll", nil, map[string]any{"enroll_token": c2.EnrollToken}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("token kedaluwarsa = %d", rec.Code)
	}
	// Daftar dan filter status.
	rec = e.coreCall(http.MethodGet, "/devices?event_ref="+ev+"&status=active", nil)
	l := decode[service.DeviceList](t, rec)
	if len(l.Items) != 1 || l.Items[0].ID != en.DeviceID || l.Items[0].Status != "active" {
		t.Fatalf("devices aktif = %+v", l)
	}
	rec = e.coreCall(http.MethodGet, "/devices?limit=1", nil)
	l = decode[service.DeviceList](t, rec)
	if len(l.Items) != 1 || l.Pagination.NextCursor == nil {
		t.Fatalf("halaman 1 devices = %+v", l)
	}
	rec = e.coreCall(http.MethodGet, "/devices?limit=1&cursor="+*l.Pagination.NextCursor, nil)
	if l2 := decode[service.DeviceList](t, rec); len(l2.Items) != 1 || l2.Items[0].ID == l.Items[0].ID {
		t.Fatalf("halaman 2 devices = %+v", l2)
	}
	// Cabut seketika.
	if rec := e.coreCall(http.MethodDelete, "/devices/"+en.DeviceID, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d", rec.Code)
	}
	rec, _ = e.scan(en.DeviceKey, scanCode("kode-qr-tidak-ada-00001"))
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "DEVICE_REVOKED") {
		t.Fatalf("scan perangkat dicabut = %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.coreCall(http.MethodDelete, "/devices/"+uuid4(), nil); rec.Code != http.StatusNotFound {
		t.Fatalf("DELETE tak ada = %d", rec.Code)
	}
}

func TestIntegrationWebhookDeliveryRetry(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	ev, ref := uuid4(), uuid4()
	e.putPass(ref, activePass(ev, "kode-qr-rahasia-000004", "GH78JK90", 1))
	_, key := e.newDevice(ev, "Gerbang A")
	e.core.statuses = []int{503, 500}

	if _, res := e.scan(key, scanCode("kode-qr-rahasia-000004")); res.Result != "VALID" {
		t.Fatalf("scan = %+v", res)
	}
	// Percobaan 1 gagal (503) -> retrying dengan jeda 10 dtk.
	e.advance(2 * time.Second) // jam dispatcher dibuat sebelum scan
	if n, err := e.disp.RunOnce(ctx); err != nil || n != 1 {
		t.Fatalf("RunOnce #1 = %d %v", n, err)
	}
	rec := e.coreCall(http.MethodGet, "/webhook-deliveries?status=retrying", nil)
	l := decode[service.DeliveryList](t, rec)
	if len(l.Items) != 1 || l.Items[0].Attempts != 1 || l.Items[0].LastStatusCode == nil || *l.Items[0].LastStatusCode != 503 || l.Items[0].NextAttemptAt == nil {
		t.Fatalf("setelah gagal 1 = %s", rec.Body.String())
	}
	// Belum jatuh tempo: tidak dikirim.
	if n, _ := e.disp.RunOnce(ctx); n != 0 {
		t.Fatalf("terkirim sebelum jatuh tempo")
	}
	e.advance(time.Minute)
	if n, _ := e.disp.RunOnce(ctx); n != 1 { // 500
		t.Fatal("percobaan 2 tidak terjadi")
	}
	e.advance(time.Minute)
	if n, _ := e.disp.RunOnce(ctx); n != 1 { // 204
		t.Fatal("percobaan 3 tidak terjadi")
	}
	rec = e.coreCall(http.MethodGet, "/webhook-deliveries?status=delivered", nil)
	l = decode[service.DeliveryList](t, rec)
	if len(l.Items) != 1 || l.Items[0].Attempts != 3 || l.Items[0].DeliveredAt == nil || l.Items[0].EventType != "scan.accepted" {
		t.Fatalf("terkirim = %s", rec.Body.String())
	}

	reqs := e.core.requests()
	if len(reqs) != 3 {
		t.Fatalf("core menerima %d permintaan", len(reqs))
	}
	id := reqs[0].header.Get("webhook-id")
	seenTS := map[string]bool{}
	for i, r := range reqs {
		if r.header.Get("webhook-id") != id || !strings.HasPrefix(id, "msg_") {
			t.Fatalf("webhook-id berubah pada percobaan %d", i+1)
		}
		ts := r.header.Get("webhook-timestamp")
		if seenTS[ts] {
			t.Fatalf("webhook-timestamp tidak diperbarui pada percobaan %d", i+1)
		}
		seenTS[ts] = true
		at := e.disp.Now()
		if !webhook.Verify([]byte(testSecret), id, ts, r.header.Get("webhook-signature"), r.body, at, 24*time.Hour) {
			t.Fatalf("tanda tangan percobaan %d tidak valid", i+1)
		}
	}
	var evt struct {
		Type string `json:"type"`
		Data struct {
			TicketRef   string `json:"ticket_ref"`
			Result      string `json:"result"`
			DeviceLabel string `json:"device_label"`
			EntryMethod string `json:"entry_method"`
		} `json:"data"`
	}
	if err := json.Unmarshal(reqs[2].body, &evt); err != nil || evt.Type != "scan.accepted" || evt.Data.TicketRef != ref ||
		evt.Data.Result != "VALID" || evt.Data.DeviceLabel != "Gerbang A" || evt.Data.EntryMethod != "qr" {
		t.Fatalf("payload = %s (%v)", reqs[2].body, err)
	}

	// Lewat 24 jam -> failed; retry manual -> terkirim; retry lagi -> 409.
	e.core.statuses = []int{503}
	if _, res := e.scan(key, scanCode("kode-qr-tidak-ada-00004")); res.Result != "TIDAK_DIKENAL" {
		t.Fatalf("scan ditolak = %+v", res)
	}
	e.advance(25 * time.Hour)
	if n, _ := e.disp.RunOnce(ctx); n != 1 {
		t.Fatal("percobaan scan.rejected tidak terjadi")
	}
	rec = e.coreCall(http.MethodGet, "/webhook-deliveries?status=failed", nil)
	l = decode[service.DeliveryList](t, rec)
	if len(l.Items) != 1 || l.Items[0].EventType != "scan.rejected" {
		t.Fatalf("failed = %s", rec.Body.String())
	}
	st := decode[service.PartnerStatus](t, e.coreCall(http.MethodGet, "/status", nil))
	if st.Status != "degraded" || st.Webhook.Failed != 1 {
		t.Fatalf("status setelah failed = %+v", st)
	}
	rec = e.coreCall(http.MethodPost, "/webhook-deliveries/"+l.Items[0].ID+"/retry", nil)
	if rec.Code != http.StatusAccepted || decode[service.Delivery](t, rec).Status != "retrying" {
		t.Fatalf("retry manual = %d %s", rec.Code, rec.Body.String())
	}
	if n, _ := e.disp.RunOnce(ctx); n != 1 {
		t.Fatal("retry manual tidak dikirim")
	}
	if rec := e.coreCall(http.MethodPost, "/webhook-deliveries/"+l.Items[0].ID+"/retry", nil); rec.Code != http.StatusConflict {
		t.Fatalf("retry yang sudah terkirim = %d", rec.Code)
	}
	if rec := e.coreCall(http.MethodPost, "/webhook-deliveries/"+uuid4()+"/retry", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("retry tak ada = %d", rec.Code)
	}
}

func TestIntegrationCheckin(t *testing.T) {
	e := newEnv(t, nil)
	ev, ref := uuid4(), uuid4()
	e.putPass(ref, activePass(ev, "kode-qr-rahasia-000005", "JK90MN12", 1))
	rec := e.coreCall(http.MethodPost, "/passes/"+ref+"/checkin", map[string]any{"reason": "QR rusak, identitas dicek", "actor_label": "Meja Panitia"})
	res := decode[service.ScanResult](t, rec)
	if rec.Code != http.StatusOK || res.Result != "VALID" || res.EntryMethod != "manual" {
		t.Fatalf("checkin = %d %s", rec.Code, rec.Body.String())
	}
	rec = e.coreCall(http.MethodPost, "/passes/"+ref+"/checkin", map[string]any{"reason": "QR rusak, identitas dicek"})
	if r := decode[service.ScanResult](t, rec); r.Result != "ALREADY_RECORDED" {
		t.Fatalf("checkin ulang = %s", rec.Body.String())
	}
	if rec := e.coreCall(http.MethodPost, "/passes/"+uuid4()+"/checkin", map[string]any{"reason": "tidak ada tiket"}); rec.Code != http.StatusNotFound {
		t.Fatalf("checkin tak ada = %d", rec.Code)
	}
	rec = e.coreCall(http.MethodGet, "/scans/recent?event_ref="+ev, nil)
	recent := decode[struct {
		Items []service.RecentScan `json:"items"`
	}](t, rec)
	if len(recent.Items) != 2 || recent.Items[1].DeviceID != service.NilUUID || recent.Items[1].DeviceLabel != "Meja Panitia" {
		t.Fatalf("recent = %+v", recent.Items)
	}
	if n := countRows(t, `SELECT count(*) FROM webhook_deliveries`); n != 2 {
		t.Fatalf("webhook checkin = %d", n)
	}
}
