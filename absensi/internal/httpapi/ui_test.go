package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io/fs"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/daaandiii/eventbemhim/absensi/web"
)

var buildMetaRe = regexp.MustCompile(`<meta name="absensi-build" content="([0-9a-f]{16})">`)

var swBundleLineRe = regexp.MustCompile(`(?m)^const BUNDLE = (.*);$`)

func parseSWBundle(t *testing.T, src string) swBundle {
	t.Helper()
	m := swBundleLineRe.FindAllStringSubmatch(src, -1)
	if len(m) != 1 {
		t.Fatalf("sw.js harus memuat tepat satu baris BUNDLE, ada %d", len(m))
	}
	var b swBundle
	if err := json.Unmarshal([]byte(m[0][1]), &b); err != nil {
		t.Fatalf("BUNDLE bukan JSON: %v: %s", err, m[0][1])
	}
	return b
}

// TestUIServiceWorker: /absensi/sw.js memuat versi yang sama dengan index dan
// daftar berkas yang semuanya tersaji 200, sehingga pemasangan worker di
// peramban tidak gagal karena berkas hilang (BL-53).
func TestUIServiceWorker(t *testing.T) {
	h := newTestRouter(nil)
	m := buildMetaRe.FindStringSubmatch(do(t, h, http.MethodGet, "/absensi/").Body.String())
	if m == nil {
		t.Fatal("meta absensi-build tidak ditemukan")
	}
	ver := m[1]

	rec := do(t, h, http.MethodGet, "/absensi/sw.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("sw.js = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("sw.js Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("sw.js Cache-Control = %q, mau no-cache", cc)
	}
	body := rec.Body.String()
	b := parseSWBundle(t, body)
	if b.Build != ver {
		t.Fatalf("versi worker %q != versi index %q", b.Build, ver)
	}
	// Selain baris BUNDLE, isi worker sama dengan berkas sumber.
	src, err := fs.ReadFile(web.Static(), "sw.js")
	if err != nil {
		t.Fatal(err)
	}
	if swBundleLineRe.ReplaceAllString(body, "") != swBundleLineRe.ReplaceAllString(string(src), "") {
		t.Error("sw.js tersaji berbeda dari sumber di luar baris BUNDLE")
	}

	if want := []string{"app.css", "js/app.js", "js/core.js"}; !reflect.DeepEqual(b.App, want) {
		t.Errorf("app = %v, mau %v", b.App, want)
	}
	wantStable := []string{
		"icons/apple-touch-icon.png", "icons/icon-192.png", "icons/icon-512.png", "icons/icon-maskable-512.png",
		"manifest.webmanifest",
	}
	if !reflect.DeepEqual(b.Stable, wantStable) {
		t.Errorf("stable = %v, mau %v", b.Stable, wantStable)
	}
	wantImmutable := []string{
		"fonts/atkinson-hyperlegible-next-latin-400-normal.woff2",
		"fonts/atkinson-hyperlegible-next-latin-700-normal.woff2",
		"vendor/barcode-detector-3.2.2/ponyfill.js",
		"vendor/zxing-wasm-3.1.3/zxing_reader.wasm",
	}
	if !reflect.DeepEqual(b.Immutable, wantImmutable) {
		t.Errorf("immutable = %v, mau %v", b.Immutable, wantImmutable)
	}

	// Semua URL yang disimpan worker saat dipasang tersaji 200 tanpa pengalihan.
	urls := map[string]string{"/absensi/": "no-cache"}
	for _, p := range b.App {
		urls["/absensi/v/"+ver+"/"+p] = cacheImmutable
	}
	for _, p := range b.Stable {
		urls["/absensi/"+p] = "no-cache"
	}
	for _, p := range b.Immutable {
		urls["/absensi/"+p] = cacheImmutable
	}
	for u, cc := range urls {
		rec := do(t, h, http.MethodGet, u)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != cc {
			t.Errorf("%s = %d %q, mau 200 %q", u, rec.Code, rec.Header().Get("Cache-Control"), cc)
		}
	}

	// Berkas ber-URL tetap tidak tersedia di URL berversi (scope worker dan
	// identitas manifest bergantung pada alamatnya).
	for _, p := range []string{"sw.js", "manifest.webmanifest", "icons/icon-192.png"} {
		if rec := do(t, h, http.MethodGet, "/absensi/v/"+ver+"/"+p); rec.Code != http.StatusNotFound {
			t.Errorf("/absensi/v/<versi>/%s = %d, mau 404", p, rec.Code)
		}
	}
}

// TestUIManifest: manifest standalone ber-scope /absensi/ dengan ikon PNG
// yang ukurannya sesuai deklarasi, dan index merujuknya dari alamat tetap.
func TestUIManifest(t *testing.T) {
	h := newTestRouter(nil)
	rec := do(t, h, http.MethodGet, "/absensi/manifest.webmanifest")
	if rec.Code != http.StatusOK {
		t.Fatalf("manifest = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/manifest+json" {
		t.Errorf("manifest Content-Type = %q", ct)
	}
	var m struct {
		ID, Name, Scope, Display string
		ShortName                string `json:"short_name"`
		StartURL                 string `json:"start_url"`
		BackgroundColor          string `json:"background_color"`
		ThemeColor               string `json:"theme_color"`
		Icons                    []struct{ Src, Sizes, Type, Purpose string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("manifest bukan JSON: %v", err)
	}
	if m.ID != "/absensi/" || m.StartURL != "/absensi/" || m.Scope != "/absensi/" || m.Display != "standalone" {
		t.Errorf("manifest = %+v", m)
	}
	if m.Name == "" || m.ShortName == "" || len([]rune(m.ShortName)) > 12 || m.ThemeColor != "#0B1416" || m.BackgroundColor != "#0B1416" {
		t.Errorf("nama/warna manifest = %q %q %q %q", m.Name, m.ShortName, m.ThemeColor, m.BackgroundColor)
	}
	seen := map[string]bool{}
	for _, ic := range m.Icons {
		seen[ic.Purpose+" "+ic.Sizes] = true
		checkPNG(t, h, ic.Src, ic.Sizes)
	}
	for _, want := range []string{"any 192x192", "any 512x512", "maskable 512x512"} {
		if !seen[want] {
			t.Errorf("manifest tanpa ikon %s", want)
		}
	}

	page := do(t, h, http.MethodGet, "/absensi/").Body.String()
	for _, want := range []string{
		`<link rel="manifest" href="/absensi/manifest.webmanifest">`,
		`<link rel="apple-touch-icon" href="/absensi/icons/apple-touch-icon.png">`,
		`<link rel="icon" type="image/png" sizes="192x192" href="/absensi/icons/icon-192.png">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("index tanpa %s", want)
		}
	}
	checkPNG(t, h, "/absensi/icons/apple-touch-icon.png", "180x180")
}

func checkPNG(t *testing.T, h http.Handler, src, sizes string) {
	t.Helper()
	rec := do(t, h, http.MethodGet, src)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Errorf("%s = %d %q", src, rec.Code, rec.Header().Get("Content-Type"))
		return
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Errorf("%s bukan PNG: %v", src, err)
		return
	}
	if got := fmt.Sprintf("%dx%d", cfg.Width, cfg.Height); got != sizes {
		t.Errorf("%s berukuran %s, mau %s", src, got, sizes)
	}
}

// TestUIBundleServiceWorker: sw.js, manifest, dan ikon ikut menentukan versi
// tetapi tidak berversi; baris BUNDLE wajib tepat satu.
func TestUIBundleServiceWorker(t *testing.T) {
	base := func() fstest.MapFS {
		return fstest.MapFS{
			"index.html":             {Data: []byte(`<head>` + uiBuildMeta + `<link rel="manifest" href="/absensi/manifest.webmanifest"><link rel="stylesheet" href="/absensi/app.css"></head>`)},
			"app.css":                {Data: []byte("body{}")},
			"js/app.js":              {Data: []byte("import './core.js';")},
			"js/core.js":             {Data: []byte("export const a = 1;")},
			"sw.js":                  {Data: []byte("'use strict';\nconst BUNDLE = { build: 'dev', app: [], stable: [], immutable: [] };\nconst X = 1;\n")},
			"manifest.webmanifest":   {Data: []byte(`{"start_url":"/absensi/"}`)},
			"icons/i.png":            {Data: []byte("png")},
			"vendor/lib-1.0/x.js":    {Data: []byte("var x;")},
			"vendor/lib-1.0/LICENSE": {Data: []byte("MIT")},
			"fonts/f.woff2":          {Data: []byte("font")},
			"fonts/OFL.txt":          {Data: []byte("OFL")},
		}
	}
	a, err := newUIBundle(base())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"sw.js", "manifest.webmanifest", "icons/i.png", "index.html"} {
		if a.assets[p] {
			t.Errorf("%s tidak boleh berversi", p)
		}
	}
	if !strings.Contains(string(a.index), `href="/absensi/manifest.webmanifest"`) {
		t.Error("URL manifest tidak boleh ditulis ulang")
	}
	b := parseSWBundle(t, string(a.sw))
	want := swBundle{
		Build:     a.version,
		App:       []string{"app.css", "js/app.js", "js/core.js"},
		Stable:    []string{"icons/i.png", "manifest.webmanifest"},
		Immutable: []string{"fonts/f.woff2", "vendor/lib-1.0/x.js"},
	}
	if !reflect.DeepEqual(b, want) {
		t.Fatalf("BUNDLE = %+v, mau %+v", b, want)
	}
	if !strings.HasSuffix(string(a.sw), "\nconst X = 1;\n") {
		t.Errorf("baris lain sw.js berubah: %q", a.sw)
	}

	for name, data := range map[string]string{
		"sw.js":                "'use strict';\nconst BUNDLE = { build: 'dev', app: [], stable: [], immutable: [] };\nconst X = 2;\n",
		"manifest.webmanifest": `{"start_url":"/absensi/","display":"standalone"}`,
		"icons/i.png":          "png2",
	} {
		changed := base()
		changed[name] = &fstest.MapFile{Data: []byte(data)}
		if c, err := newUIBundle(changed); err != nil || c.version == a.version {
			t.Errorf("ubah %s harus mengganti versi (err %v)", name, err)
		}
	}

	for _, src := range []string{"const X = 1;\n", "const BUNDLE = {};\nconst BUNDLE = {};\n"} {
		broken := base()
		broken["sw.js"] = &fstest.MapFile{Data: []byte(src)}
		if _, err := newUIBundle(broken); err == nil {
			t.Errorf("sw.js %q harus galat", src)
		}
	}

	// Tanpa sw.js: rute worker 404, UI lain tetap jalan.
	noSW := base()
	delete(noSW, "sw.js")
	h := NewRouter(Deps{Static: noSW})
	if rec := do(t, h, http.MethodGet, "/absensi/sw.js"); rec.Code != http.StatusNotFound {
		t.Errorf("tanpa sw.js = %d, mau 404", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, "/absensi/"); rec.Code != http.StatusOK {
		t.Errorf("index tanpa sw.js = %d", rec.Code)
	}
}

// TestUIVersionedAssets: index.html (no-cache) menunjuk aset berversi yang
// disajikan immutable, termasuk core.js yang diimpor relatif oleh app.js (BL-33).
func TestUIVersionedAssets(t *testing.T) {
	h := newTestRouter(nil)
	rec := do(t, h, http.MethodGet, "/absensi/")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("index = %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	page := rec.Body.String()
	m := buildMetaRe.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("meta absensi-build tidak berisi versi 16 hex")
	}
	ver := m[1]
	for _, want := range []string{
		`href="/absensi/v/` + ver + `/app.css"`,
		`src="/absensi/v/` + ver + `/js/app.js"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("index tanpa %s", want)
		}
	}
	for _, stale := range []string{`"/absensi/app.css"`, `"/absensi/js/app.js"`, `"/absensi/js/core.js"`} {
		if strings.Contains(page, stale) {
			t.Errorf("index masih memuat URL tanpa versi %s", stale)
		}
	}
	if pasang := do(t, h, http.MethodGet, "/absensi/pasang"); pasang.Body.String() != page {
		t.Error("/absensi/pasang harus menyajikan index.html berversi yang sama")
	}

	for name, ctype := range map[string]string{
		"js/app.js":  "text/javascript",
		"js/core.js": "text/javascript",
		"app.css":    "text/css",
	} {
		rec := do(t, h, http.MethodGet, "/absensi/v/"+ver+"/"+name)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s = %d", name, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != cacheImmutable {
			t.Errorf("%s Cache-Control = %q", name, got)
		}
		if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, ctype) {
			t.Errorf("%s Content-Type = %q", name, got)
		}
		want, err := fs.ReadFile(web.Static(), name)
		if err != nil {
			t.Fatal(err)
		}
		if rec.Body.String() != string(want) {
			t.Errorf("%s: isi berbeda dari berkas tersemat", name)
		}
	}

	// Versi lain (index.html lama saat deploy) dialihkan ke versi berjalan, tanpa cache.
	rec = do(t, h, http.MethodGet, "/absensi/v/0000000000000000/js/app.js")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/absensi/v/"+ver+"/js/app.js" ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("versi lama = %d %q %q", rec.Code, rec.Header().Get("Location"), rec.Header().Get("Cache-Control"))
	}

	// Hanya aset aplikasi yang tersedia berversi; index, vendor, direktori, dan
	// path dengan .. ditolak.
	for _, p := range []string{
		"/absensi/v/" + ver + "/index.html",
		"/absensi/v/" + ver + "/vendor/zxing-wasm-3.1.3/zxing_reader.wasm",
		"/absensi/v/" + ver + "/fonts/OFL.txt",
		"/absensi/v/" + ver + "/js/",
		"/absensi/v/" + ver + "/js/../js/app.js",
		"/absensi/v/" + ver + "/tidak-ada.js",
		"/absensi/v/0000000000000000/tidak-ada.js",
	} {
		if rec := do(t, h, http.MethodGet, p); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, mau 404", p, rec.Code)
		}
	}

	// Kompatibilitas: URL tanpa versi tetap tersaji no-cache (halaman lama
	// yang masih terbuka), vendor dan font tetap immutable.
	for path, cc := range map[string]string{
		"/absensi/js/app.js":  "no-cache",
		"/absensi/js/core.js": "no-cache",
		"/absensi/app.css":    "no-cache",
		"/absensi/vendor/zxing-wasm-3.1.3/zxing_reader.wasm":               cacheImmutable,
		"/absensi/fonts/atkinson-hyperlegible-next-latin-400-normal.woff2": cacheImmutable,
	} {
		rec := do(t, h, http.MethodGet, path)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != cc {
			t.Errorf("%s = %d %q, mau 200 %q", path, rec.Code, rec.Header().Get("Cache-Control"), cc)
		}
	}
}

func TestUIBundleVersion(t *testing.T) {
	base := func() fstest.MapFS {
		return fstest.MapFS{
			"index.html": {Data: []byte(`<head>` + uiBuildMeta +
				`<link rel="stylesheet" href="/absensi/app.css"><script src="/absensi/js/app.js" type="module"></script>` +
				`<script src="/absensi/vendor/lib-1.0/x.js" defer></script></head>`)},
			"app.css":             {Data: []byte("body{}")},
			"js/app.js":           {Data: []byte("import './core.js';")},
			"js/core.js":          {Data: []byte("export const a = 1;")},
			"vendor/lib-1.0/x.js": {Data: []byte("var x;")},
			"fonts/f.woff2":       {Data: []byte("font")},
		}
	}
	a, err := newUIBundle(base())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := newUIBundle(base())
	if len(a.version) != 16 || a.version != b.version {
		t.Fatalf("versi tidak deterministik: %q %q", a.version, b.version)
	}
	for _, p := range []string{"app.css", "js/app.js", "js/core.js"} {
		if !a.assets[p] {
			t.Errorf("%s bukan aset berversi", p)
		}
	}
	for _, p := range []string{"index.html", "vendor/lib-1.0/x.js", "fonts/f.woff2"} {
		if a.assets[p] {
			t.Errorf("%s tidak boleh disajikan berversi", p)
		}
	}
	page := string(a.index)
	for _, want := range []string{
		`<meta name="absensi-build" content="` + a.version + `">`,
		`href="/absensi/v/` + a.version + `/app.css"`,
		`src="/absensi/v/` + a.version + `/js/app.js"`,
		`src="/absensi/vendor/lib-1.0/x.js"`, // vendor sudah berversi sendiri
	} {
		if !strings.Contains(page, want) {
			t.Errorf("index tanpa %s: %s", want, page)
		}
	}

	// Perubahan isi aset aplikasi (termasuk core.js saja) mengganti versi.
	changed := base()
	changed["js/core.js"] = &fstest.MapFile{Data: []byte("export const a = 2;")}
	if c, _ := newUIBundle(changed); c.version == a.version {
		t.Fatal("ubah core.js tidak mengganti versi")
	}
	// Vendor dan font tidak memengaruhi versi.
	vendor := base()
	vendor["vendor/lib-1.0/x.js"] = &fstest.MapFile{Data: []byte("var y;")}
	vendor["fonts/f.woff2"] = &fstest.MapFile{Data: []byte("font2")}
	if c, _ := newUIBundle(vendor); c.version != a.version {
		t.Fatal("vendor/font tidak boleh mengganti versi")
	}

	if _, err := newUIBundle(fstest.MapFS{"app.css": {Data: []byte("x")}}); err == nil {
		t.Fatal("tanpa index.html harus galat")
	}
}
