package admin

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/registration"
	"github.com/daaandiii/eventbemhim/backend/internal/reqctx"
)

// Permintaan hak subjek (DSR, UU PDP) yang masuk di luar fitur mandiri,
// mis. lewat email ke pengendali (BL-80). Admin mencatat permintaan, memantau
// tenggat 3 x 24 jam, lalu mengekspor atau menghapus data atas nama subjek
// memakai logika yang sama dengan /me/export dan /me/erase (registration.Subjects).

// DSRDeadline adalah tenggat penanganan sejak permintaan diterima.
const DSRDeadline = 72 * time.Hour

const (
	maxDSRNote        = 1000
	maxDSRReceivedAge = 90 * 24 * time.Hour // received_at lebih lama = kemungkinan salah ketik tahun
	dsrClockSkew      = 5 * time.Minute
)

// Jenis permintaan (hak subjek UU PDP).
var dsrKinds = map[string]bool{
	"access": true, "rectification": true, "erasure": true, "restriction": true,
	"consent_withdrawal": true, "objection": true, "other": true,
}

// Status permintaan; completed dan rejected final.
const (
	dsrReceived   = "received"
	dsrInProgress = "in_progress"
	dsrCompleted  = "completed"
	dsrRejected   = "rejected"
)

func dsrOpen(status string) bool { return status == dsrReceived || status == dsrInProgress }

// dsrTransitionOK: received -> in_progress|completed|rejected; in_progress ->
// completed|rejected; status sama (hanya ubah catatan) boleh selama belum final.
func dsrTransitionOK(from, to string) bool {
	if !dsrOpen(from) {
		return false
	}
	switch to {
	case from, dsrCompleted, dsrRejected:
		return true
	case dsrInProgress:
		return from == dsrReceived
	}
	return false
}

// cleanDSRNote memangkas catatan; "" berarti kosong. ok=false bila > 1000 karakter
// atau memuat karakter kontrol selain baris baru dan tab.
func cleanDSRNote(raw string) (string, bool) {
	n := strings.TrimSpace(raw)
	if utf8.RuneCountInString(n) > maxDSRNote || !utf8.ValidString(n) {
		return "", false
	}
	for _, r := range n {
		if r < 0x20 && r != '\n' && r != '\t' && r != '\r' {
			return "", false
		}
	}
	return n, true
}

// dsrView mengikuti skema DsrRequest.
type dsrView struct {
	ID             string     `json:"id"`
	UserID         *string    `json:"user_id"`
	SubjectEmail   *string    `json:"subject_email"`
	SubjectName    *string    `json:"subject_name"`
	SubjectErased  bool       `json:"subject_erased"`
	Kind           string     `json:"kind"`
	Status         string     `json:"status"`
	ReceivedAt     time.Time  `json:"received_at"`
	DueAt          time.Time  `json:"due_at"`
	Overdue        bool       `json:"overdue"`
	Note           *string    `json:"note"`
	CreatedBy      *string    `json:"created_by"`
	HandledBy      *string    `json:"handled_by"`
	HandledByEmail *string    `json:"handled_by_email"`
	ResolvedAt     *time.Time `json:"resolved_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// dsrSelect membaca dsrView; email subjek disembunyikan bila akun sudah dihapus.
const dsrSelect = `SELECT d.id::text, d.user_id::text,
	CASE WHEN u.erased_at IS NULL THEN u.email::text END, CASE WHEN u.erased_at IS NULL THEN u.full_name END,
	COALESCE(u.erased_at IS NOT NULL, false), d.kind, d.status, d.received_at, d.due_at, d.note,
	d.created_by::text, d.handled_by::text, hb.email::text, d.resolved_at, d.created_at, d.updated_at
	FROM dsr_requests d
	LEFT JOIN users u ON u.id = d.user_id
	LEFT JOIN users hb ON hb.id = d.handled_by`

func scanDSR(row pgx.Row, now time.Time) (dsrView, error) {
	var v dsrView
	err := row.Scan(&v.ID, &v.UserID, &v.SubjectEmail, &v.SubjectName, &v.SubjectErased, &v.Kind, &v.Status,
		&v.ReceivedAt, &v.DueAt, &v.Note, &v.CreatedBy, &v.HandledBy, &v.HandledByEmail, &v.ResolvedAt, &v.CreatedAt, &v.UpdatedAt)
	v.Overdue = dsrOpen(v.Status) && now.After(v.DueAt)
	return v, err
}

var (
	errDSRNotFound = errors.New("dsr tidak ditemukan")
	errDSRClosed   = errors.New("dsr sudah final")
)

func dsrParam(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "dsrID"))
	return id, err == nil
}

func dsrNotFound(w http.ResponseWriter, r *http.Request) {
	httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Permintaan hak subjek tidak ditemukan.")
}

func dsrClosed(w http.ResponseWriter, r *http.Request) {
	httpx.Problem(w, r, http.StatusConflict, "DSR_CLOSED", "Permintaan ini sudah selesai atau ditolak sehingga tidak bisa diubah.")
}

// dsrEntry membuat audit admin untuk satu permintaan (tanpa catatan bebas).
func dsrEntry(ctx context.Context, action, dsrID string, subject *uuid.UUID, details map[string]any) audit.Entry {
	if details == nil {
		details = map[string]any{}
	}
	details["dsr_id"] = dsrID
	e := entry(ctx, action, details)
	e.EntityType, e.EntityID, e.SubjectUserID = "dsr_request", dsrID, subject
	return e
}

func optUUID(s *string) *uuid.UUID {
	if s == nil {
		return nil
	}
	id, err := uuid.Parse(*s)
	if err != nil {
		return nil
	}
	return &id
}

// loadDSRForUpdate mengunci satu permintaan (FOR UPDATE OF d).
func loadDSRForUpdate(ctx context.Context, tx *db.Tx, id uuid.UUID, now time.Time) (dsrView, error) {
	v, err := scanDSR(tx.QueryRow(ctx, dsrSelect+` WHERE d.id = $1::uuid FOR UPDATE OF d`, id.String()), now)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, errDSRNotFound
	}
	return v, err
}

// listDSR: GET /admin/dsr-requests?status=open|received|in_progress|completed|rejected.
func (h *handler) listDSR(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	limit, ok := parseLimit(qs.Get("limit"))
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_LIMIT", "Parameter limit harus 1 sampai 200.")
		return
	}
	cur, ok := decodeCursor(qs.Get("cursor"))
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_CURSOR", "Parameter cursor tidak valid.")
		return
	}
	status := qs.Get("status")
	switch status {
	case "", "open", dsrReceived, dsrInProgress, dsrCompleted, dsrRejected:
	default:
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_STATUS", "Parameter status harus open, received, in_progress, completed, atau rejected.")
		return
	}
	var curAt *time.Time
	var curID *string
	if cur != nil {
		curAt, curID = &cur.At, &cur.ID
	}
	ctx := r.Context()
	now := h.now()
	items := []dsrView{}
	var next *string
	var openCount, overdueCount int
	err := h.db.InTx(ctx, func(tx *db.Tx) error {
		rows, err := tx.Query(ctx, dsrSelect+`
			WHERE ($1 = '' OR ($1 = 'open' AND d.status IN ('received', 'in_progress')) OR d.status = $1)
			  AND ($2::timestamptz IS NULL OR (d.created_at, d.id) < ($2::timestamptz, $3::uuid))
			ORDER BY d.created_at DESC, d.id DESC LIMIT $4`, status, curAt, curID, limit+1)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			v, err := scanDSR(rows, now)
			if err != nil {
				return err
			}
			items = append(items, v)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(items) > limit {
			last := items[limit-1]
			next = encodeCursor(last.CreatedAt, last.ID)
			items = items[:limit]
		}
		if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE due_at < $1)
			FROM dsr_requests WHERE status IN ('received', 'in_progress')`, now).Scan(&openCount, &overdueCount); err != nil {
			return err
		}
		tx.Audit(entry(ctx, "admin.dsr.listed", map[string]any{"status": status, "count": len(items)}))
		return nil
	})
	if err != nil {
		h.internalError(w, r, "list dsr", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "pagination": pagination{NextCursor: next, Limit: limit},
		"summary": map[string]int{"open": openCount, "overdue": overdueCount}})
}

// getDSR: GET /admin/dsr-requests/{dsrID}.
func (h *handler) getDSR(w http.ResponseWriter, r *http.Request) {
	id, ok := dsrParam(r)
	if !ok {
		dsrNotFound(w, r)
		return
	}
	ctx := r.Context()
	var v dsrView
	err := h.db.InTx(ctx, func(tx *db.Tx) error {
		var err error
		v, err = scanDSR(tx.QueryRow(ctx, dsrSelect+` WHERE d.id = $1::uuid`, id.String()), h.now())
		if errors.Is(err, pgx.ErrNoRows) {
			return errDSRNotFound
		}
		if err != nil {
			return err
		}
		tx.Audit(dsrEntry(ctx, "admin.dsr.viewed", v.ID, optUUID(v.UserID), nil))
		return nil
	})
	if errors.Is(err, errDSRNotFound) {
		dsrNotFound(w, r)
		return
	}
	if err != nil {
		h.internalError(w, r, "get dsr", err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

// dsrCreate mengikuti skema DsrRequestCreate (subjek lewat email ATAU user_id).
type dsrCreate struct {
	Email      string     `json:"email"`
	UserID     string     `json:"user_id"`
	Kind       string     `json:"kind"`
	ReceivedAt *time.Time `json:"received_at"`
	Note       string     `json:"note"`
}

var errDSRSubjectNotFound = errors.New("subjek tidak ditemukan")

// createDSR: POST /admin/dsr-requests.
func (h *handler) createDSR(w http.ResponseWriter, r *http.Request) {
	var req dsrCreate
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	userID := strings.TrimSpace(req.UserID)
	if (email == "") == (userID == "") {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_SUBJECT", "Isi salah satu: email atau user_id subjek.")
		return
	}
	if email != "" && (len(email) > 254 || !strings.Contains(email, "@")) {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_EMAIL", "Format email tidak valid.")
		return
	}
	if userID != "" {
		if _, err := uuid.Parse(userID); err != nil {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_SUBJECT", "user_id harus UUID.")
			return
		}
	}
	if !dsrKinds[req.Kind] {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_KIND",
			"Jenis permintaan harus access, rectification, erasure, restriction, consent_withdrawal, objection, atau other.")
		return
	}
	note, ok := cleanDSRNote(req.Note)
	if !ok {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_NOTE", "Catatan maksimal 1000 karakter tanpa karakter kontrol.")
		return
	}
	now := h.now()
	received := now
	if req.ReceivedAt != nil {
		received = req.ReceivedAt.UTC()
		if received.After(now.Add(dsrClockSkew)) || received.Before(now.Add(-maxDSRReceivedAge)) {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_RECEIVED_AT", "Waktu diterima tidak boleh di masa depan atau lebih dari 90 hari lalu.")
			return
		}
	}
	ctx := r.Context()
	actor, _ := reqctx.ActorFrom(ctx)
	var v dsrView
	err := h.db.InTx(ctx, func(tx *db.Tx) error {
		var subject string
		var err error
		if email != "" {
			err = tx.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1 AND erased_at IS NULL`, email).Scan(&subject)
		} else {
			err = tx.QueryRow(ctx, `SELECT id::text FROM users WHERE id = $1::uuid`, userID).Scan(&subject)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return errDSRSubjectNotFound
		}
		if err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO dsr_requests (user_id, kind, received_at, due_at, note, created_by, created_at, updated_at)
			VALUES ($1::uuid, $2, $3, $4, NULLIF($5, ''), $6::uuid, $7, $7) RETURNING id::text`,
			subject, req.Kind, received, received.Add(DSRDeadline), note, actorUUID(actor), now).Scan(&id); err != nil {
			return err
		}
		if v, err = scanDSR(tx.QueryRow(ctx, dsrSelect+` WHERE d.id = $1::uuid`, id), now); err != nil {
			return err
		}
		tx.Audit(dsrEntry(ctx, "admin.dsr.created", id, optUUID(v.UserID),
			map[string]any{"kind": req.Kind, "note_set": note != "", "backdated": req.ReceivedAt != nil}))
		return nil
	})
	if errors.Is(err, errDSRSubjectNotFound) {
		httpx.Problem(w, r, http.StatusNotFound, "SUBJECT_NOT_FOUND", "Akun subjek tidak ditemukan. Bila tidak ada akun, tidak ada data yang perlu diekspor atau dihapus.")
		return
	}
	if err != nil {
		h.internalError(w, r, "create dsr", err)
		return
	}
	httpx.JSON(w, http.StatusCreated, v)
}

// actorUUID mengembalikan id admin pelaku (nil bila bukan UUID).
func actorUUID(a reqctx.Actor) any {
	if _, err := uuid.Parse(a.ID); err == nil {
		return a.ID
	}
	return nil
}

// dsrUpdate mengikuti skema DsrRequestUpdate.
type dsrUpdate struct {
	Status *string `json:"status"`
	Note   *string `json:"note"`
}

var errDSRTransition = errors.New("transisi status tidak valid")
var errDSRNoteRequired = errors.New("alasan penolakan wajib")

// updateDSR: PATCH /admin/dsr-requests/{dsrID} (status dan/atau catatan; final = 409).
func (h *handler) updateDSR(w http.ResponseWriter, r *http.Request) {
	id, ok := dsrParam(r)
	if !ok {
		dsrNotFound(w, r)
		return
	}
	var req dsrUpdate
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	if req.Status == nil && req.Note == nil {
		httpx.Problem(w, r, http.StatusBadRequest, "EMPTY_UPDATE", "Isi status atau catatan yang akan diubah.")
		return
	}
	var note *string
	if req.Note != nil {
		n, ok := cleanDSRNote(*req.Note)
		if !ok {
			httpx.Problem(w, r, http.StatusBadRequest, "INVALID_NOTE", "Catatan maksimal 1000 karakter tanpa karakter kontrol.")
			return
		}
		note = &n
	}
	ctx := r.Context()
	actor, _ := reqctx.ActorFrom(ctx)
	var v dsrView
	err := h.db.InTx(ctx, func(tx *db.Tx) error {
		now := h.now()
		cur, err := loadDSRForUpdate(ctx, tx, id, now)
		if err != nil {
			return err
		}
		if !dsrOpen(cur.Status) {
			return errDSRClosed
		}
		to := cur.Status
		if req.Status != nil {
			to = *req.Status
		}
		if !dsrTransitionOK(cur.Status, to) {
			return errDSRTransition
		}
		finalNote := cur.Note
		if note != nil {
			finalNote = nil
			if *note != "" {
				finalNote = note
			}
		}
		if to == dsrRejected && finalNote == nil {
			return errDSRNoteRequired
		}
		var resolved *time.Time
		if to == dsrCompleted || to == dsrRejected {
			resolved = &now
		}
		handledBy := any(nil)
		if to != cur.Status {
			handledBy = actorUUID(actor)
		}
		if _, err := tx.Exec(ctx, `UPDATE dsr_requests SET status = $2, note = $3, resolved_at = $4,
			handled_by = CASE WHEN $5::uuid IS NULL THEN handled_by ELSE $5::uuid END, updated_at = $6
			WHERE id = $1::uuid`, id.String(), to, finalNote, resolved, handledBy, now); err != nil {
			return err
		}
		if v, err = scanDSR(tx.QueryRow(ctx, dsrSelect+` WHERE d.id = $1::uuid`, id.String()), now); err != nil {
			return err
		}
		tx.Audit(dsrEntry(ctx, "admin.dsr.updated", v.ID, optUUID(v.UserID),
			map[string]any{"from": cur.Status, "to": to, "note_changed": note != nil}))
		return nil
	})
	switch {
	case errors.Is(err, errDSRNotFound):
		dsrNotFound(w, r)
	case errors.Is(err, errDSRClosed):
		dsrClosed(w, r)
	case errors.Is(err, errDSRTransition):
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "INVALID_TRANSITION",
			"Perubahan status tidak valid. Urutan yang diizinkan: diterima, diproses, lalu selesai atau ditolak.")
	case errors.Is(err, errDSRNoteRequired):
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "NOTE_REQUIRED", "Tulis alasan penolakan di catatan.")
	case err != nil:
		h.internalError(w, r, "update dsr", err)
	default:
		httpx.JSON(w, http.StatusOK, v)
	}
}

var errDSRSubjectGone = errors.New("akun subjek tidak tersedia")

// openSubject memeriksa permintaan masih terbuka dan akun subjek masih ada.
func openSubject(v dsrView) (uuid.UUID, error) {
	if !dsrOpen(v.Status) {
		return uuid.Nil(), errDSRClosed
	}
	uid := optUUID(v.UserID)
	if uid == nil {
		return uuid.Nil(), errDSRSubjectGone
	}
	return *uid, nil
}

func subjectGone(w http.ResponseWriter, r *http.Request) {
	httpx.Problem(w, r, http.StatusConflict, "SUBJECT_UNAVAILABLE", "Akun subjek sudah tidak ada sehingga tidak ada data yang bisa diproses.")
}

// exportDSR: GET /admin/dsr-requests/{dsrID}/export. Isi sama dengan /me/export
// milik subjek; hanya untuk permintaan yang masih terbuka. Audit
// user.data_exported (pelaku admin) ditulis sebelum data dikirim (gagal-tertutup).
func (h *handler) exportDSR(w http.ResponseWriter, r *http.Request) {
	id, ok := dsrParam(r)
	if !ok {
		dsrNotFound(w, r)
		return
	}
	ctx := r.Context()
	var v dsrView
	err := h.db.InTx(ctx, func(tx *db.Tx) error {
		var err error
		v, err = scanDSR(tx.QueryRow(ctx, dsrSelect+` WHERE d.id = $1::uuid`, id.String()), h.now())
		if errors.Is(err, pgx.ErrNoRows) {
			return errDSRNotFound
		}
		return err
	})
	var uid uuid.UUID
	if err == nil {
		uid, err = openSubject(v)
	}
	var out registration.PersonalDataExport
	if err == nil {
		out, err = h.subjects.Export(ctx, uid)
	}
	if err == nil {
		// Aksi sama dengan ekspor mandiri agar muncul di Aktivitas subjek, dengan pelaku admin.
		err = h.db.InTx(ctx, func(tx *db.Tx) error {
			e := entry(ctx, "user.data_exported", map[string]any{"dsr_id": v.ID, "on_behalf": true,
				"registrations": len(out.Registrations), "activity": len(out.Activity)})
			e.EntityType, e.EntityID, e.SubjectUserID = "user", uid.String(), &uid
			tx.Audit(e)
			return nil
		})
	}
	switch {
	case errors.Is(err, errDSRNotFound):
		dsrNotFound(w, r)
	case errors.Is(err, errDSRClosed):
		dsrClosed(w, r)
	case errors.Is(err, errDSRSubjectGone), errors.Is(err, registration.ErrSubjectNotFound):
		subjectGone(w, r)
	case err != nil:
		h.internalError(w, r, "export dsr", err)
	default:
		w.Header().Set("Content-Disposition", `attachment; filename="data-pribadi-dsr-`+v.ID[:8]+`.json"`)
		httpx.JSON(w, http.StatusOK, out)
	}
}

// dsrErase mengikuti skema DsrEraseRequest.
type dsrErase struct {
	Confirm string `json:"confirm"`
}

var errDSRKind = errors.New("jenis permintaan bukan penghapusan")

// eraseDSR: POST /admin/dsr-requests/{dsrID}/erase. Hanya untuk permintaan
// jenis erasure yang masih terbuka. Penghapusan (registration.Subjects.EraseTx,
// sama dengan /me/erase tanpa re-auth subjek) dan penyelesaian permintaan
// terjadi dalam satu transaksi.
func (h *handler) eraseDSR(w http.ResponseWriter, r *http.Request) {
	id, ok := dsrParam(r)
	if !ok {
		dsrNotFound(w, r)
		return
	}
	var req dsrErase
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	if req.Confirm != "HAPUS" {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "CONFIRMATION_REQUIRED", "Ketik HAPUS untuk mengonfirmasi penghapusan akun subjek.")
		return
	}
	ctx := r.Context()
	actor, _ := reqctx.ActorFrom(ctx)
	var v dsrView
	err := h.db.InTx(ctx, func(tx *db.Tx) error {
		now := h.now()
		cur, err := loadDSRForUpdate(ctx, tx, id, now)
		if err != nil {
			return err
		}
		uid, err := openSubject(cur)
		if err != nil {
			return err
		}
		if cur.Kind != "erasure" {
			return errDSRKind
		}
		if err := h.subjects.EraseTx(ctx, tx, uid, registration.EraseActor{Type: "admin", ID: actor.ID,
			Details: map[string]any{"dsr_id": cur.ID, "on_behalf": true}}); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE dsr_requests SET status = 'completed', resolved_at = $2,
			handled_by = COALESCE($3::uuid, handled_by), updated_at = $2 WHERE id = $1::uuid`,
			id.String(), now, actorUUID(actor)); err != nil {
			return err
		}
		if v, err = scanDSR(tx.QueryRow(ctx, dsrSelect+` WHERE d.id = $1::uuid`, id.String()), now); err != nil {
			return err
		}
		tx.Audit(dsrEntry(ctx, "admin.dsr.updated", v.ID, &uid, map[string]any{"from": cur.Status, "to": dsrCompleted, "via": "erase"}))
		return nil
	})
	switch {
	case errors.Is(err, errDSRNotFound):
		dsrNotFound(w, r)
	case errors.Is(err, errDSRClosed):
		dsrClosed(w, r)
	case errors.Is(err, errDSRKind):
		httpx.Problem(w, r, http.StatusConflict, "DSR_KIND_MISMATCH", "Penghapusan akun hanya untuk permintaan berjenis penghapusan (erasure).")
	case errors.Is(err, errDSRSubjectGone), errors.Is(err, registration.ErrSubjectNotFound):
		subjectGone(w, r)
	case errors.Is(err, registration.ErrSubjectErased):
		httpx.Problem(w, r, http.StatusConflict, "ALREADY_ERASED", "Akun subjek sudah dihapus. Tandai permintaan ini selesai bila sudah ditindaklanjuti.")
	case errors.Is(err, registration.ErrSubjectPaymentActive):
		httpx.Problem(w, r, http.StatusConflict, "PAYMENT_IN_PROGRESS",
			"Subjek masih punya pembayaran yang berjalan. Tunggu hingga selesai atau kedaluwarsa, lalu ulangi.")
	case err != nil:
		h.internalError(w, r, "erase dsr", err)
	default:
		httpx.JSON(w, http.StatusOK, v)
	}
}
