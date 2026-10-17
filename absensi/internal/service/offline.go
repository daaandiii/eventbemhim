package service

// Paket verifikasi offline untuk pemindai gerbang (BL-61).
//
// Selagi ada sinyal, perangkat mengunduh paket ini lalu memakainya saat
// server tidak terjangkau. Hasil pemeriksaan di HP hanya "lolos offline",
// bukan VALID: pemindaian tetap diantrekan dan diputuskan server lewat POST
// /scans saat sinkron, sehingga duplikat lintas perangkat terlihat di sana.
//
// Paket tanpa data pribadi dan tanpa kode mentah:
//   - code_hash: 64 bit pertama sha256(pass_code) dalam hex, yaitu awalan
//     passes.code_hash. pass_code acak 160 bit, jadi awalan hash tidak bisa
//     dibalik, dan bukan kredensial (server meng-hash kode yang dikirim).
//   - short_tag: 20 bit pertama sha256("absensi-offline-v1:" + event_ref +
//     ":" + short_code) dalam hex. Kode pendek hanya 40 bit; tag 20 bit masih
//     menyisakan sekitar 2^20 kandidat per tag, sehingga paket tidak membuka
//     kode pendek, dan tebakan ke server tetap dibatasi 10 per menit per
//     perangkat. Tag tetap per event (tanpa garam acak per unduhan) agar
//     unduhan berulang tidak menambah informasi.
//   - jendela berlaku (dikelompokkan), status, dan untuk pass terpakai: waktu
//     dan label pemakainya (label perangkat, atau "Panel panitia" untuk
//     check-in manual), sama dengan pesan DUPLIKAT daring.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/daaandiii/eventbemhim/absensi/internal/codes"
)

const (
	// OfflinePackFormat adalah versi format paket; klien menolak format lain.
	OfflinePackFormat = 1
	// OfflinePackMax adalah batas bawaan jumlah pass per paket. Event yang
	// melebihinya tidak mendapat paket sama sekali (gagal tertutup): paket
	// yang dipotong akan membuat tiket sah tampil "tidak ada di daftar".
	OfflinePackMax = 20000
	// CodeOfflinePackTooLarge adalah kode Problem 422 bila batas terlewati.
	CodeOfflinePackTooLarge = "OFFLINE_PACK_TOO_LARGE"
	// offlineTagDomain adalah awalan domain hash kode pendek.
	offlineTagDomain = "absensi-offline-v1:"
)

// OfflinePack adalah balasan GET /scans/offline-pack (skema OfflinePack).
type OfflinePack struct {
	Format      int             `json:"format"`
	EventRef    string          `json:"event_ref"`
	DeviceID    string          `json:"device_id"`
	Version     string          `json:"version"`
	GeneratedAt time.Time       `json:"generated_at"`
	Windows     []OfflineWindow `json:"windows"`
	Passes      []OfflinePass   `json:"passes"`
}

// OfflineWindow adalah satu jendela berlaku; pass merujuk lewat indeksnya
// (umumnya satu event hanya punya satu jendela).
type OfflineWindow struct {
	ValidFrom  time.Time `json:"valid_from"`
	ValidUntil time.Time `json:"valid_until"`
}

// OfflinePass adalah satu pass di paket offline.
type OfflinePass struct {
	CodeHash string     `json:"code_hash"`
	ShortTag string     `json:"short_tag"`
	Window   int        `json:"window"`
	Status   string     `json:"status"`
	UsedAt   *time.Time `json:"used_at,omitempty"`
	UsedBy   *string    `json:"used_by,omitempty"`
}

// OfflineCodeHash mengembalikan 64 bit pertama code_hash (sha256 pass_code)
// dalam hex; kosong bila hash tidak lengkap.
func OfflineCodeHash(codeHash []byte) string {
	if len(codeHash) != sha256.Size {
		return ""
	}
	return hex.EncodeToString(codeHash[:8])
}

// OfflineShortTag mengembalikan tag 20 bit (5 hex) kode pendek kanonik untuk
// satu event. Klien menghitung hash yang sama dari kode yang diketik.
func OfflineShortTag(eventRef, shortCode string) string {
	h := sha256.Sum256([]byte(offlineTagDomain + eventRef + ":" + shortCode))
	return hex.EncodeToString(h[:3])[:5]
}

// offlineRow adalah satu baris pass untuk paket, terurut ticket_ref.
type offlineRow struct {
	codeHash   []byte
	shortCode  string
	status     string
	validFrom  time.Time
	validUntil time.Time
	usedAt     *time.Time
	usedBy     *string // label perangkat pemakai; nil = check-in panel
}

// buildOfflinePack menyusun paket dari baris pass. Versi = 16 hex pertama
// sha256 isi paket (tanpa generated_at), jadi sama selama isinya sama dan
// dipakai sebagai ETag.
func buildOfflinePack(dev Device, rows []offlineRow, now time.Time) (OfflinePack, error) {
	pack := OfflinePack{
		Format: OfflinePackFormat, EventRef: dev.EventRef, DeviceID: dev.ID, GeneratedAt: now.UTC(),
		Windows: []OfflineWindow{}, Passes: make([]OfflinePass, 0, len(rows)),
	}
	windows := map[[2]int64]int{}
	for _, r := range rows {
		code := OfflineCodeHash(r.codeHash)
		short := strings.TrimSpace(r.shortCode)
		if code == "" || !codes.IsShortCode(short) {
			// Tidak mungkin menurut constraint passes_codes_chk; baris seperti
			// ini tidak bisa diperiksa offline sehingga tampil tidak dikenal.
			continue
		}
		switch r.status {
		case PassActive, PassUsed, PassRevoked:
		default:
			continue
		}
		key := [2]int64{r.validFrom.UnixMicro(), r.validUntil.UnixMicro()}
		w, ok := windows[key]
		if !ok {
			w = len(pack.Windows)
			windows[key] = w
			pack.Windows = append(pack.Windows, OfflineWindow{ValidFrom: r.validFrom.UTC(), ValidUntil: r.validUntil.UTC()})
		}
		p := OfflinePass{CodeHash: code, ShortTag: OfflineShortTag(dev.EventRef, short), Window: w, Status: r.status}
		if r.status == PassUsed {
			label := PanelLabel
			if r.usedBy != nil && strings.TrimSpace(*r.usedBy) != "" {
				label = *r.usedBy
			}
			p.UsedAt, p.UsedBy = utcPtr(r.usedAt), &label
		}
		pack.Passes = append(pack.Passes, p)
	}
	sum := sha256.New()
	err := json.NewEncoder(sum).Encode(struct {
		Format   int             `json:"format"`
		EventRef string          `json:"event_ref"`
		Windows  []OfflineWindow `json:"windows"`
		Passes   []OfflinePass   `json:"passes"`
	}{pack.Format, pack.EventRef, pack.Windows, pack.Passes})
	if err != nil {
		return OfflinePack{}, fmt.Errorf("versi paket offline: %w", err)
	}
	pack.Version = hex.EncodeToString(sum.Sum(nil))[:16]
	return pack, nil
}

// OfflinePack menyusun paket verifikasi offline untuk event perangkat. Pass
// erased (tanpa kode) dan pass event lain tidak dimuat. Paket tidak pernah
// dipotong: lebih dari batas dibalas 422 OFFLINE_PACK_TOO_LARGE, dan pemindai
// tetap memakai alur daring.
func (s *Service) OfflinePack(ctx context.Context, dev Device) (OfflinePack, error) {
	limit := s.OfflinePackLimit
	if limit <= 0 {
		limit = OfflinePackMax
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT p.code_hash, p.short_code, p.status, p.valid_from, p.valid_until, p.used_at, NULLIF(d.label, '')
		FROM passes p
		LEFT JOIN devices d ON d.id = p.used_by_device
		WHERE p.event_ref = $1 AND p.status IN ('active', 'used', 'revoked')
		ORDER BY p.ticket_ref
		LIMIT $2`, dev.EventRef, limit+1)
	if err != nil {
		return OfflinePack{}, fmt.Errorf("paket offline: %w", err)
	}
	defer rows.Close()
	var list []offlineRow
	for rows.Next() {
		var r offlineRow
		var short *string
		if err := rows.Scan(&r.codeHash, &short, &r.status, &r.validFrom, &r.validUntil, &r.usedAt, &r.usedBy); err != nil {
			return OfflinePack{}, fmt.Errorf("baca pass paket offline: %w", err)
		}
		if short != nil {
			r.shortCode = *short
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return OfflinePack{}, fmt.Errorf("paket offline: %w", err)
	}
	if len(list) > limit {
		return OfflinePack{}, newErr(http.StatusUnprocessableEntity, CodeOfflinePackTooLarge,
			fmt.Sprintf("Event ini memiliki lebih dari %d tiket, jadi daftar offline tidak dibuat. Pemindai tetap memeriksa tiket lewat server.", limit))
	}
	return buildOfflinePack(dev, list, s.now())
}
