package absensiclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	testKey    = "kunci-tes"
	ticketRef  = "0192f0a1-b2c3-7d5e-8f90-a1b2c3d4e5f6"
	eventRef   = "0192f0a1-b2c3-7d5e-8f90-a1b2c3d4e5f7"
	deviceID   = "0192f0a1-b2c3-7d5e-8f90-a1b2c3d4e5f8"
	deliveryID = "0192f0a1-b2c3-7d5e-8f90-a1b2c3d4e5f9"
)

type captured struct {
	method, path, query, apiKey, ua, ctype, reqID string
	body                                          []byte
}

func newTestClient(t *testing.T, status int, respBody string, got *captured) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*got = captured{
			method: r.Method, path: r.URL.Path, query: r.URL.RawQuery,
			apiKey: r.Header.Get("X-Api-Key"), ua: r.Header.Get("User-Agent"),
			ctype: r.Header.Get("Content-Type"), reqID: r.Header.Get("X-Request-Id"), body: b,
		}
		if status >= 400 {
			w.Header().Set("Content-Type", "application/problem+json")
		} else {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, respBody)
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL+"/", testKey, WithHeaderFunc(func(ctx context.Context, h http.Header) {
		h.Set("X-Request-Id", "req-123")
	}))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const passJSON = `{"ticket_ref":"` + ticketRef + `","event_ref":"` + eventRef + `","status":"active","version":2,
"valid_from":"2026-10-17T08:00:00+07:00","valid_until":"2026-10-17T17:00:00+07:00","used_at":null,
"used_by_device_label":null,"updated_at":"2026-10-17T05:00:00Z"}`

func TestNewValidation(t *testing.T) {
	for _, base := range []string{"", "absensi:8080", "ftp://absensi", "http://"} {
		if _, err := New(base, testKey); err == nil {
			t.Errorf("New(%q) harus gagal", base)
		}
	}
	if _, err := New("http://absensi:8080", ""); err == nil {
		t.Error("API key kosong harus gagal")
	}
	c, err := New("http://absensi:8080/", testKey)
	if err != nil {
		t.Fatal(err)
	}
	if c.baseURL != "http://absensi:8080" || c.http.Timeout != DefaultTimeout || c.userAgent != DefaultUserAgent {
		t.Fatalf("bawaan salah: %q %v %q", c.baseURL, c.http.Timeout, c.userAgent)
	}
}

func TestPutPass(t *testing.T) {
	for _, tc := range []struct {
		status  int
		applied string
		created bool
	}{{http.StatusCreated, "true", true}, {http.StatusOK, "false", false}} {
		var got captured
		c := newTestClient(t, tc.status, `{"pass":`+passJSON+`,"applied":`+tc.applied+`}`, &got)
		code, short := "0123456789ABCDEFGHJKMNPQRSTVWXYZ", "7K3M9P2Q"
		res, err := c.PutPass(context.Background(), ticketRef, PassUpsert{
			EventRef: eventRef, PassCode: &code, ShortCode: &short, Status: PassActive, Version: 2,
			ValidFrom: time.Date(2026, 10, 17, 1, 0, 0, 0, time.UTC), ValidUntil: time.Date(2026, 10, 17, 10, 0, 0, 0, time.UTC),
		})
		if err != nil {
			t.Fatal(err)
		}
		if got.method != http.MethodPut || got.path != "/absensi/api/v1/passes/"+ticketRef {
			t.Fatalf("request = %s %s", got.method, got.path)
		}
		if got.apiKey != testKey || got.ua != DefaultUserAgent || got.ctype != "application/json" || got.reqID != "req-123" {
			t.Fatalf("header salah: %+v", got)
		}
		var body map[string]any
		if err := json.Unmarshal(got.body, &body); err != nil {
			t.Fatal(err)
		}
		if body["pass_code"] != code || body["short_code"] != short || body["status"] != "active" || body["version"] != float64(2) || body["event_ref"] != eventRef {
			t.Fatalf("body salah: %v", body)
		}
		if res.Created != tc.created || res.Applied != (tc.applied == "true") || res.Pass.Version != 2 || res.Pass.UsedAt != nil {
			t.Fatalf("hasil salah: %+v", res)
		}
	}
}

func TestPutPassErasedSendsNullCodes(t *testing.T) {
	var got captured
	c := newTestClient(t, http.StatusOK, `{"pass":`+passJSON+`,"applied":true}`, &got)
	if _, err := c.PutPass(context.Background(), ticketRef, PassUpsert{EventRef: eventRef, Status: PassErased, Version: 3}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got.body), `"pass_code":null`) || !strings.Contains(string(got.body), `"short_code":null`) {
		t.Fatalf("erased harus mengirim null: %s", got.body)
	}
}

func TestGetPassNotFound(t *testing.T) {
	var got captured
	c := newTestClient(t, http.StatusNotFound, `{"type":"about:blank","title":"Tidak ditemukan","status":404,"detail":"Pass tidak ada.","code":"pass_not_found","request_id":"r-9"}`, &got)
	_, err := c.GetPass(context.Background(), ticketRef)
	if !errors.Is(err, ErrNotFound) || errors.Is(err, ErrServer) {
		t.Fatalf("mau ErrNotFound, dapat %v", err)
	}
	var ae *APIError
	if !errors.As(err, &ae) || ae.Code != "pass_not_found" || ae.RequestID != "r-9" || ae.Op != "getPass" {
		t.Fatalf("APIError salah: %+v", ae)
	}
	if IsRetryable(err) {
		t.Fatal("404 tidak boleh retryable")
	}
	if got.method != http.MethodGet || got.path != "/absensi/api/v1/passes/"+ticketRef {
		t.Fatalf("request = %s %s", got.method, got.path)
	}
}

func TestListPasses(t *testing.T) {
	var got captured
	c := newTestClient(t, http.StatusOK, `{"items":[`+passJSON+`],"pagination":{"next_cursor":"`+ticketRef+`","limit":1,"total":null}}`, &got)
	res, err := c.ListPasses(context.Background(), ListPassesParams{EventRef: eventRef, After: "abc", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got.path != "/absensi/api/v1/passes" || got.query != "after=abc&event_ref="+eventRef+"&limit=1" {
		t.Fatalf("request = %s ? %s", got.path, got.query)
	}
	if len(res.Items) != 1 || res.Pagination.NextCursor == nil || *res.Pagination.NextCursor != ticketRef || res.Pagination.Total != nil {
		t.Fatalf("hasil salah: %+v", res)
	}
}

const deviceJSON = `{"id":"` + deviceID + `","event_ref":"` + eventRef + `","label":"Gerbang A","status":"pending_enroll",
"valid_from":"2026-10-17T00:00:00Z","valid_until":"2026-10-17T12:00:00Z","revoked_at":null,"last_seen_at":null,"created_at":"2026-10-17T00:00:00Z"}`

func TestDevices(t *testing.T) {
	var got captured
	c := newTestClient(t, http.StatusCreated, `{"device":`+deviceJSON+`,"enroll_token":"tok","enroll_code":"123456","enroll_expires_at":"2026-10-17T00:15:00Z"}`, &got)
	dc, err := c.CreateDevice(context.Background(), DeviceCreate{EventRef: eventRef, Label: "Gerbang A",
		ValidFrom: time.Date(2026, 10, 17, 0, 0, 0, 0, time.UTC), ValidUntil: time.Date(2026, 10, 17, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodPost || got.path != "/absensi/api/v1/devices" || dc.EnrollToken != "tok" || dc.Device.ID != deviceID {
		t.Fatalf("create salah: %s %s %+v", got.method, got.path, dc)
	}

	c = newTestClient(t, http.StatusOK, `{"items":[`+deviceJSON+`],"pagination":{"next_cursor":null,"limit":50}}`, &got)
	dl, err := c.ListDevices(context.Background(), ListDevicesParams{EventRef: eventRef, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	if got.query != "event_ref="+eventRef+"&status=active" || len(dl.Items) != 1 || dl.Pagination.NextCursor != nil {
		t.Fatalf("list salah: %q %+v", got.query, dl)
	}

	c = newTestClient(t, http.StatusNoContent, ``, &got)
	if err := c.DeleteDevice(context.Background(), deviceID); err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodDelete || got.path != "/absensi/api/v1/devices/"+deviceID {
		t.Fatalf("delete salah: %s %s", got.method, got.path)
	}
}

func TestScansDeliveriesStatus(t *testing.T) {
	var got captured
	c := newTestClient(t, http.StatusOK, `{"items":[{"scan_id":"`+deviceID+`","ticket_ref":null,"event_ref":"`+eventRef+`","device_id":"`+deviceID+`",
"device_label":"Gerbang A","result":"TIDAK_DIKENAL","reason":"unknown_code","entry_method":"short_code","scanned_at":"2026-10-17T01:00:00Z","received_at":"2026-10-17T01:00:01Z"}]}`, &got)
	scans, err := c.RecentScans(context.Background(), eventRef, 20)
	if err != nil {
		t.Fatal(err)
	}
	if got.path != "/absensi/api/v1/scans/recent" || got.query != "event_ref="+eventRef+"&limit=20" || len(scans) != 1 || scans[0].TicketRef != nil || scans[0].Result != "TIDAK_DIKENAL" {
		t.Fatalf("recent scans salah: %q %+v", got.query, scans)
	}

	delivery := `{"id":"` + deliveryID + `","webhook_id":"msg_1","event_type":"scan.recorded","scan_id":"` + deviceID + `","status":"failed","attempts":5,
"next_attempt_at":null,"last_status_code":503,"last_error":"Service Unavailable","created_at":"2026-10-17T01:00:00Z","delivered_at":null}`
	c = newTestClient(t, http.StatusOK, `{"items":[`+delivery+`],"pagination":{"next_cursor":null,"limit":50}}`, &got)
	dl, err := c.ListDeliveries(context.Background(), ListDeliveriesParams{Status: "failed", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if got.path != "/absensi/api/v1/webhook-deliveries" || got.query != "limit=50&status=failed" || len(dl.Items) != 1 || *dl.Items[0].LastStatusCode != 503 {
		t.Fatalf("deliveries salah: %q %+v", got.query, dl)
	}

	c = newTestClient(t, http.StatusAccepted, strings.Replace(delivery, `"failed"`, `"retrying"`, 1), &got)
	d, err := c.RetryDelivery(context.Background(), deliveryID)
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodPost || got.path != "/absensi/api/v1/webhook-deliveries/"+deliveryID+"/retry" || d.Status != "retrying" {
		t.Fatalf("retry salah: %s %s %+v", got.method, got.path, d)
	}

	c = newTestClient(t, http.StatusOK, `{"status":"ok","version":"0.1.0","db":"ok","passes_total":10,"passes_active":9,"devices_active":2,
"scans_last_hour":4,"webhook":{"pending":0,"failed":1,"last_success_at":"2026-10-17T01:00:00Z","last_failure_at":null},"checked_at":"2026-10-17T01:00:00Z"}`, &got)
	st, err := c.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.path != "/absensi/api/v1/status" || st.Status != "ok" || st.PassesTotal != 10 || st.Webhook.Failed != 1 || st.Webhook.LastSuccessAt == nil || st.Webhook.LastFailureAt != nil {
		t.Fatalf("status salah: %+v", st)
	}
}

func TestErrorClassification(t *testing.T) {
	var got captured
	c := newTestClient(t, http.StatusServiceUnavailable, `bukan json`, &got)
	_, err := c.Status(context.Background())
	if !errors.Is(err, ErrServer) || !IsRetryable(err) {
		t.Fatalf("503 harus ErrServer + retryable: %v", err)
	}

	c = newTestClient(t, http.StatusUnprocessableEntity, `{"title":"Tidak valid","status":422,"code":"validation_failed","errors":[{"field":"version","message":"wajib"}]}`, &got)
	_, err = c.PutPass(context.Background(), ticketRef, PassUpsert{EventRef: eventRef, Status: PassActive})
	var ae *APIError
	if !errors.Is(err, ErrInvalid) || IsRetryable(err) || !errors.As(err, &ae) || len(ae.Errors) != 1 || ae.Errors[0].Field != "version" {
		t.Fatalf("422 salah: %v", err)
	}

	c = newTestClient(t, http.StatusUnauthorized, `{"status":401}`, &got)
	if _, err := c.GetPass(context.Background(), ticketRef); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("401 harus ErrUnauthorized: %v", err)
	}

	c = newTestClient(t, http.StatusOK, `{rusak`, &got)
	_, err = c.Status(context.Background())
	var de *DecodeError
	if !errors.As(err, &de) {
		t.Fatalf("body rusak harus DecodeError: %v", err)
	}
}

func TestTimeoutIsTransportError(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(block); srv.Close() })
	c, err := New(srv.URL, testKey, WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Status(context.Background())
	var te *TransportError
	if !errors.As(err, &te) || !te.Timeout() || !IsRetryable(err) {
		t.Fatalf("timeout harus TransportError retryable: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Status(ctx); err == nil || IsRetryable(err) {
		t.Fatalf("context dibatalkan tidak boleh retryable: %v", err)
	}
}

func TestAPIKeyNotInErrors(t *testing.T) {
	var got captured
	c := newTestClient(t, http.StatusInternalServerError, `{"detail":"x"}`, &got)
	_, err := c.Status(context.Background())
	if err == nil || strings.Contains(err.Error(), testKey) {
		t.Fatalf("galat tidak boleh memuat API key: %v", err)
	}
}

func TestCheckinPass(t *testing.T) {
	var got captured
	c := newTestClient(t, http.StatusOK, `{"result":"VALID","reason":null,"message":"Hadir","replayed":false,"scan_id":"`+deviceID+`",
"client_scan_id":"`+deliveryID+`","ticket_ref":"`+ticketRef+`","event_ref":"`+eventRef+`","entry_method":"manual",
"scanned_at":"2026-10-17T01:00:00Z","received_at":"2026-10-17T01:00:00Z"}`, &got)
	res, err := c.CheckinPass(context.Background(), ticketRef, CheckinRequest{Reason: "QR rusak, cek KTM", ActorLabel: "Panitia"})
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodPost || got.path != "/absensi/api/v1/passes/"+ticketRef+"/checkin" || res.Result != "VALID" || res.EntryMethod != "manual" {
		t.Fatalf("checkin salah: %s %s %+v", got.method, got.path, res)
	}
	if strings.Contains(string(got.body), "scanned_at") {
		t.Fatalf("scanned_at kosong harus dihilangkan: %s", got.body)
	}
}
