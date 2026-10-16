package httpapi

import "testing"

func TestStaticCacheControl(t *testing.T) {
	for path, want := range map[string]string{
		"/absensi/vendor/zxing-wasm-3.1.3/zxing_reader.wasm":               "public, max-age=31536000, immutable",
		"/absensi/fonts/atkinson-hyperlegible-next-latin-400-normal.woff2": "public, max-age=31536000, immutable",
		"/absensi/app.css":    "no-cache",
		"/absensi/js/app.js":  "no-cache",
		"/absensi/vendorx.js": "no-cache",
	} {
		if got := staticCacheControl(path); got != want {
			t.Errorf("%s: %q, mau %q", path, got, want)
		}
	}
}
