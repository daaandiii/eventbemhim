//go:build integration

package events

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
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

// posterJPEG membuat JPEG 1600x1200 tersimpan dengan EXIF orientasi 6 (tampil
// 1200x1600) dan komentar berisi penanda yang tidak boleh lolos ke keluaran.
func posterJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1600, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 1600; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x / 7), uint8(y / 5), 140, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	tiff := []byte("II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00GPS-RAHASIA")
	seg := func(m byte, body []byte) []byte {
		out := []byte{0xFF, m, 0, 0}
		binary.BigEndian.PutUint16(out[2:], uint16(len(body)+2))
		return append(out, body...)
	}
	raw := buf.Bytes()
	out := append([]byte{}, raw[:2]...)
	out = append(out, seg(0xE1, append([]byte("Exif\x00\x00"), tiff...))...)
	out = append(out, seg(0xFE, []byte("KOMENTAR-RAHASIA"))...)
	return append(out, raw[2:]...)
}

func posterPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = uint8(i % 251)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestPosterDanHalamanOG: unggah/ganti/hapus poster (BL-51), penyajian publik
// hanya untuk event terbit (cache panjang + nosniff), pratinjau panel, isolasi
// org, halaman OG per slug, dan audit tanpa isi berkas.
func TestPosterDanHalamanOG(t *testing.T) {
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
	orgA := one(`INSERT INTO organizations (slug, name, short_code) VALUES ('bem-poster', 'BEM Poster', 'BEMP') RETURNING id::text`)
	orgB := one(`INSERT INTO organizations (slug, name, short_code) VALUES ('him-lain', 'HIM Lain', 'HIML') RETURNING id::text`)
	panitia := one(`INSERT INTO users (email, full_name) VALUES ('panitia@poster.id', 'Panitia') RETURNING id::text`)
	evB := one(`INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity, created_by, published_at)
		VALUES ($1::uuid, 'Event Org Lain', 'published', now() + interval '2 day', now() + interval '3 day', 10, $2::uuid, now())
		RETURNING id::text`, orgB, panitia)

	base, err := platform.ParseBaseURL("https://bemhim.example.id")
	if err != nil {
		t.Fatal(err)
	}
	kr, _ := audit.ParseKeys(testKey)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := deps.Deps{Cfg: platform.Config{PublicBaseURL: base}, DB: db.New(pg.App, audit.NewChain(kr, log), log), Log: log,
		Clock: deps.SystemClock{}}
	p := &authn.Principal{UserID: uuid.MustParse(panitia), Role: "participant", Verified: true}
	inject := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithPrincipal(r.Context(), p)))
		})
	}
	reg := httpx.NewRegistrar(chi.NewRouter(), map[httpx.Policy]httpx.Guard{httpx.OrgMember: httpx.KetuaGuard(inject), httpx.Participant: inject,
		httpx.Admin: inject, httpx.Internal: inject})
	Register(reg, d)
	do := func(method, path string, body []byte, ctype string, hdr ...string) *httptest.ResponseRecorder {
		t.Helper()
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req := httptest.NewRequest(method, "/api/v1"+path, rd)
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		for i := 0; i+1 < len(hdr); i += 2 {
			req.Header.Set(hdr[i], hdr[i+1])
		}
		rec := httptest.NewRecorder()
		reg.Router().ServeHTTP(rec, req)
		return rec
	}
	jsonOf := func(rec *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("JSON %d: %v\n%s", rec.Code, err, rec.Body.String())
		}
		return out
	}
	want := func(rec *httptest.ResponseRecorder, status int, code, what string) *httptest.ResponseRecorder {
		t.Helper()
		if rec.Code != status {
			t.Fatalf("%s: status %d, mau %d\n%s", what, rec.Code, status, rec.Body.String())
		}
		if code != "" {
			if out := jsonOf(rec); out["code"] != code {
				t.Fatalf("%s: code %v, mau %s", what, out["code"], code)
			}
		}
		return rec
	}
	ver := func(m map[string]any) string { return strconv.Itoa(int(m["version"].(float64))) }

	// 1) Event draft; poster JPEG dengan EXIF orientasi 6 dan komentar.
	starts := time.Now().UTC().Add(72 * time.Hour).Truncate(time.Hour)
	body := `{"slug":"seminar-poster","title":"Seminar \"Data\" <AI> & Etika","summary":"Bedah karier data.","venue":"Aula Utama",` +
		`"starts_at":"` + starts.Format(time.RFC3339) + `","ends_at":"` + starts.Add(3*time.Hour).Format(time.RFC3339) +
		`","capacity":50,"price_idr":25000}`
	ev := jsonOf(want(do("POST", "/orgs/"+orgA+"/events", []byte(body), "application/json"), 201, "", "buat event"))
	evID := ev["id"].(string)
	panel := "/orgs/" + orgA + "/events/" + evID
	if ev["poster"] != nil {
		t.Fatalf("event baru sudah berposter: %v", ev["poster"])
	}
	up := jsonOf(want(do("PUT", panel+"/poster", posterJPEG(t), "image/jpeg"), 200, "", "unggah JPEG"))
	posterID := up["id"].(string)
	if up["content_type"] != "image/jpeg" || up["width"] != float64(1200) || up["height"] != float64(1600) ||
		up["url"] != "/api/v1/posters/"+posterID || up["og_url"] != "/api/v1/posters/"+posterID+"/og" {
		t.Fatalf("respons unggah: %v", up)
	}
	got := jsonOf(want(do("GET", panel, nil, ""), 200, "", "event panel"))
	if pm, _ := got["poster"].(map[string]any); pm == nil || pm["id"] != posterID {
		t.Fatalf("poster di event panel: %v", got["poster"])
	}

	// 2) Draft: publik 404, panel 200 (private, no-store) tanpa metadata.
	want(do("GET", "/posters/"+posterID, nil, ""), 404, "NOT_FOUND", "poster draft publik")
	want(do("GET", "/posters/"+posterID+"/og", nil, ""), 404, "NOT_FOUND", "og draft publik")
	rec := want(do("GET", panel+"/poster", nil, ""), 200, "", "poster panel")
	if rec.Header().Get("Content-Type") != "image/jpeg" || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("header poster panel: %v", rec.Header())
	}
	full := rec.Body.Bytes()
	for _, leak := range []string{"RAHASIA", "Exif"} {
		if bytes.Contains(full, []byte(leak)) {
			t.Fatalf("poster tersimpan masih memuat %q", leak)
		}
	}
	if cfg, err := jpeg.DecodeConfig(bytes.NewReader(full)); err != nil || cfg.Width != 1200 || cfg.Height != 1600 {
		t.Fatalf("dekode poster panel: %+v %v", cfg, err)
	}
	if r := do("GET", "/events/seminar-poster/og", nil, ""); r.Code != 404 || !strings.HasPrefix(r.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("OG draft: %d %s", r.Code, r.Header().Get("Content-Type"))
	}

	// 3) Terbitkan: poster publik dengan cache panjang dan nosniff; If-None-Match = 304.
	ev = jsonOf(want(do("PATCH", panel, []byte(`{"status":"published","version":`+ver(got)+`}`), "application/json"), 200, "", "terbitkan"))
	rec = want(do("GET", "/posters/"+posterID, nil, ""), 200, "", "poster publik")
	if rec.Header().Get("Cache-Control") != posterCacheImmutable || rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec.Header().Get("Content-Type") != "image/jpeg" || !bytes.Equal(rec.Body.Bytes(), full) {
		t.Fatalf("poster publik: %v", rec.Header())
	}
	etag := rec.Header().Get("ETag")
	want(do("GET", "/posters/"+posterID, nil, "", "If-None-Match", etag), 304, "", "poster publik 304")
	rec = want(do("GET", "/posters/"+posterID+"/og", nil, ""), 200, "", "og publik")
	og, err := jpeg.DecodeConfig(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || og.Width != 900 || og.Height != 1200 || rec.Body.Len() > 300<<10 || rec.Header().Get("ETag") == etag {
		t.Fatalf("og publik: %+v %v %d byte etag %s", og, err, rec.Body.Len(), rec.Header().Get("ETag"))
	}
	pub := jsonOf(want(do("GET", "/events/seminar-poster", nil, ""), 200, "", "detail publik"))
	if pm, _ := pub["poster"].(map[string]any); pm == nil || pm["url"] != "/api/v1/posters/"+posterID {
		t.Fatalf("poster di detail publik: %v", pub["poster"])
	}
	list := jsonOf(want(do("GET", "/events?org=bem-poster", nil, ""), 200, "", "daftar publik"))
	items, _ := list["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["poster"] == nil {
		t.Fatalf("poster di daftar publik: %v", list)
	}

	// 4) Halaman OG per slug (dan per UUID: og:url tetap memakai slug).
	for _, ref := range []string{"seminar-poster", evID} {
		rec = do("GET", "/events/"+ref+"/og", nil, "")
		html := rec.Body.String()
		if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
			rec.Header().Get("Cache-Control") != "private, max-age=300" || rec.Header().Get("Vary") != "User-Agent" {
			t.Fatalf("OG %s: %d %v", ref, rec.Code, rec.Header())
		}
		for _, s := range []string{
			`<meta property="og:title" content="Seminar &#34;Data&#34; &lt;AI&gt; &amp; Etika">`,
			`<meta property="og:url" content="https://bemhim.example.id/events/seminar-poster">`,
			`<meta property="og:image" content="https://bemhim.example.id/api/v1/posters/` + posterID + `/og">`,
			`<meta property="og:image:width" content="900">`,
			`<meta property="og:image:height" content="1200">`,
			`<meta name="twitter:card" content="summary_large_image">`,
			"WIB · Aula Utama · Rp25.000 · BEM Poster. Bedah karier data.",
		} {
			if !strings.Contains(html, s) {
				t.Fatalf("OG %s tidak memuat %s\n%s", ref, s, html)
			}
		}
		if strings.Contains(html, "<AI>") {
			t.Fatalf("OG %s tidak meng-escape judul", ref)
		}
	}
	for _, ref := range []string{"tidak-ada", "BUKAN_SLUG!"} {
		if r := do("GET", "/events/"+ref+"/og", nil, ""); r.Code != 404 || !strings.Contains(r.Body.String(), "Event tidak ditemukan") {
			t.Fatalf("OG %s: %d", ref, r.Code)
		}
	}

	// 5) Ganti dengan PNG lewat multipart: URL lama mati, baris tetap satu.
	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	fw, _ := mw.CreateFormFile("file", "poster.png")
	_, _ = fw.Write(posterPNG(t, 600, 800))
	_ = mw.Close()
	up = jsonOf(want(do("PUT", panel+"/poster", mp.Bytes(), mw.FormDataContentType()), 200, "", "ganti PNG"))
	newID := up["id"].(string)
	if newID == posterID || up["content_type"] != "image/png" || up["width"] != float64(600) {
		t.Fatalf("respons ganti: %v", up)
	}
	want(do("GET", "/posters/"+posterID, nil, ""), 404, "NOT_FOUND", "URL poster lama")
	if r := want(do("GET", "/posters/"+newID, nil, ""), 200, "", "poster baru"); r.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("poster baru: %v", r.Header())
	}
	if n := count(`SELECT count(*) FROM event_posters WHERE event_id = $1::uuid`, evID); n != 1 {
		t.Fatalf("baris poster = %d, mau 1", n)
	}

	// 6) Penolakan berkas.
	want(do("PUT", panel+"/poster", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00"), "image/gif"), 415, "UNSUPPORTED_MEDIA_TYPE", "content-type gif")
	want(do("PUT", panel+"/poster", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00"), "application/octet-stream"), 415, "UNSUPPORTED_POSTER_FORMAT", "gif")
	out := jsonOf(want(do("PUT", panel+"/poster", []byte("RIFF\x10\x00\x00\x00WEBPVP8 \x00\x00\x00\x00"), "image/webp"), 415,
		"UNSUPPORTED_POSTER_FORMAT", "webp"))
	if !strings.Contains(out["detail"].(string), "WebP") {
		t.Fatalf("pesan webp: %v", out["detail"])
	}
	want(do("PUT", panel+"/poster", posterPNG(t, 120, 120), "image/png"), 422, "POSTER_TOO_SMALL", "poster kecil")
	want(do("PUT", panel+"/poster", []byte{}, "image/png"), 422, "POSTER_REQUIRED", "body kosong")
	want(do("PUT", panel+"/poster", []byte(`{}`), "application/json"), 415, "UNSUPPORTED_MEDIA_TYPE", "json")
	want(do("PUT", panel+"/poster", append([]byte("\xFF\xD8\xFF"), make([]byte, 2<<20)...), "image/jpeg"), 413, "POSTER_TOO_LARGE", "terlalu besar")
	want(do("PUT", panel+"/poster", []byte("\xFF\xD8\xFF\xE0\x00\x10JFIF"), "image/jpeg"), 422, "INVALID_POSTER", "jpeg rusak")

	// 7) Isolasi org: event org lain = 404 untuk unggah, ambil, dan hapus.
	for _, path := range []string{"/orgs/" + orgA + "/events/" + evB + "/poster", "/orgs/" + orgB + "/events/" + evID + "/poster"} {
		want(do("PUT", path, posterPNG(t, 400, 400), "image/png"), 404, "NOT_FOUND", "unggah lintas org "+path)
		want(do("GET", path, nil, ""), 404, "NOT_FOUND", "ambil lintas org "+path)
		want(do("DELETE", path, nil, ""), 404, "NOT_FOUND", "hapus lintas org "+path)
	}

	// 8) Draft yang dibatalkan sebelum terbit: poster tidak pernah publik.
	body2 := strings.Replace(strings.Replace(body, "seminar-poster", "draft-poster", 1), `"Bedah karier data."`, "null", 1)
	ev2 := jsonOf(want(do("POST", "/orgs/"+orgA+"/events", []byte(body2), "application/json"), 201, "", "buat draft"))
	panel2 := "/orgs/" + orgA + "/events/" + ev2["id"].(string)
	up2 := jsonOf(want(do("PUT", panel2+"/poster", posterPNG(t, 400, 400), "image/png"), 200, "", "unggah draft"))
	want(do("PATCH", panel2, []byte(`{"status":"cancelled","version":`+ver(ev2)+`}`), "application/json"), 200, "", "batal draft")
	want(do("GET", "/posters/"+up2["id"].(string), nil, ""), 404, "NOT_FOUND", "poster draft batal")
	if r := do("GET", "/events/draft-poster/og", nil, ""); r.Code != 404 {
		t.Fatalf("OG draft batal: %d", r.Code)
	}

	// 9) Event terbit dibatalkan: poster terkunci (409), tetap tampil, OG bertanda; hapus tetap boleh.
	want(do("PATCH", panel, []byte(`{"status":"cancelled","version":`+ver(ev)+`}`), "application/json"), 200, "", "batal event")
	want(do("PUT", panel+"/poster", posterPNG(t, 400, 400), "image/png"), 409, "EVENT_LOCKED", "unggah event batal")
	want(do("GET", "/posters/"+newID, nil, ""), 200, "", "poster event batal")
	if html := do("GET", "/events/seminar-poster/og", nil, "").Body.String(); !strings.Contains(html, `content="Dibatalkan: Seminar`) ||
		strings.Contains(html, "Rp25.000") {
		t.Fatalf("OG event batal:\n%s", html)
	}
	want(do("DELETE", panel+"/poster", nil, ""), 204, "", "hapus poster")
	want(do("DELETE", panel+"/poster", nil, ""), 204, "", "hapus poster lagi")
	want(do("GET", "/posters/"+newID, nil, ""), 404, "NOT_FOUND", "poster terhapus")
	want(do("GET", panel+"/poster", nil, ""), 404, "NOT_FOUND", "poster panel terhapus")
	got = jsonOf(want(do("GET", panel, nil, ""), 200, "", "event setelah hapus"))
	if got["poster"] != nil {
		t.Fatalf("poster masih ada di event: %v", got["poster"])
	}
	if html := do("GET", "/events/seminar-poster/og", nil, "").Body.String(); !strings.Contains(html,
		`<meta property="og:image" content="https://bemhim.example.id/brand/unipi.png">`) {
		t.Fatalf("OG tanpa poster harus memakai gambar cadangan:\n%s", html)
	}

	// 10) Audit: unggah dan hapus tercatat tanpa isi berkas; rantai utuh.
	if n := count(`SELECT count(*) FROM audit_log WHERE action = 'event.poster_updated'`); n != 3 {
		t.Fatalf("audit event.poster_updated = %d, mau 3", n)
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE action = 'event.poster_updated' AND details->>'replaced' = 'true'`); n != 1 {
		t.Fatalf("audit penggantian = %d, mau 1", n)
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE action = 'event.poster_removed' AND details->>'poster_id' = $1`, newID); n != 1 {
		t.Fatalf("audit event.poster_removed = %d, mau 1", n)
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE details_text LIKE '%RAHASIA%'`); n != 0 {
		t.Fatalf("audit memuat isi berkas (%d baris)", n)
	}
	vres, err := audit.Verify(ctx, pg.App, kr)
	if err != nil || !vres.Valid() {
		t.Fatalf("audit: %+v %v", vres, err)
	}
}
