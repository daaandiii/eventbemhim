package registration

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/ledger"
	"github.com/daaandiii/eventbemhim/backend/internal/registration/regview"
)

// ExportMaxRows membatasi satu ekspor daftar peserta. Lebih dari ini ditolak
// (422) dan panitia diminta memakai filter status atau kehadiran.
const ExportMaxRows = 50000

// csvBOM membuat Excel membaca CSV sebagai UTF-8 (nama berdiakritik tetap utuh).
const csvBOM = "\xEF\xBB\xBF"

// ExportEvent adalah ringkasan event pada ekspor daftar peserta.
type ExportEvent struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
	RequiresNPM bool      `json:"requires_npm"`
}

// ExportRow (skema ParticipantExportRow) adalah satu baris daftar peserta/hadir.
// Data minimal: tanpa email; NPM hanya bila event mewajibkan NPM dan pendaftaran
// itu dibuat saat NPM wajib (registrations.npm_required).
type ExportRow struct {
	No                 int        `json:"no"`
	RegistrationID     string     `json:"registration_id"`
	Name               string     `json:"name"`
	NPM                *string    `json:"npm"`
	Status             string     `json:"status"`
	ShortCode          *string    `json:"short_code"`
	IsFree             bool       `json:"is_free"`
	PaymentMethod      *string    `json:"payment_method"`
	RegisteredAt       time.Time  `json:"registered_at"`
	Attended           bool       `json:"attended"`
	CheckedInAt        *time.Time `json:"checked_in_at"`
	EntryMethod        *string    `json:"entry_method"`
	CertificateSerial  *string    `json:"certificate_serial"`
	CertificateRevoked bool       `json:"certificate_revoked"`
}

// ParticipantExport (skema ParticipantExport) adalah bentuk JSON ekspor
// (format=json), sumber data tampilan cetak daftar hadir.
type ParticipantExport struct {
	Event       ExportEvent `json:"event"`
	NPMIncluded bool        `json:"npm_included"`
	GeneratedAt time.Time   `json:"generated_at"`
	Items       []ExportRow `json:"items"`
}

// exportStatusLabels: label status registrasi di CSV (selaras copy panel).
var exportStatusLabels = map[string]string{
	"pending_payment": "Menunggu pembayaran",
	"confirmed":       "Terkonfirmasi",
	"expired":         "Kedaluwarsa",
	"cancelled":       "Dibatalkan",
	"refunded":        "Dikembalikan",
}

// exportEntryLabels: label metode masuk di CSV.
var exportEntryLabels = map[string]string{
	"qr":         "QR",
	"short_code": "Kode pendek",
	"manual":     "Manual di gerbang",
	"panel":      "Panel panitia",
}

func labelOr(m map[string]string, v string) string {
	if l, ok := m[v]; ok {
		return l
	}
	return v
}

// parseAttended membaca parameter attended (true|false) menjadi filter regview.
func parseAttended(v string) (string, bool) {
	switch v {
	case "":
		return "", true
	case "true":
		return regview.AttendancePresent, true
	case "false":
		return regview.AttendanceNone, true
	}
	return "", false
}

// wib adalah zona tampilan WIB untuk kolom waktu CSV.
func wib() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

// exportFileSlug menyaring slug event untuk nama berkas (hanya a-z, 0-9, -).
func exportFileSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
		if b.Len() >= 60 {
			break
		}
	}
	if b.Len() == 0 {
		return "event"
	}
	return b.String()
}

// loadExportRows membaca baris ekspor (urut nama) maksimal ExportMaxRows+1 agar
// pemanggil bisa mendeteksi data yang terlalu banyak.
//
// NPM (users.npm, data profil lintas event) hanya dibaca bila includeNPM dan
// pendaftaran itu dibuat saat event mewajibkan NPM (r.npm_required). NPM yang
// diisi untuk event atau org lain tidak ikut walau requires_npm dinyalakan
// setelah orang itu mendaftar.
func loadExportRows(ctx context.Context, q regview.Querier, eventID, orgID uuid.UUID, status, attendance string, includeNPM bool) ([]ExportRow, error) {
	args := []any{eventID.String(), orgID.String(), includeNPM}
	where := "r.event_id = $1::uuid AND r.org_id = $2::uuid"
	if status != "" {
		args = append(args, status)
		where += " AND r.status = $" + strconv.Itoa(len(args))
	}
	if c := regview.AttendanceSQL(attendance); c != "" {
		where += " AND " + c
	}
	name := "COALESCE(NULLIF(btrim(r.certificate_name), ''), u.full_name)"
	npm := "CASE WHEN $3::boolean AND r.npm_required AND u.erased_at IS NULL THEN u.npm END"
	rows, err := q.Query(ctx, `SELECT r.id::text, `+name+`, `+npm+`, r.status, r.amount_idr, r.created_at,
			CASE WHEN t.status IN ('issued', 'used') AND u.erased_at IS NULL THEN t.short_code::text END, cp.method,
			COALESCE(a.id IS NOT NULL OR t.status = 'used', false), a.scanned_at, a.entry_method,
			c.serial, (c.revoked_at IS NOT NULL)
		FROM registrations r
		JOIN users u ON u.id = r.user_id
		LEFT JOIN tickets t ON t.registration_id = r.id
		LEFT JOIN attendances a ON a.ticket_id = t.id
		LEFT JOIN payments cp ON cp.id = r.confirmed_payment_id
		LEFT JOIN certificates c ON c.registration_id = r.id
		WHERE `+where+`
		ORDER BY lower(`+name+`), r.created_at, r.id
		LIMIT `+strconv.Itoa(ExportMaxRows+1), args...)
	if err != nil {
		return nil, fmt.Errorf("export query: %w", err)
	}
	defer rows.Close()
	out := []ExportRow{}
	for rows.Next() {
		var x ExportRow
		var npm *string
		var amount int64
		var revoked *bool
		if err := rows.Scan(&x.RegistrationID, &x.Name, &npm, &x.Status, &amount, &x.RegisteredAt,
			&x.ShortCode, &x.PaymentMethod, &x.Attended, &x.CheckedInAt, &x.EntryMethod,
			&x.CertificateSerial, &revoked); err != nil {
			return nil, fmt.Errorf("export scan: %w", err)
		}
		x.No = len(out) + 1
		if includeNPM && npm != nil && *npm != "" {
			x.NPM = npm
		}
		x.IsFree = amount == 0
		x.RegisteredAt = x.RegisteredAt.UTC()
		if x.CheckedInAt != nil {
			t := x.CheckedInAt.UTC()
			x.CheckedInAt = &t
		}
		x.CertificateRevoked = x.CertificateSerial != nil && revoked != nil && *revoked
		out = append(out, x)
	}
	return out, rows.Err()
}

// exportParticipants: GET /orgs/{orgID}/events/{eventId}/participants/export?status&attended&format.
// CSV ber-BOM (default) atau JSON untuk tampilan cetak. Setiap ekspor diaudit
// participants.exported secara fail-closed: audit gagal berarti tidak ada unduhan.
func (h *handler) exportParticipants(w http.ResponseWriter, r *http.Request) {
	orgID, ok1 := orgParam(r)
	eventID, ok2 := pathUUID(r, "eventId")
	p, actorType := principal(r)
	if !ok1 || !ok2 || p == nil {
		notFound(w, r, "Event")
		return
	}
	qs := r.URL.Query()
	status := qs.Get("status")
	attendance, okAtt := parseAttended(qs.Get("attended"))
	format := qs.Get("format")
	if format == "" {
		format = "csv"
	}
	if !validRegStatus(status) || !okAtt || (format != "csv" && format != "json") {
		httpx.Problem(w, r, http.StatusBadRequest, "INVALID_QUERY", "Parameter ekspor tidak valid.")
		return
	}
	ctx := r.Context()
	var ev ExportEvent
	var slug string
	err := h.d.DB.Pool.QueryRow(ctx, `SELECT e.id::text, `+regview.SlugSQL+`, e.title, e.starts_at, e.ends_at, e.requires_npm
		FROM events e WHERE e.id = $1::uuid AND e.org_id = $2::uuid`, eventID.String(), orgID.String()).
		Scan(&ev.ID, &slug, &ev.Title, &ev.StartsAt, &ev.EndsAt, &ev.RequiresNPM)
	if errors.Is(err, pgx.ErrNoRows) {
		notFound(w, r, "Event")
		return
	}
	if err != nil {
		h.internalError(w, r, "export event", err)
		return
	}
	ev.StartsAt, ev.EndsAt = ev.StartsAt.UTC(), ev.EndsAt.UTC()
	// Kebijakan NPM: kolom NPM hanya ada bila event kini mewajibkan NPM, dan per
	// baris hanya terisi untuk pendaftaran yang dibuat saat NPM wajib (tujuan
	// pengumpulan NPM event itu, lihat loadExportRows).
	includeNPM := ev.RequiresNPM
	items, err := loadExportRows(ctx, h.d.DB.Pool, eventID, orgID, status, attendance, includeNPM)
	if err != nil {
		h.internalError(w, r, "export rows", err)
		return
	}
	if len(items) > ExportMaxRows {
		httpx.Problem(w, r, http.StatusUnprocessableEntity, "EXPORT_TOO_LARGE",
			"Data terlalu banyak untuk diekspor sekaligus. Persempit dengan filter status atau kehadiran.")
		return
	}
	npmRows := 0
	for _, x := range items {
		if x.NPM != nil {
			npmRows++
		}
	}
	// Fail-closed: audit wajib tercatat sebelum data dikirim.
	if err := h.d.DB.InTx(ctx, func(tx *db.Tx) error {
		oid, eid := orgID, eventID
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "panel", Action: "participants.exported",
			EntityType: "event", EntityID: eventID.String(), OrgID: &oid, EventID: &eid,
			Details: map[string]any{"rows": len(items), "format": format, "status": status, "attended": qs.Get("attended"),
				"npm_included": includeNPM, "npm_rows": npmRows}})
		return nil
	}); err != nil {
		h.internalError(w, r, "export audit", err)
		return
	}
	now := h.now()
	if format == "json" {
		httpx.JSON(w, http.StatusOK, ParticipantExport{Event: ev, NPMIncluded: includeNPM, GeneratedAt: now.UTC(), Items: items})
		return
	}
	loc := wib()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="peserta-%s-%s.csv"`,
		exportFileSlug(slug), now.In(loc).Format("20060102-1504")))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if err := writeExportCSV(w, items, includeNPM, loc); err != nil && h.d.Log != nil {
		h.d.Log.WarnContext(ctx, "registration: tulis CSV ekspor peserta terputus", "err", err)
	}
}

// writeExportCSV menulis BOM, header, dan baris. Semua sel teks dinetralkan
// (NeutralizeCSV) agar tidak dieksekusi sebagai formula spreadsheet.
func writeExportCSV(w io.Writer, items []ExportRow, includeNPM bool, loc *time.Location) error {
	if _, err := io.WriteString(w, csvBOM); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	header := []string{"No", "Nama di sertifikat"}
	if includeNPM {
		header = append(header, "NPM")
	}
	header = append(header, "Status", "Kode tiket", "Metode bayar", "Waktu daftar (WIB)", "Hadir",
		"Waktu hadir (WIB)", "Metode masuk", "Nomor sertifikat")
	if err := cw.Write(header); err != nil {
		return err
	}
	const layout = "2006-01-02 15:04:05"
	opt := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	for _, x := range items {
		rec := []string{strconv.Itoa(x.No), x.Name}
		if includeNPM {
			rec = append(rec, opt(x.NPM))
		}
		method := opt(x.PaymentMethod)
		if method == "" && x.IsFree {
			method = "Gratis"
		}
		hadir, at, entry := "Tidak", "", ""
		if x.Attended {
			hadir = "Ya"
		}
		if x.CheckedInAt != nil {
			at = x.CheckedInAt.In(loc).Format(layout)
		}
		if x.EntryMethod != nil {
			entry = labelOr(exportEntryLabels, *x.EntryMethod)
		}
		serial := opt(x.CertificateSerial)
		if serial != "" && x.CertificateRevoked {
			serial += " (dicabut)"
		}
		rec = append(rec, labelOr(exportStatusLabels, x.Status), opt(x.ShortCode), method,
			x.RegisteredAt.In(loc).Format(layout), hadir, at, entry, serial)
		for i := range rec {
			rec[i] = ledger.NeutralizeCSV(rec[i])
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
