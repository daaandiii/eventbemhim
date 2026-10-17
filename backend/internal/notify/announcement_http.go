package notify

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
)

// Rute panel pengumuman panitia (BL-59, OrgMember): pratinjau (jumlah penerima
// dan isi email), kirim, dan daftar riwayat beserta statistik kiriman.

// Kode masalah pengumuman (problem code dan code pratinjau).
const (
	AnnouncementInvalid       = "INVALID_ANNOUNCEMENT"
	AnnouncementEventInactive = "EVENT_NOT_ACTIVE"
	AnnouncementLimitReached  = "ANNOUNCEMENT_LIMIT"
	AnnouncementNoRecipients  = "NO_RECIPIENTS"
	maxAnnouncementItems      = 50
	// previewName adalah nama contoh penerima di pratinjau.
	previewName = "Nama Peserta"
)

// AnnouncementRequest adalah badan POST pratinjau dan kirim pengumuman.
type AnnouncementRequest struct {
	Audience string `json:"audience"` // confirmed | attended | promotion
	Subject  string `json:"subject"`
	Body     string `json:"body"` // teks polos
}

// clean memeriksa dan merapikan permintaan; pesan galat untuk panitia.
func (req AnnouncementRequest) clean() (annContent, string) {
	if !ValidAudience(req.Audience) {
		return annContent{}, "Pilih penerima pengumuman: confirmed (peserta terkonfirmasi), attended (peserta yang hadir), atau promotion (promosi ke pemberi persetujuan informasi event)."
	}
	subject, ok := CleanSubject(req.Subject)
	if !ok {
		return annContent{}, "Subjek harus 3 sampai 120 karakter dalam satu baris, tanpa karakter khusus."
	}
	body, ok := CleanBody(req.Body)
	if !ok {
		return annContent{}, "Isi pengumuman harus 10 sampai 3000 karakter teks biasa."
	}
	return annContent{Audience: req.Audience, Subject: subject, Body: body}, ""
}

// AnnouncementLimits adalah pemakaian batas pengumuman event dalam 24 jam terakhir.
type AnnouncementLimits struct {
	Limit24h          int        `json:"limit_24h"`
	Used24h           int        `json:"used_24h"`
	PromotionLimit24h int        `json:"promotion_limit_24h"`
	PromotionUsed24h  int        `json:"promotion_used_24h"`
	NextAllowedAt     *time.Time `json:"next_allowed_at"` // kapan pengumuman berikutnya boleh bila batas tercapai
}

// annUsage adalah pengumuman event dalam 24 jam terakhir.
type annUsage struct {
	used, promo         int
	oldest, promoOldest *time.Time
}

func loadAnnUsage(ctx context.Context, q querier, eventID string) (annUsage, error) {
	var u annUsage
	err := q.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE audience = 'promotion'), min(created_at),
			min(created_at) FILTER (WHERE audience = 'promotion')
		FROM announcements WHERE event_id = $1::uuid AND created_at > now() - interval '24 hours'`, eventID).Scan(
		&u.used, &u.promo, &u.oldest, &u.promoOldest)
	return u, err
}

func (u annUsage) limits() AnnouncementLimits {
	out := AnnouncementLimits{Limit24h: AnnouncementLimit24h, Used24h: u.used, PromotionLimit24h: PromotionLimit24h,
		PromotionUsed24h: u.promo}
	if u.used >= AnnouncementLimit24h && u.oldest != nil {
		next := u.oldest.Add(24 * time.Hour)
		out.NextAllowedAt = &next
	}
	return out
}

// annProblem adalah alasan pengumuman tidak boleh dikirim.
type annProblem struct {
	status       int
	code, detail string
	next         *time.Time
}

func (p *annProblem) Error() string { return p.code }

// annGate menilai apakah pengumuman boleh dikirim sekarang: status event,
// batas 24 jam, lalu jumlah penerima. nil = boleh.
func annGate(ev *annEvent, audience string, use annUsage, recipients int, now time.Time) *annProblem {
	if ok, reason := eventAllows(ev, audience, now); !ok {
		return &annProblem{status: http.StatusConflict, code: AnnouncementEventInactive, detail: reason}
	}
	if use.used >= AnnouncementLimit24h {
		return &annProblem{status: http.StatusTooManyRequests, code: AnnouncementLimitReached, next: use.limits().NextAllowedAt,
			detail: "Batas 3 pengumuman per event dalam 24 jam sudah tercapai. Gabungkan informasi berikutnya ke pengumuman selanjutnya."}
	}
	if audience == AudiencePromotion && use.promo >= PromotionLimit24h && use.promoOldest != nil {
		next := use.promoOldest.Add(24 * time.Hour)
		return &annProblem{status: http.StatusTooManyRequests, code: AnnouncementLimitReached, next: &next,
			detail: "Promosi untuk event ini hanya boleh dikirim sekali dalam 24 jam."}
	}
	if recipients == 0 {
		return &annProblem{status: http.StatusConflict, code: AnnouncementNoRecipients,
			detail: "Belum ada penerima untuk pengumuman ini (mis. belum ada peserta terkonfirmasi atau yang hadir)."}
	}
	return nil
}

// AnnouncementPreview adalah respons pratinjau: jumlah penerima dan email yang
// akan diterima (nama contoh), plus apakah boleh dikirim sekarang.
type AnnouncementPreview struct {
	Audience       string             `json:"audience"`
	RecipientCount int                `json:"recipient_count"`
	Subject        string             `json:"subject"`
	Text           string             `json:"text"`
	Allowed        bool               `json:"allowed"`
	Code           string             `json:"code,omitempty"`
	Reason         string             `json:"reason,omitempty"`
	NextAllowedAt  *time.Time         `json:"next_allowed_at"`
	Limits         AnnouncementLimits `json:"limits"`
}

// AnnouncementCreated adalah respons 202 kirim pengumuman.
type AnnouncementCreated struct {
	ID             string             `json:"id"`
	Audience       string             `json:"audience"`
	Status         string             `json:"status"` // queued
	RecipientCount int                `json:"recipient_count"`
	CreatedAt      time.Time          `json:"created_at"`
	Limits         AnnouncementLimits `json:"limits"`
}

// AnnouncementDelivery adalah statistik kiriman satu pengumuman dari email_log.
type AnnouncementDelivery struct {
	Sent    int `json:"sent"`
	Pending int `json:"pending"`  // queued, sending, deferred
	Failed  int `json:"failed"`   // gagal sementara (dicoba lagi) atau ditolak server SMTP
	NotSent int `json:"not_sent"` // suppressed (alamat ditolak, domain uji, allowlist, basi, ...)
}

// AnnouncementItem adalah satu pengumuman di riwayat.
type AnnouncementItem struct {
	ID             string               `json:"id"`
	Audience       string               `json:"audience"`
	Subject        string               `json:"subject"`
	Body           string               `json:"body"`
	RecipientCount int                  `json:"recipient_count"`
	CreatedAt      time.Time            `json:"created_at"`
	CreatedByName  *string              `json:"created_by_name"`
	FannedOutAt    *time.Time           `json:"fanned_out_at"`
	Delivery       AnnouncementDelivery `json:"delivery"`
}

// AnnouncementList adalah respons GET riwayat pengumuman event.
type AnnouncementList struct {
	Items  []AnnouncementItem `json:"items"`
	Limits AnnouncementLimits `json:"limits"`
}

func eventPathIDs(r *http.Request) (orgID, eventID string, ok bool) {
	o, err1 := uuid.Parse(chi.URLParam(r, authn.OrgParam))
	e, err2 := uuid.Parse(chi.URLParam(r, "eventId"))
	return o.String(), e.String(), err1 == nil && err2 == nil
}

func eventNotFound(w http.ResponseWriter, r *http.Request) {
	httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Event tidak ditemukan.")
}

// decodeAnnouncement membaca dan memeriksa badan permintaan; false bila respons galat sudah ditulis.
func decodeAnnouncement(w http.ResponseWriter, r *http.Request) (annContent, bool) {
	var req AnnouncementRequest
	if !httpx.DecodeOrProblem(w, r, &req) {
		return annContent{}, false
	}
	a, msg := req.clean()
	if msg != "" {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, AnnouncementInvalid, msg)
		return annContent{}, false
	}
	return a, true
}

// renderPreview merender email pengumuman untuk penerima contoh, sama dengan
// yang dikirim worker (kaki email, kontak panitia, Reply-To).
func (h *handler) renderPreview(ctx context.Context, a annContent, ev *annEvent) (mailer.Rendered, error) {
	s := h.svc
	data := s.announcementData(a, ev, previewName, "", "")
	snd := s.eventFooter(ctx, data, ev.ID, ev.OrgName)
	data["BalasKePanitia"] = snd.replyTo != ""
	return s.Cfg.RenderPreview(annTemplate(a.Audience), data)
}

// previewAnnouncement: POST /orgs/{orgID}/events/{eventId}/announcements/preview.
// Tanpa efek samping dan tanpa audit; masalah status event, batas, atau
// penerima kosong dilaporkan lewat allowed/code/reason (200).
func (h *handler) previewAnnouncement(w http.ResponseWriter, r *http.Request) {
	orgID, eventID, ok := eventPathIDs(r)
	if !ok {
		eventNotFound(w, r)
		return
	}
	a, ok := decodeAnnouncement(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	pool := h.d.DB.Pool
	ev, err := loadAnnEvent(ctx, pool, eventID, orgID)
	if errors.Is(err, errAnnEventNotFound) {
		eventNotFound(w, r)
		return
	}
	if err != nil {
		h.internalError(w, r, "pratinjau pengumuman", err)
		return
	}
	now := h.now()
	use, err := loadAnnUsage(ctx, pool, eventID)
	if err != nil {
		h.internalError(w, r, "batas pengumuman", err)
		return
	}
	n, err := countRecipients(ctx, pool, a.Audience, ev.ID, ev.OrgID)
	if err != nil {
		h.internalError(w, r, "penerima pengumuman", err)
		return
	}
	rendered, err := h.renderPreview(ctx, a, ev)
	if err != nil {
		h.internalError(w, r, "render pengumuman", err)
		return
	}
	out := AnnouncementPreview{Audience: a.Audience, RecipientCount: n, Subject: rendered.Subject, Text: rendered.Text, Allowed: true,
		Limits: use.limits()}
	if p := annGate(ev, a.Audience, use, n, now); p != nil {
		out.Allowed, out.Code, out.Reason, out.NextAllowedAt = false, p.code, p.detail, p.next
	}
	httpx.JSON(w, http.StatusOK, out)
}

// createAnnouncement: POST /orgs/{orgID}/events/{eventId}/announcements. Kunci
// advisory per event menyerialkan permintaan bersamaan agar batas 24 jam tidak
// terlewati; baris pengumuman, outbox notify.announcement, dan audit
// event.announcement_sent (tanpa subjek dan isi) ditulis dalam satu tx.
func (h *handler) createAnnouncement(w http.ResponseWriter, r *http.Request) {
	orgID, eventID, ok := eventPathIDs(r)
	p, okp := authn.PrincipalFrom(r.Context())
	if !ok || !okp {
		eventNotFound(w, r)
		return
	}
	a, ok := decodeAnnouncement(w, r)
	if !ok {
		return
	}
	actorType := "user"
	if p.IsAdmin {
		actorType = "admin"
	}
	ctx := r.Context()
	var out AnnouncementCreated
	err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		raw := tx.Raw()
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "event-announcement:"+eventID); err != nil {
			return err
		}
		ev, err := loadAnnEvent(ctx, raw, eventID, orgID)
		if err != nil {
			return err
		}
		use, err := loadAnnUsage(ctx, raw, eventID)
		if err != nil {
			return err
		}
		now := h.now()
		n, err := countRecipients(ctx, raw, a.Audience, ev.ID, ev.OrgID)
		if err != nil {
			return err
		}
		if prob := annGate(ev, a.Audience, use, n, now); prob != nil {
			return prob
		}
		id := uuid.NewV7().String()
		var created time.Time
		if err := tx.QueryRow(ctx, `INSERT INTO announcements (id, org_id, event_id, audience, subject, body, recipient_count, created_by)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8::uuid) RETURNING created_at`,
			id, ev.OrgID, ev.ID, a.Audience, a.Subject, a.Body, n, p.UserID.String()).Scan(&created); err != nil {
			return err
		}
		if err := tx.Emit(outbox.Event{Type: outbox.NotifyAnnouncement, AggregateType: "announcement", AggregateID: id,
			CorrelationID: id, Payload: map[string]any{"announcement_id": id}}); err != nil {
			return err
		}
		oid, eid := uuid.MustParse(ev.OrgID), uuid.MustParse(ev.ID)
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "panel", Action: ActionAnnouncementSent,
			EntityType: "announcement", EntityID: id, OrgID: &oid, EventID: &eid,
			Details: map[string]any{"audience": a.Audience, "recipient_count": n, "subject_chars": utf8.RuneCountInString(a.Subject),
				"body_chars": utf8.RuneCountInString(a.Body)}})
		use.used++
		if a.Audience == AudiencePromotion {
			use.promo++
		}
		if use.oldest == nil {
			use.oldest = &created
		}
		out = AnnouncementCreated{ID: id, Audience: a.Audience, Status: mailer.StatusQueued, RecipientCount: n, CreatedAt: created.UTC(),
			Limits: use.limits()}
		return nil
	})
	var prob *annProblem
	switch {
	case errors.Is(err, errAnnEventNotFound):
		eventNotFound(w, r)
	case errors.As(err, &prob):
		if prob.status == http.StatusTooManyRequests && prob.next != nil {
			w.Header().Set("Retry-After", strconv.Itoa(max(int(time.Until(*prob.next).Seconds())+1, 1)))
		}
		httpx.Problem(w, r, prob.status, prob.code, prob.detail)
	case err != nil:
		h.internalError(w, r, "kirim pengumuman", err)
	default:
		httpx.JSON(w, http.StatusAccepted, out)
	}
}

// listAnnouncements: GET /orgs/{orgID}/events/{eventId}/announcements (50
// terbaru) beserta statistik kiriman dan pemakaian batas.
func (h *handler) listAnnouncements(w http.ResponseWriter, r *http.Request) {
	orgID, eventID, ok := eventPathIDs(r)
	if !ok {
		eventNotFound(w, r)
		return
	}
	ctx := r.Context()
	pool := h.d.DB.Pool
	if _, err := loadAnnEvent(ctx, pool, eventID, orgID); errors.Is(err, errAnnEventNotFound) {
		eventNotFound(w, r)
		return
	} else if err != nil {
		h.internalError(w, r, "riwayat pengumuman", err)
		return
	}
	rows, err := pool.Query(ctx, `SELECT a.id::text, a.audience, a.subject, a.body, a.recipient_count, a.created_at, u.full_name,
			a.fanned_out_at
		FROM announcements a LEFT JOIN users u ON u.id = a.created_by
		WHERE a.event_id = $1::uuid AND a.org_id = $2::uuid ORDER BY a.created_at DESC, a.id DESC LIMIT $3`,
		eventID, orgID, maxAnnouncementItems)
	if err != nil {
		h.internalError(w, r, "riwayat pengumuman", err)
		return
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (AnnouncementItem, error) {
		var it AnnouncementItem
		err := row.Scan(&it.ID, &it.Audience, &it.Subject, &it.Body, &it.RecipientCount, &it.CreatedAt, &it.CreatedByName, &it.FannedOutAt)
		it.CreatedAt = it.CreatedAt.UTC()
		return it, err
	})
	if err != nil {
		h.internalError(w, r, "riwayat pengumuman", err)
		return
	}
	if err := loadDelivery(ctx, pool, items); err != nil {
		h.internalError(w, r, "statistik pengumuman", err)
		return
	}
	use, err := loadAnnUsage(ctx, pool, eventID)
	if err != nil {
		h.internalError(w, r, "batas pengumuman", err)
		return
	}
	if items == nil {
		items = []AnnouncementItem{}
	}
	httpx.JSON(w, http.StatusOK, AnnouncementList{Items: items, Limits: use.limits()})
}

// loadDelivery mengisi statistik kiriman dari email_log (indeks announcement_id).
func loadDelivery(ctx context.Context, q querier, items []AnnouncementItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	at := make(map[string]int, len(items))
	for i, it := range items {
		ids[i], at[it.ID] = it.ID, i
	}
	rows, err := q.Query(ctx, `SELECT announcement_id::text, status, count(*) FROM email_log
		WHERE announcement_id = ANY($1::uuid[]) GROUP BY 1, 2`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, status string
		var n int
		if err := rows.Scan(&id, &status, &n); err != nil {
			return err
		}
		d := &items[at[id]].Delivery
		switch status {
		case mailer.StatusSent:
			d.Sent += n
		case mailer.StatusFailed:
			d.Failed += n
		case mailer.StatusSuppressed:
			d.NotSent += n
		default:
			d.Pending += n
		}
	}
	return rows.Err()
}
