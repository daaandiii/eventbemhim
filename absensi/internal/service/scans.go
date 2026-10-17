package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/absensi/internal/codes"
)

// Hasil pemindaian (disimpan huruf kecil di DB, huruf besar di API).
const (
	ResultValid           = "valid"
	ResultAlreadyRecorded = "already_recorded"
	ResultDuplikat        = "duplikat"
	ResultSalahEvent      = "salah_event"
	ResultDicabut         = "dicabut"
	ResultBelumDibuka     = "belum_dibuka"
	ResultKedaluwarsa     = "kedaluwarsa"
	ResultTidakDikenal    = "tidak_dikenal"
	ResultInvalidFormat   = "invalid_format"
)

// Cara masuk (ditentukan server).
const (
	EntryQR        = "qr"
	EntryShortCode = "short_code"
	EntryManual    = "manual"
)

// Jenis event webhook.
const (
	EventScanAccepted = "scan.accepted"
	EventScanRejected = "scan.rejected"
)

// PanelLabel dipakai sebagai label check-in manual dari panel core bila
// actor_label kosong.
const PanelLabel = "Panel panitia"

var wib = time.FixedZone("WIB", 7*60*60)

// ScanInput adalah body POST /scans.
type ScanInput struct {
	ClientScanID string    `json:"client_scan_id"`
	Code         *string   `json:"code"`
	ShortCode    *string   `json:"short_code"`
	ScannedAt    time.Time `json:"scanned_at"`
}

// CheckinInput adalah body POST /passes/{ticket_ref}/checkin.
type CheckinInput struct {
	Reason     string     `json:"reason"`
	ScannedAt  *time.Time `json:"scanned_at"`
	ActorLabel *string    `json:"actor_label"`
}

// ScanResult adalah skema ScanResult di kontrak.
type ScanResult struct {
	Result               string     `json:"result"`
	Reason               *string    `json:"reason"`
	Message              string     `json:"message"`
	Replayed             bool       `json:"replayed"`
	ScanID               string     `json:"scan_id"`
	ClientScanID         string     `json:"client_scan_id"`
	TicketRef            *string    `json:"ticket_ref"`
	EventRef             string     `json:"event_ref"`
	EntryMethod          string     `json:"entry_method"`
	ScannedAt            time.Time  `json:"scanned_at"`
	ReceivedAt           time.Time  `json:"received_at"`
	FirstUsedAt          *time.Time `json:"first_used_at"`
	FirstUsedDeviceLabel *string    `json:"first_used_device_label"`
}

// RecentScan adalah skema RecentScan di kontrak.
type RecentScan struct {
	ScanID      string    `json:"scan_id"`
	TicketRef   *string   `json:"ticket_ref"`
	EventRef    string    `json:"event_ref"`
	DeviceID    string    `json:"device_id"`
	DeviceLabel string    `json:"device_label"`
	Result      string    `json:"result"`
	Reason      *string   `json:"reason"`
	EntryMethod string    `json:"entry_method"`
	ScannedAt   time.Time `json:"scanned_at"`
	ReceivedAt  time.Time `json:"received_at"`
}

// scanner adalah pihak yang memindai: perangkat gerbang atau panel core.
type scanner struct {
	deviceID *string
	label    string
	eventRef string
}

// lookup menentukan kolom pencarian pass.
type lookup struct {
	col   string // code_hash | short_code | ticket_ref
	value any
}

type scanRow struct {
	id           string
	clientScanID string
	deviceID     *string
	passID       *string
	eventRef     string
	result       string
	reason       *string
	entryMethod  string
	scannedAt    time.Time
	receivedAt   time.Time
	deviceLabel  string
}

type passInfo struct {
	ticketRef     string
	eventRef      string
	status        string
	validFrom     time.Time
	validUntil    time.Time
	usedAt        *time.Time
	firstDeviceID *string
	firstLabel    *string
}

// EffectiveTime memilih waktu yang dipakai untuk cek jendela: scanned_at dari
// perangkat bila mundur paling lama 6 jam atau maju paling lama 2 menit dari
// received_at; selain itu received_at.
func EffectiveTime(scannedAt, receivedAt time.Time) time.Time {
	if scannedAt.IsZero() {
		return receivedAt
	}
	d := receivedAt.Sub(scannedAt)
	if (d >= 0 && d <= ScannedAtMaxPast) || (d < 0 && -d <= ScannedAtMaxFuture) {
		return scannedAt
	}
	return receivedAt
}

// classify menentukan hasil bila UPDATE bersyarat tidak mengenai baris.
// ok=false berarti pass terlihat aktif dan dalam jendela (balapan dengan
// perubahan lain); pemanggil mencoba lagi.
func classify(p *passInfo, sc scanner, eff time.Time) (result, reason string, ok bool) {
	switch {
	case p == nil:
		return ResultTidakDikenal, "unknown_code", true
	case p.eventRef != sc.eventRef:
		return ResultSalahEvent, "wrong_event", true
	case p.status == PassRevoked:
		return ResultDicabut, "revoked", true
	case p.status == PassErased:
		return ResultDicabut, "erased", true
	case p.status == PassUsed:
		if p.usedAt != nil && sameScanner(p.firstDeviceID, sc.deviceID) && absDur(eff.Sub(*p.usedAt)) <= AlreadyRecordedWindow {
			return ResultAlreadyRecorded, "same_device_recent", true
		}
		return ResultDuplikat, "already_used", true
	case eff.Before(p.validFrom):
		return ResultBelumDibuka, "not_yet_valid", true
	case !eff.Before(p.validUntil):
		return ResultKedaluwarsa, "expired", true
	}
	return "", "", false
}

func sameScanner(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// Kode Problem 429 dibedakan agar klien tahu penyebabnya:
// CodeManualLocked = input kode pendek dikunci sementara (10 kode tidak
// dikenal atau format salah per menit, lihat isManualFailure),
// CodeRateLimited = laju permintaan perangkat (3 r/s), CodeEnrollLocked =
// percobaan pemasangan gagal per IP.
const (
	CodeManualLocked = "MANUAL_ENTRY_LOCKED"
	CodeRateLimited  = "RATE_LIMITED"
	CodeEnrollLocked = "ENROLL_LOCKED"
)

// jamWIB memformat waktu sebagai "dd/mm pukul HH.MM WIB".
func jamWIB(t time.Time) string {
	return t.In(wib).Format("02/01") + " pukul " + t.In(wib).Format("15.04") + " WIB"
}

// Message menyusun teks UI berbahasa Indonesia untuk hasil pemindaian.
// validFrom/validUntil (jendela pass) dipakai BELUM_DIBUKA/KEDALUWARSA.
func Message(result string, firstUsedAt *time.Time, firstLabel *string, validFrom *time.Time, validUntil ...*time.Time) string {
	switch result {
	case ResultValid:
		return "Tiket valid. Silakan masuk."
	case ResultAlreadyRecorded:
		return "Tiket ini baru saja tercatat di perangkat ini."
	case ResultDuplikat:
		if firstUsedAt == nil {
			return "Tiket sudah dipakai sebelumnya."
		}
		label := "perangkat lain"
		if firstLabel != nil && *firstLabel != "" {
			label = *firstLabel
		}
		return fmt.Sprintf("Sudah dipakai pukul %s WIB di %s.", firstUsedAt.In(wib).Format("15.04"), label)
	case ResultSalahEvent:
		return "Tiket ini untuk acara lain. Arahkan ke meja panitia."
	case ResultDicabut:
		return "Tiket sudah dicabut. Arahkan ke meja panitia."
	case ResultBelumDibuka:
		if validFrom != nil {
			return fmt.Sprintf("Tiket baru berlaku mulai %s.", jamWIB(*validFrom))
		}
		return "Tiket belum berlaku."
	case ResultKedaluwarsa:
		if len(validUntil) > 0 && validUntil[0] != nil {
			return fmt.Sprintf("Masa berlaku tiket berakhir %s. Arahkan ke meja panitia.", jamWIB(*validUntil[0]))
		}
		return "Masa berlaku tiket sudah lewat. Arahkan ke meja panitia."
	case ResultTidakDikenal:
		return "Kode tidak dikenal. Arahkan ke meja panitia."
	case ResultInvalidFormat:
		return "Format kode tidak valid. Periksa lagi kodenya."
	}
	return "Hasil pemindaian tidak dikenal."
}

// isManualFailure: hasil kode pendek yang dihitung pembatas 10/menit. Hanya
// hasil yang menandakan tebakan (kode tidak terdaftar atau formatnya salah).
// Hasil yang membuktikan kode itu ada (DUPLIKAT, SALAH_EVENT, DICABUT,
// BELUM_DIBUKA, KEDALUWARSA) tidak dihitung, agar peserta keluar-masuk saat
// kamera rusak tidak mengunci input manual petugas.
func isManualFailure(result string) bool {
	return result == ResultTidakDikenal || result == ResultInvalidFormat
}

func buildResult(r scanRow, p *passInfo, replayed bool) ScanResult {
	res := ScanResult{
		Result: strings.ToUpper(r.result), Reason: r.reason, Replayed: replayed,
		ScanID: r.id, ClientScanID: r.clientScanID, TicketRef: r.passID, EventRef: r.eventRef,
		EntryMethod: r.entryMethod, ScannedAt: r.scannedAt.UTC(), ReceivedAt: r.receivedAt.UTC(),
	}
	var validFrom, validUntil *time.Time
	if p != nil {
		vf, vu := p.validFrom, p.validUntil
		validFrom, validUntil = &vf, &vu
		if (r.result == ResultDuplikat || r.result == ResultAlreadyRecorded) && p.usedAt != nil {
			res.FirstUsedAt = utcPtr(p.usedAt)
			res.FirstUsedDeviceLabel = p.firstLabel
		}
	}
	res.Message = Message(r.result, res.FirstUsedAt, res.FirstUsedDeviceLabel, validFrom, validUntil)
	return res
}

const passInfoQuery = `
	SELECT p.ticket_ref, p.event_ref, p.status, p.valid_from, p.valid_until, p.used_at,
	       v.device_id::text, NULLIF(v.device_label, '')
	FROM passes p
	LEFT JOIN scans v ON v.pass_id = p.ticket_ref AND v.result = 'valid'
	WHERE p.`

func loadPassInfo(ctx context.Context, q queryer, l lookup) (*passInfo, error) {
	var p passInfo
	err := q.QueryRow(ctx, passInfoQuery+l.col+` = $1`, l.value).Scan(
		&p.ticketRef, &p.eventRef, &p.status, &p.validFrom, &p.validUntil, &p.usedAt, &p.firstDeviceID, &p.firstLabel)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("baca pass: %w", err)
	}
	return &p, nil
}

const scanRowColumns = `id::text, client_scan_id::text, device_id::text, pass_id, event_ref, result, reason, entry_method, scanned_at, received_at, device_label`

func scanScanRow(row pgx.Row) (scanRow, error) {
	var r scanRow
	err := row.Scan(&r.id, &r.clientScanID, &r.deviceID, &r.passID, &r.eventRef, &r.result, &r.reason, &r.entryMethod, &r.scannedAt, &r.receivedAt, &r.deviceLabel)
	return r, err
}

// replay mengembalikan hasil tersimpan untuk (device_id, client_scan_id).
func (s *Service) replay(ctx context.Context, q queryer, deviceID, clientScanID string) (ScanResult, bool, error) {
	r, err := scanScanRow(q.QueryRow(ctx, `SELECT `+scanRowColumns+` FROM scans WHERE device_id = $1 AND client_scan_id = $2`, deviceID, clientScanID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ScanResult{}, false, nil
	}
	if err != nil {
		return ScanResult{}, false, fmt.Errorf("cek replay: %w", err)
	}
	var p *passInfo
	if r.passID != nil {
		if p, err = loadPassInfo(ctx, q, lookup{"ticket_ref", *r.passID}); err != nil {
			return ScanResult{}, false, err
		}
	}
	return buildResult(r, p, true), true, nil
}

// Scan memproses satu pemindaian dari perangkat gerbang (PLAN §4d). Semua
// hasil bisnis dikembalikan sebagai ScanResult; *Error hanya untuk request
// rusak (400) dan pembatasan laju (429).
func (s *Service) Scan(ctx context.Context, dev Device, in ScanInput) (ScanResult, error) {
	csid, ok := NormalizeUUID(in.ClientScanID)
	var fields []FieldError
	if !ok {
		fields = append(fields, FieldError{"client_scan_id", "Wajib UUID."})
	}
	if in.ScannedAt.IsZero() {
		fields = append(fields, FieldError{"scanned_at", "Wajib diisi (RFC 3339)."})
	}
	hasCode, hasShort := in.Code != nil, in.ShortCode != nil
	if hasCode == hasShort {
		fields = append(fields, FieldError{"code", "Isi salah satu: code atau short_code."})
	}
	if hasCode && (len(*in.Code) < 1 || len(*in.Code) > 256) {
		fields = append(fields, FieldError{"code", "Panjang 1 sampai 256 karakter."})
	}
	if hasShort && (len(*in.ShortCode) < 1 || len(*in.ShortCode) > 16) {
		fields = append(fields, FieldError{"short_code", "Panjang 1 sampai 16 karakter."})
	}
	if len(fields) > 0 {
		return ScanResult{}, badRequest(fields...)
	}

	if res, found, err := s.replay(ctx, s.Pool, dev.ID, csid); err != nil || found {
		return res, err
	}

	received := s.now()
	entry := EntryQR
	var l *lookup
	if hasCode {
		code := strings.TrimSpace(*in.Code)
		if codes.ValidPassCode(code) {
			l = &lookup{"code_hash", codes.HashString(code)}
		}
	} else {
		entry = EntryShortCode
		if s.ManualFailures != nil {
			if ok, wait := s.ManualFailures.Allow(dev.ID, received); !ok {
				return ScanResult{}, &Error{
					Status: http.StatusTooManyRequests, Code: CodeManualLocked, RetryAfter: wait,
					Detail: "Terlalu banyak kode tidak dikenal dari perangkat ini. Tunggu sebentar lalu coba lagi.",
				}
			}
		}
		if sc, err := codes.NormalizeShortCode(*in.ShortCode); err == nil {
			l = &lookup{"short_code", sc}
		}
	}

	devID := dev.ID
	sc := scanner{deviceID: &devID, label: dev.Label, eventRef: dev.EventRef}
	res, inserted, err := s.record(ctx, sc, l, entry, csid, in.ScannedAt.UTC(), received)
	if err != nil {
		return ScanResult{}, err
	}
	if !inserted {
		// Permintaan lain dengan client_scan_id sama menang lebih dulu.
		res, found, err := s.replay(ctx, s.Pool, dev.ID, csid)
		if err == nil && !found {
			err = errors.New("scan pemenang balapan replay tidak ditemukan")
		}
		return res, err
	}
	if entry == EntryShortCode && s.ManualFailures != nil && isManualFailure(strings.ToLower(res.Result)) {
		s.ManualFailures.Record(dev.ID, received)
	}
	return res, nil
}

// Checkin mencatat check-in manual dari panel core (entry_method=manual).
// Idempoten lewat status pass: pass yang sudah dipakai menghasilkan
// ALREADY_RECORDED/DUPLIKAT.
func (s *Service) Checkin(ctx context.Context, ticketRef string, in CheckinInput) (ScanResult, error) {
	ref, ok := NormalizeUUID(ticketRef)
	if !ok {
		return ScanResult{}, notFound("Pass tidak ditemukan.")
	}
	var fields []FieldError
	if n := len([]rune(strings.TrimSpace(in.Reason))); n < 5 || n > 200 {
		fields = append(fields, FieldError{"reason", "Wajib 5 sampai 200 karakter."})
	}
	label := PanelLabel
	if in.ActorLabel != nil && strings.TrimSpace(*in.ActorLabel) != "" {
		label = strings.TrimSpace(*in.ActorLabel)
		if len([]rune(label)) > 80 {
			fields = append(fields, FieldError{"actor_label", "Maksimal 80 karakter."})
		}
	}
	if len(fields) > 0 {
		return ScanResult{}, badRequest(fields...)
	}
	p, err := loadPassInfo(ctx, s.Pool, lookup{"ticket_ref", ref})
	if err != nil {
		return ScanResult{}, err
	}
	if p == nil {
		return ScanResult{}, notFound("Pass tidak ditemukan.")
	}
	received := s.now()
	scannedAt := received
	if in.ScannedAt != nil && !in.ScannedAt.IsZero() {
		scannedAt = in.ScannedAt.UTC()
	}
	csid, err := randomUUID()
	if err != nil {
		return ScanResult{}, err
	}
	sc := scanner{label: label, eventRef: p.eventRef}
	res, _, err := s.record(ctx, sc, &lookup{"ticket_ref", ref}, EntryManual, csid, scannedAt, received)
	if err != nil {
		return ScanResult{}, err
	}
	if res.Result == strings.ToUpper(ResultValid) {
		reason := "manual_checkin"
		res.Reason = &reason
	}
	return res, nil
}

// record menjalankan satu transaksi pemindaian: UPDATE bersyarat, klasifikasi,
// INSERT scans (ON CONFLICT DO NOTHING), dan antrean webhook. inserted=false
// berarti (device_id, client_scan_id) sudah ada; transaksi dibatalkan.
func (s *Service) record(ctx context.Context, sc scanner, l *lookup, entry, csid string, scannedAt, received time.Time) (ScanResult, bool, error) {
	eff := EffectiveTime(scannedAt, received)
	var res ScanResult
	inserted := false
	errConflict := errors.New("replay conflict")
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		row := scanRow{
			clientScanID: csid, deviceID: sc.deviceID, eventRef: sc.eventRef, entryMethod: entry,
			scannedAt: eff, receivedAt: received, deviceLabel: sc.label,
		}
		var p *passInfo
		if l == nil {
			row.result = ResultInvalidFormat
			reason := "bad_format"
			row.reason = &reason
		} else {
			decided := false
			for attempt := 0; attempt < 3 && !decided; attempt++ {
				var ticketRef string
				err := tx.QueryRow(ctx, `
					UPDATE passes SET status = 'used', used_at = $2, used_by_device = $3, updated_at = $4
					WHERE `+l.col+` = $1 AND event_ref = $5 AND status = 'active'
					  AND valid_from <= $2 AND valid_until > $2
					RETURNING ticket_ref`, l.value, eff, sc.deviceID, received, sc.eventRef).Scan(&ticketRef)
				if err == nil {
					row.result = ResultValid
					row.passID = &ticketRef
					decided = true
					break
				}
				if !errors.Is(err, pgx.ErrNoRows) {
					return fmt.Errorf("tandai pass: %w", err)
				}
				if p, err = loadPassInfo(ctx, tx, *l); err != nil {
					return err
				}
				result, reason, ok := classify(p, sc, eff)
				if !ok {
					continue
				}
				row.result, row.reason = result, &reason
				if p != nil {
					ref := p.ticketRef
					row.passID = &ref
				}
				decided = true
			}
			if !decided {
				row.result = ResultTidakDikenal
				reason := "conflict"
				row.reason = &reason
			}
		}

		err := tx.QueryRow(ctx, `
			INSERT INTO scans (device_id, client_scan_id, pass_id, event_ref, result, reason, entry_method, scanned_at, received_at, device_label)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (device_id, client_scan_id) DO NOTHING
			RETURNING id::text`,
			row.deviceID, row.clientScanID, row.passID, row.eventRef, row.result, row.reason, row.entryMethod,
			row.scannedAt, row.receivedAt, row.deviceLabel).Scan(&row.id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errConflict
		}
		if err != nil {
			return fmt.Errorf("simpan scan: %w", err)
		}
		if row.result == ResultValid {
			// Muat ulang untuk label/waktu pemakaian pertama (pass baru saja dipakai).
			if p, err = loadPassInfo(ctx, tx, lookup{"ticket_ref", *row.passID}); err != nil {
				return err
			}
		}
		if err := enqueueWebhook(ctx, tx, row, received); err != nil {
			return err
		}
		res = buildResult(row, p, false)
		inserted = true
		return nil
	})
	if errors.Is(err, errConflict) {
		return ScanResult{}, false, nil
	}
	if err != nil {
		return ScanResult{}, false, err
	}
	if s.OnScan != nil {
		s.OnScan()
	}
	return res, inserted, nil
}

// webhookEvent adalah payload WebhookEvent di kontrak.
type webhookEvent struct {
	Type      string      `json:"type"`
	Timestamp time.Time   `json:"timestamp"`
	Data      webhookData `json:"data"`
}

type webhookData struct {
	TicketRef    *string   `json:"ticket_ref"`
	ScanID       string    `json:"scan_id"`
	ClientScanID string    `json:"client_scan_id"`
	EventRef     string    `json:"event_ref"`
	ScannedAt    time.Time `json:"scanned_at"`
	ReceivedAt   time.Time `json:"received_at"`
	DeviceLabel  string    `json:"device_label"`
	EntryMethod  string    `json:"entry_method"`
	Result       string    `json:"result"`
	Reason       *string   `json:"reason"`
}

// enqueueWebhook menaruh scan.accepted/scan.rejected ke antrean untuk setiap
// klien aktif, di transaksi yang sama dengan scan.
func enqueueWebhook(ctx context.Context, tx pgx.Tx, r scanRow, now time.Time) error {
	typ := EventScanRejected
	if r.result == ResultValid {
		typ = EventScanAccepted
	}
	body, err := json.Marshal(webhookEvent{
		Type: typ, Timestamp: now.UTC(),
		Data: webhookData{
			TicketRef: r.passID, ScanID: r.id, ClientScanID: r.clientScanID, EventRef: r.eventRef,
			ScannedAt: r.scannedAt.UTC(), ReceivedAt: r.receivedAt.UTC(), DeviceLabel: r.deviceLabel,
			EntryMethod: r.entryMethod, Result: strings.ToUpper(r.result), Reason: r.reason,
		},
	})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO webhook_deliveries (webhook_id, client_id, scan_id, event_type, payload, next_attempt_at, created_at, updated_at)
		SELECT 'msg_' || replace(gen_random_uuid()::text, '-', ''), c.id, $1, $2, $3::jsonb, $4, $4, $4
		FROM clients c WHERE c.revoked_at IS NULL`, r.id, typ, string(body), now); err != nil {
		return fmt.Errorf("antrekan webhook: %w", err)
	}
	return nil
}

// RecentScans mengembalikan pemindaian terbaru untuk satu event.
func (s *Service) RecentScans(ctx context.Context, eventRef string, limit int) ([]RecentScan, error) {
	ev, ok := NormalizeUUID(eventRef)
	if !ok {
		return nil, badRequest(FieldError{"event_ref", "Wajib UUID."})
	}
	limit = clampLimit(limit, 50, 200)
	rows, err := s.Pool.Query(ctx, `SELECT `+scanRowColumns+` FROM scans
		WHERE event_ref = $1 ORDER BY received_at DESC, id DESC LIMIT $2`, ev, limit)
	if err != nil {
		return nil, fmt.Errorf("daftar scan: %w", err)
	}
	defer rows.Close()
	out := []RecentScan{}
	for rows.Next() {
		r, err := scanScanRow(rows)
		if err != nil {
			return nil, fmt.Errorf("baca scan: %w", err)
		}
		dev := NilUUID
		if r.deviceID != nil {
			dev = *r.deviceID
		}
		out = append(out, RecentScan{
			ScanID: r.id, TicketRef: r.passID, EventRef: r.eventRef, DeviceID: dev, DeviceLabel: r.deviceLabel,
			Result: strings.ToUpper(r.result), Reason: r.reason, EntryMethod: r.entryMethod,
			ScannedAt: r.scannedAt.UTC(), ReceivedAt: r.receivedAt.UTC(),
		})
	}
	return out, rows.Err()
}
