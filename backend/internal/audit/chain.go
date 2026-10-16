// Package audit menulis jejak audit tamper-evident berupa rantai HMAC
// (docs/spec/plan-delta.md §8). Setiap baris memuat prev_mac (MAC baris
// sebelumnya) dan mac = HMAC-SHA256(AUDIT_HMAC_KEY[kid], canonicalPayload).
// Serialisasi lewat baris tunggal audit_head; flush dilakukan db.InTx sebagai
// pernyataan terakhir sebelum COMMIT.
package audit

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"
)

// GenesisMAC adalah prev_mac baris pertama (32 byte nol, sama dengan baris awal audit_head).
var GenesisMAC = make([]byte, sha256.Size)

// Entry adalah satu kejadian audit dari kode domain. request_id,
// correlation_id, dan IP diambil dari context (reqctx), bukan dari sini.
type Entry struct {
	ActorType     string
	ActorID       string
	SourceSystem  string // core|tripay|absensi|google-oidc|smtp|panel|seed|worker:<nama>
	Action        string
	EntityType    string
	EntityID      string
	SubjectUserID *uuid.UUID
	OrgID         *uuid.UUID
	EventID       *uuid.UUID
	Details       map[string]any // hanya ID/nama field, tanpa PII
}

// Row adalah representasi satu baris audit_log. Kolom nullable disimpan
// sebagai "" di Go dan NULL di database.
type Row struct {
	Seq           int64
	TS            time.Time
	Kid           string
	ActorType     string
	ActorID       string
	SourceSystem  string
	Action        string
	EntityType    string
	EntityID      string
	SubjectUserID string
	OrgID         string
	EventID       string
	RequestID     string
	CorrelationID string
	IPTrunc       string
	DetailsText   string
	PrevMAC       []byte
	MAC           []byte
}

// Keyring memuat kunci HMAC per kid; kunci pertama dipakai menandatangani.
type Keyring struct {
	signKid string
	keys    map[string][]byte
}

// MinKeyLen adalah panjang minimum kunci HMAC (byte).
const MinKeyLen = 32

// ParseKeys mengurai AUDIT_HMAC_KEY berformat "kid:hex,kid2:hex". Bentuk
// tanpa kid ("hex") diberi kid "k1". Nilai yang bukan hex dipakai apa adanya.
// Pesan error tidak pernah memuat nilai kunci.
func ParseKeys(spec string) (*Keyring, error) {
	kr := &Keyring{keys: map[string][]byte{}}
	for i, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kid, val, ok := strings.Cut(part, ":")
		if !ok {
			kid, val = fmt.Sprintf("k%d", i+1), part
		}
		kid = strings.TrimSpace(kid)
		val = strings.TrimSpace(val)
		key, err := hex.DecodeString(val)
		if err != nil {
			key = []byte(val)
		}
		if kid == "" || len(key) < MinKeyLen {
			return nil, fmt.Errorf("kunci audit ke-%d tidak valid (kid kosong atau < %d byte)", i+1, MinKeyLen)
		}
		if _, dup := kr.keys[kid]; dup {
			return nil, fmt.Errorf("kid audit %q duplikat", kid)
		}
		kr.keys[kid] = key
		if kr.signKid == "" {
			kr.signKid = kid
		}
	}
	if kr.signKid == "" {
		return nil, errors.New("AUDIT_HMAC_KEY kosong")
	}
	return kr, nil
}

// SignKid mengembalikan kid yang dipakai untuk baris baru.
func (k *Keyring) SignKid() string { return k.signKid }

func (k *Keyring) key(kid string) ([]byte, bool) {
	v, ok := k.keys[kid]
	return v, ok
}

// canonicalPayload adalah SATU-SATUNYA serialisasi yang di-MAC, dipakai saat
// append maupun verify. Urutan elemen dikunci oleh plan-delta §8(3).
func canonicalPayload(r Row) ([]byte, error) {
	return json.Marshal([]any{
		r.Seq,
		r.TS.UnixMicro(),
		r.ActorType,
		r.ActorID,
		r.SourceSystem,
		r.Action,
		r.EntityType,
		r.EntityID,
		r.SubjectUserID,
		r.OrgID,
		r.EventID,
		r.RequestID,
		r.IPTrunc,
		r.DetailsText,
		hex.EncodeToString(r.PrevMAC),
	})
}

// computeMAC menghitung MAC baris dengan kunci sesuai r.Kid.
func (k *Keyring) computeMAC(r Row) ([]byte, error) {
	key, ok := k.key(r.Kid)
	if !ok {
		return nil, fmt.Errorf("kid audit %q tidak dikenal", r.Kid)
	}
	payload, err := canonicalPayload(r)
	if err != nil {
		return nil, err
	}
	m := hmac.New(sha256.New, key)
	m.Write(payload)
	return m.Sum(nil), nil
}

// canonicalDetails menyerialisasi Details dengan urutan kunci stabil
// (encoding/json mengurutkan kunci map). nil menjadi "{}".
func canonicalDetails(d map[string]any) (string, error) {
	if len(d) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(d)
	if err != nil {
		return "", fmt.Errorf("details audit tidak bisa diserialisasi: %w", err)
	}
	return string(b), nil
}

func uuidStr(u *uuid.UUID) string {
	if u == nil {
		return ""
	}
	return u.String()
}

// sealRows mengisi Seq, PrevMAC, Kid, dan MAC untuk baris berurutan mulai
// startSeq dengan prev sebagai MAC ekor saat ini.
func (k *Keyring) sealRows(rows []Row, startSeq int64, prev []byte) error {
	for i := range rows {
		rows[i].Seq = startSeq + int64(i)
		rows[i].Kid = k.signKid
		rows[i].PrevMAC = bytes.Clone(prev)
		mac, err := k.computeMAC(rows[i])
		if err != nil {
			return err
		}
		rows[i].MAC = mac
		prev = mac
	}
	return nil
}

// ChainResult adalah hasil verifikasi rantai baris (tanpa checkpoint).
type ChainResult struct {
	ValidUntilSeq  int64 // seq terakhir yang rantainya utuh (0 bila tidak ada)
	FirstBrokenSeq int64 // seq pertama yang rusak/hilang (0 bila utuh)
	LastMAC        []byte
}

// VerifyRows memeriksa rantai baris yang terurut menurut seq mulai 1:
// seq tanpa celah, prev_mac menyambung, dan MAC cocok.
func (k *Keyring) VerifyRows(rows []Row) ChainResult {
	var res ChainResult
	prev := GenesisMAC
	expect := int64(1)
	for _, r := range rows {
		if r.Seq != expect || !hmac.Equal(r.PrevMAC, prev) {
			res.FirstBrokenSeq = expect
			return res
		}
		mac, err := k.computeMAC(r)
		if err != nil || !hmac.Equal(mac, r.MAC) {
			res.FirstBrokenSeq = r.Seq
			return res
		}
		res.ValidUntilSeq = r.Seq
		prev = r.MAC
		expect++
	}
	res.LastMAC = prev
	return res
}
