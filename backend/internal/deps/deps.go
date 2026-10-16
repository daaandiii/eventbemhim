// Package deps menyatukan dependensi bersama yang diteruskan ke Register
// tiap paket domain dan ke job worker.
package deps

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/absensiclient"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Clock sumber waktu (bisa dipalsukan di tes).
type Clock interface {
	Now() time.Time
}

// SystemClock memakai time.Now.
type SystemClock struct{}

// Now mengembalikan waktu sekarang.
func (SystemClock) Now() time.Time { return time.Now() }

// Deps adalah dependensi bersama.
type Deps struct {
	Cfg     platform.Config
	Log     *slog.Logger
	DB      *db.DB
	JWT     *authn.Issuer // nil di worker
	Clock   Clock
	HTTP    *http.Client
	Absensi *absensiclient.Client // nil bila ABSENSI_BASE_URL/ABSENSI_API_KEY belum diisi
}

// AbsensiFromEnv membuat klien Absensi dari ABSENSI_BASE_URL dan
// ABSENSI_API_KEY; X-Request-ID dan X-Correlation-ID diteruskan dari context.
// Mengembalikan nil bila salah satu variabel kosong (dilaporkan "config check").
func AbsensiFromEnv(get platform.Getenv, hc *http.Client) (*absensiclient.Client, error) {
	base, key := strings.TrimSpace(get("ABSENSI_BASE_URL")), strings.TrimSpace(get("ABSENSI_API_KEY"))
	if base == "" || key == "" {
		return nil, nil
	}
	return absensiclient.New(base, key,
		absensiclient.WithHTTPClient(hc),
		absensiclient.WithHeaderFunc(func(ctx context.Context, h http.Header) {
			if id := reqctx.RequestID(ctx); id != "" {
				h.Set(platform.HeaderRequestID, id)
			}
			if id := reqctx.CorrelationID(ctx); id != "" {
				h.Set(platform.HeaderCorrelationID, id)
			}
		}))
}
