package events

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/events/poster"
)

func multipartBody(t *testing.T, fields map[string]string, fileField string, file []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if fileField != "" {
		fw, err := mw.CreateFormFile(fileField, "poster.jpg")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write(file)
	}
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

func TestReadPosterBody(t *testing.T) {
	img := []byte("\xFF\xD8\xFFisi-gambar")
	big := bytes.Repeat([]byte{1}, poster.MaxBytes+1)
	mp, mpType := multipartBody(t, map[string]string{"keterangan": "x"}, "poster", img)
	mpNoFile, mpNoFileType := multipartBody(t, map[string]string{"keterangan": "x"}, "", nil)
	mpBig, mpBigType := multipartBody(t, nil, "file", big)
	cases := []struct {
		name   string
		body   io.Reader
		ctype  string
		status int
		code   string
	}{
		{"mentah jpeg", bytes.NewReader(img), "image/jpeg", 0, ""},
		{"tanpa content-type", bytes.NewReader(img), "", 0, ""},
		{"octet-stream", bytes.NewReader(img), "application/octet-stream", 0, ""},
		{"webp dideklarasikan", bytes.NewReader(img), "image/webp", 0, ""},
		{"multipart bagian poster", mp, mpType, 0, ""},
		{"json", strings.NewReader(`{}`), "application/json", 415, "UNSUPPORTED_MEDIA_TYPE"},
		{"content-type rusak", bytes.NewReader(img), "image/;;", 415, "UNSUPPORTED_MEDIA_TYPE"},
		{"kosong", bytes.NewReader(nil), "image/png", 422, "POSTER_REQUIRED"},
		{"mentah terlalu besar (Content-Length)", bytes.NewReader(append(big, make([]byte, 70<<10)...)), "image/jpeg", 413, "POSTER_TOO_LARGE"},
		{"mentah terlalu besar (stream)", io.MultiReader(bytes.NewReader(big)), "image/jpeg", 413, "POSTER_TOO_LARGE"},
		{"multipart tanpa berkas", mpNoFile, mpNoFileType, 422, "POSTER_REQUIRED"},
		{"multipart terlalu besar", mpBig, mpBigType, 413, "POSTER_TOO_LARGE"},
		{"multipart tanpa bagian", strings.NewReader("bukan multipart"), "multipart/form-data; boundary=xyz", 422, "POSTER_REQUIRED"},
		{"multipart rusak", strings.NewReader("--xyz\r\nheader rusak tanpa titik dua\r\n\r\nisi\r\n--xyz--\r\n"),
			"multipart/form-data; boundary=xyz", 400, "INVALID_BODY"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, "/api/v1/orgs/x/events/y/poster", tc.body)
			if tc.ctype != "" {
				req.Header.Set("Content-Type", tc.ctype)
			}
			data, p := readPosterBody(httptest.NewRecorder(), req)
			if tc.status == 0 {
				if p != nil || !bytes.Equal(data, img) {
					t.Fatalf("readPosterBody = %q, %+v", data, p)
				}
				return
			}
			if p == nil || p.status != tc.status || p.code != tc.code {
				t.Fatalf("readPosterBody = %+v, mau %d %s", p, tc.status, tc.code)
			}
		})
	}
}

func TestWritePosterErr(t *testing.T) {
	h := &handler{}
	cases := map[poster.Kind][2]any{
		poster.KindTooBig:   {413, "POSTER_TOO_LARGE"},
		poster.KindFormat:   {415, "UNSUPPORTED_POSTER_FORMAT"},
		poster.KindTooSmall: {422, "POSTER_TOO_SMALL"},
		poster.KindTooLarge: {422, "POSTER_DIMENSIONS_TOO_LARGE"},
		poster.KindAspect:   {422, "POSTER_ASPECT_RATIO"},
		poster.KindCorrupt:  {422, "INVALID_POSTER"},
		poster.KindBusy:     {503, "POSTER_BUSY"},
	}
	for kind, want := range cases {
		rec := httptest.NewRecorder()
		h.writePosterErr(rec, httptest.NewRequest(http.MethodPut, "/", nil), &poster.Error{Kind: kind, Detail: "Pesan uji."})
		if rec.Code != want[0].(int) || !strings.Contains(rec.Body.String(), `"code":"`+want[1].(string)+`"`) ||
			!strings.Contains(rec.Body.String(), "Pesan uji.") {
			t.Fatalf("jenis %d: %d %s", kind, rec.Code, rec.Body.String())
		}
	}
}

func TestPosterScan(t *testing.T) {
	var s posterScan
	if s.poster() != nil {
		t.Fatal("tanpa poster harus nil")
	}
	p := newPoster("abc", "image/jpeg", 10, 20, 30, 5, 6, ogRow().StartsAt)
	if p.URL != "/api/v1/posters/abc" || p.OGURL != "/api/v1/posters/abc/og" || p.ogWidth != 5 || p.ogHeight != 6 {
		t.Fatalf("newPoster = %+v", p)
	}
}
