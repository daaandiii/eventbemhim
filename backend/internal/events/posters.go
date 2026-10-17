package events

// Poster event (BL-51): unggah, hapus, dan sajikan poster yang sudah dienkode ulang
// paket events/poster. Berkas disimpan di tabel event_posters (bytea, satu baris per
// event) dengan id baru setiap unggah, sehingga isi URL publik /posters/{id} tidak
// pernah berubah dan boleh di-cache lama (immutable). Poster event yang belum terbit
// hanya bisa diambil panitia lewat rute panel (Bearer).

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/events/poster"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// publicVisibleSQL: event terlihat publik (bukan draft, dan bukan draft yang
// dibatalkan sebelum pernah terbit). Dipakai detail publik, OG, dan poster publik.
const publicVisibleSQL = `e.status <> 'draft' AND (e.status <> 'cancelled' OR e.published_at IS NOT NULL)`

const (
	// posterCacheImmutable: isi /posters/{id} tidak pernah berubah (id baru setiap unggah).
	posterCacheImmutable = "public, max-age=31536000, immutable"
	// posterWait: batas tunggu antrean pemrosesan poster (satu per proses).
	posterWait = 20 * time.Second
	// multipartSlack: ruang untuk header multipart di atas poster.MaxBytes.
	multipartSlack    = 64 << 10
	eventLockedDetail = "Event yang sudah ditutup atau dibatalkan tidak dapat diubah."
)

// Poster (skema EventPoster). URL relatif; og_url adalah rendisi JPEG pratinjau
// tautan (maks 1200 px).
type Poster struct {
	ID          string    `json:"id"`
	URL         string    `json:"url"`
	OGURL       string    `json:"og_url"`
	ContentType string    `json:"content_type"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	SizeBytes   int       `json:"size_bytes"`
	UpdatedAt   time.Time `json:"updated_at"`

	ogWidth, ogHeight int // dimensi og:image (halaman OG)
}

func posterURL(id string) string { return httpx.Prefix + "/posters/" + id }

func newPoster(id, contentType string, w, h, size, ogW, ogH int, at time.Time) *Poster {
	return &Poster{ID: id, URL: posterURL(id), OGURL: posterURL(id) + "/og", ContentType: contentType,
		Width: w, Height: h, SizeBytes: size, UpdatedAt: at.UTC(), ogWidth: ogW, ogHeight: ogH}
}

// posterColumns dibaca selectSQL lewat LEFT JOIN event_posters ep (tanpa bytea).
const posterColumns = `ep.id::text, ep.content_type, ep.width, ep.height, ep.size_bytes, ep.og_width, ep.og_height, ep.created_at`

// posterScan menampung kolom poster yang nullable (event tanpa poster).
type posterScan struct {
	id, contentType      *string
	w, h, size, ogW, ogH *int
	at                   *time.Time
}

func (s *posterScan) dest() []any {
	return []any{&s.id, &s.contentType, &s.w, &s.h, &s.size, &s.ogW, &s.ogH, &s.at}
}

func (s *posterScan) poster() *Poster {
	if s.id == nil || s.contentType == nil || s.w == nil || s.h == nil || s.size == nil || s.ogW == nil ||
		s.ogH == nil || s.at == nil {
		return nil
	}
	return newPoster(*s.id, *s.contentType, *s.w, *s.h, *s.size, *s.ogW, *s.ogH, *s.at)
}

// posterLocked: poster event yang sudah ditutup/dibatalkan tidak bisa diganti
// (menghapus tetap boleh, misalnya untuk menurunkan poster yang keliru).
func posterLocked(status string) bool { return status == "closed" || status == "cancelled" }

// writeImage menyajikan gambar dengan validator dan header keamanan. Range dan
// If-None-Match ditangani http.ServeContent.
func writeImage(w http.ResponseWriter, r *http.Request, data []byte, contentType, etag, cache string, mod time.Time) {
	hd := w.Header()
	hd.Set("Content-Type", contentType)
	hd.Set("Cache-Control", cache)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("ETag", etag)
	http.ServeContent(w, r, "", mod, bytes.NewReader(data))
}

// publicPoster: GET /posters/{posterId} dan /posters/{posterId}/og. Hanya poster
// event yang terlihat publik; selain itu 404 (tidak di-cache).
func (h *handler) publicPoster(og bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "posterId"))
		if err != nil {
			httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Poster tidak ditemukan.")
			return
		}
		cols, suffix := "p.data, p.content_type", ""
		if og {
			cols, suffix = "p.og_data, 'image/jpeg'", "-og"
		}
		var (
			data       []byte
			ctype, sum string
			at         time.Time
		)
		err = h.d.DB.Pool.QueryRow(r.Context(), `SELECT `+cols+`, p.sha256, p.created_at
			FROM event_posters p JOIN events e ON e.id = p.event_id
			WHERE p.id = $1::uuid AND `+publicVisibleSQL, id.String()).Scan(&data, &ctype, &sum, &at)
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Poster tidak ditemukan.")
			return
		}
		if err != nil {
			h.internalError(w, r, "poster publik", err)
			return
		}
		writeImage(w, r, data, ctype, `"`+sum+suffix+`"`, posterCacheImmutable, at)
	}
}

// panelPoster: GET /orgs/{orgID}/events/{eventId}/poster (pratinjau panel untuk
// event status apa pun; tidak di-cache).
func (h *handler) panelPoster(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgIDFrom(r)
	eventID, err := uuid.Parse(chi.URLParam(r, "eventId"))
	if !ok || err != nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Poster tidak ditemukan.")
		return
	}
	var (
		data       []byte
		ctype, sum string
		at         time.Time
	)
	err = h.d.DB.Pool.QueryRow(r.Context(), `SELECT p.data, p.content_type, p.sha256, p.created_at
		FROM event_posters p WHERE p.event_id = $1::uuid AND p.org_id = $2::uuid`, eventID.String(), orgID.String()).
		Scan(&data, &ctype, &sum, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Poster tidak ditemukan.")
		return
	}
	if err != nil {
		h.internalError(w, r, "poster panel", err)
		return
	}
	writeImage(w, r, data, ctype, `"`+sum+`"`, "private, no-store", at)
}

// bodyProblem adalah penolakan body unggahan.
type bodyProblem struct {
	status       int
	code, detail string
}

var (
	errPosterTooBig   = &bodyProblem{http.StatusRequestEntityTooLarge, "POSTER_TOO_LARGE", "Ukuran poster maksimal 2 MB."}
	errPosterRequired = &bodyProblem{http.StatusUnprocessableEntity, "POSTER_REQUIRED", "Pilih berkas poster terlebih dahulu."}
	errPosterBody     = &bodyProblem{http.StatusBadRequest, "INVALID_BODY", "Berkas poster tidak terbaca. Silakan unggah ulang."}
)

// readPosterBody membaca berkas poster dari body mentah (image/jpeg, image/png,
// application/octet-stream, atau tanpa Content-Type) atau multipart/form-data
// (bagian "file" atau "poster"). Jenis berkas sebenarnya ditentukan dari magic
// bytes oleh paket poster, bukan dari Content-Type.
func readPosterBody(w http.ResponseWriter, r *http.Request) ([]byte, *bodyProblem) {
	if r.ContentLength > poster.MaxBytes+multipartSlack {
		return nil, errPosterTooBig
	}
	mt, params := "", map[string]string(nil)
	if ct := r.Header.Get("Content-Type"); ct != "" {
		var err error
		if mt, params, err = mime.ParseMediaType(ct); err != nil {
			mt = "invalid"
		}
	}
	body := http.MaxBytesReader(w, r.Body, poster.MaxBytes+multipartSlack)
	var src io.Reader = body
	switch mt {
	case "", "application/octet-stream", "image/jpeg", "image/png", "image/webp", "image/heic", "image/heif", "image/avif":
	case "multipart/form-data":
		mr := multipart.NewReader(body, params["boundary"])
		part, p := filePart(mr)
		if p != nil {
			return nil, p
		}
		defer part.Close()
		src = part
	default:
		return nil, &bodyProblem{http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Kirim berkas poster JPEG atau PNG."}
	}
	data, err := io.ReadAll(io.LimitReader(src, poster.MaxBytes+1))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return nil, errPosterTooBig
		}
		return nil, errPosterBody
	}
	switch {
	case len(data) > poster.MaxBytes:
		return nil, errPosterTooBig
	case len(data) == 0:
		return nil, errPosterRequired
	}
	return data, nil
}

// filePart mencari bagian berkas pertama bernama "file" atau "poster".
func filePart(mr *multipart.Reader) (*multipart.Part, *bodyProblem) {
	for i := 0; i < 8; i++ {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var mbe *http.MaxBytesError
			if errors.As(err, &mbe) {
				return nil, errPosterTooBig
			}
			return nil, errPosterBody
		}
		if name := part.FormName(); name == "file" || name == "poster" {
			return part, nil
		}
		_ = part.Close()
	}
	return nil, errPosterRequired
}

// writePosterErr memetakan penolakan paket poster ke problem details.
func (h *handler) writePosterErr(w http.ResponseWriter, r *http.Request, err error) {
	var pe *poster.Error
	if !errors.As(err, &pe) {
		h.internalError(w, r, "proses poster", err)
		return
	}
	status, code := http.StatusUnprocessableEntity, "INVALID_POSTER"
	switch pe.Kind {
	case poster.KindTooBig:
		status, code = http.StatusRequestEntityTooLarge, "POSTER_TOO_LARGE"
	case poster.KindFormat:
		status, code = http.StatusUnsupportedMediaType, "UNSUPPORTED_POSTER_FORMAT"
	case poster.KindTooSmall:
		code = "POSTER_TOO_SMALL"
	case poster.KindTooLarge:
		code = "POSTER_DIMENSIONS_TOO_LARGE"
	case poster.KindAspect:
		code = "POSTER_ASPECT_RATIO"
	case poster.KindBusy:
		status, code = http.StatusServiceUnavailable, "POSTER_BUSY"
	}
	httpx.Problem(w, r, status, code, pe.Detail)
}

var errPosterEventNotFound = errors.New("events: event poster tidak ditemukan")

// lockPosterEvent mengunci baris event (FOR NO KEY UPDATE: tidak menghalangi FK
// pendaftaran) dan mengembalikan statusnya; event org lain = errPosterEventNotFound.
func lockPosterEvent(ctx context.Context, tx *db.Tx, orgID, eventID uuid.UUID) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM events WHERE id = $1::uuid AND org_id = $2::uuid FOR NO KEY UPDATE`,
		eventID.String(), orgID.String()).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errPosterEventNotFound
	}
	return status, err
}

// posterUploadLimit membatasi unggahan per pengguna: pemrosesan gambar mahal.
func posterUploadLimit(next http.HandlerFunc) http.HandlerFunc {
	return httprate.Limit(20, 10*time.Minute,
		httprate.WithKeyFuncs(func(r *http.Request) (string, error) {
			if p, ok := authn.PrincipalFrom(r.Context()); ok && p != nil {
				return "u:" + p.UserID.String(), nil
			}
			return "ip:" + reqctx.ClientIP(r.Context()), nil
		}),
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			httpx.Problem(w, r, http.StatusTooManyRequests, "RATE_LIMITED",
				"Terlalu banyak unggahan poster. Silakan coba lagi beberapa menit lagi.")
		}))(next).ServeHTTP
}

// uploadPoster: PUT /orgs/{orgID}/events/{eventId}/poster. Poster lama (bila ada)
// diganti dalam satu tx; diaudit event.poster_updated (tanpa isi berkas).
func (h *handler) uploadPoster(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgIDFrom(r)
	eventID, err := uuid.Parse(chi.URLParam(r, "eventId"))
	if !ok || err != nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	p, actorType := h.principal(r)
	if p == nil {
		httpx.Problem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Silakan masuk terlebih dahulu.")
		return
	}
	// Cek murah lebih dulu: gambar tidak diproses untuk event yang tidak ada,
	// milik org lain, atau sudah terkunci. Status dicek ulang di tx.
	var status string
	err = h.d.DB.Pool.QueryRow(r.Context(), `SELECT status FROM events WHERE id = $1::uuid AND org_id = $2::uuid`,
		eventID.String(), orgID.String()).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	if err != nil {
		h.internalError(w, r, "poster cek event", err)
		return
	}
	if posterLocked(status) {
		httpx.Problem(w, r, http.StatusConflict, "EVENT_LOCKED", eventLockedDetail)
		return
	}
	data, bp := readPosterBody(w, r)
	if bp != nil {
		httpx.Problem(w, r, bp.status, bp.code, bp.detail)
		return
	}
	pctx, cancel := context.WithTimeout(r.Context(), posterWait)
	res, err := poster.Process(pctx, data)
	cancel()
	if err != nil {
		h.writePosterErr(w, r, err)
		return
	}
	posterID := uuid.NewV7()
	var createdAt time.Time
	err = h.d.DB.InTx(r.Context(), func(tx *db.Tx) error {
		ctx := r.Context()
		st, err := lockPosterEvent(ctx, tx, orgID, eventID)
		if err != nil {
			return err
		}
		if posterLocked(st) {
			return &conflictError{"EVENT_LOCKED", eventLockedDetail}
		}
		tag, err := tx.Exec(ctx, `DELETE FROM event_posters WHERE event_id = $1::uuid`, eventID.String())
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO event_posters (id, event_id, org_id, content_type, width, height,
			size_bytes, sha256, data, og_width, og_height, og_data, created_by)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::uuid) RETURNING created_at`,
			posterID.String(), eventID.String(), orgID.String(), res.ContentType, res.Width, res.Height, len(res.Data),
			res.SHA256, res.Data, res.OGWidth, res.OGHeight, res.OGData, p.UserID.String()).Scan(&createdAt); err != nil {
			return err
		}
		oid := orgID
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "panel",
			Action: "event.poster_updated", EntityType: "event", EntityID: eventID.String(), OrgID: &oid, EventID: &eventID,
			Details: map[string]any{"poster_id": posterID.String(), "content_type": res.ContentType, "width": res.Width,
				"height": res.Height, "size_bytes": len(res.Data), "replaced": tag.RowsAffected() > 0}})
		return nil
	})
	var ce *conflictError
	switch {
	case errors.Is(err, errPosterEventNotFound):
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	case errors.As(err, &ce):
		httpx.Problem(w, r, http.StatusConflict, ce.code, ce.detail)
		return
	case err != nil:
		h.internalError(w, r, "simpan poster", err)
		return
	}
	httpx.JSON(w, http.StatusOK, newPoster(posterID.String(), res.ContentType, res.Width, res.Height, len(res.Data),
		res.OGWidth, res.OGHeight, createdAt))
}

// deletePoster: DELETE /orgs/{orgID}/events/{eventId}/poster. Idempoten (204);
// boleh untuk status apa pun agar poster keliru bisa diturunkan. Diaudit
// event.poster_removed bila memang ada yang dihapus.
func (h *handler) deletePoster(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgIDFrom(r)
	eventID, err := uuid.Parse(chi.URLParam(r, "eventId"))
	if !ok || err != nil {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	}
	p, actorType := h.principal(r)
	if p == nil {
		httpx.Problem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Silakan masuk terlebih dahulu.")
		return
	}
	err = h.d.DB.InTx(r.Context(), func(tx *db.Tx) error {
		ctx := r.Context()
		st, err := lockPosterEvent(ctx, tx, orgID, eventID)
		if err != nil {
			return err
		}
		var removed string
		err = tx.QueryRow(ctx, `DELETE FROM event_posters WHERE event_id = $1::uuid RETURNING id::text`, eventID.String()).
			Scan(&removed)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		oid := orgID
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "panel",
			Action: "event.poster_removed", EntityType: "event", EntityID: eventID.String(), OrgID: &oid, EventID: &eventID,
			Details: map[string]any{"poster_id": removed, "status": st}})
		return nil
	})
	switch {
	case errors.Is(err, errPosterEventNotFound):
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
		return
	case err != nil:
		h.internalError(w, r, "hapus poster", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
