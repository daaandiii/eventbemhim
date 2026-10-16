package webhooks

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

var (
	secret    = []byte("whsec_c2VjcmV0LXVqaS1rb3JlLWFic2Vuc2k=")
	oldSecret = []byte("secret-lama-masa-rotasi-0123456789")
	body      = []byte(`{"type":"scan.accepted","data":{"scan_id":"s1"}}`)
)

func at(ts int64) func() time.Time { return func() time.Time { return time.Unix(ts, 0) } }

func TestVerifyValidAndRotation(t *testing.T) {
	const ts = int64(1_790_000_000)
	v := Verifier{Secrets: [][]byte{secret, oldSecret}, Now: at(ts)}
	sig := Sign(secret, "msg_1", ts, body)
	if err := v.Verify("msg_1", strconv.FormatInt(ts, 10), sig, body); err != nil {
		t.Fatalf("tanda tangan sah ditolak: %v", err)
	}
	// Mitra merotasi: header berisi dua tanda tangan, salah satunya secret lama.
	two := Sign([]byte("secret-baru-yang-belum-dikenal-core"), "msg_1", ts, body) + " " + Sign(oldSecret, "msg_1", ts, body)
	if err := v.Verify("msg_1", strconv.FormatInt(ts, 10), two, body); err != nil {
		t.Fatalf("rotasi (dua tanda tangan) ditolak: %v", err)
	}
}

func TestVerifyRejects(t *testing.T) {
	const ts = int64(1_790_000_000)
	tsS := strconv.FormatInt(ts, 10)
	v := Verifier{Secrets: [][]byte{secret}, Now: at(ts)}
	good := Sign(secret, "msg_1", ts, body)
	cases := []struct {
		name          string
		id, tsH, sigH string
		body          []byte
		want          error
	}{
		{"body diubah", "msg_1", tsS, good, []byte(strings.Replace(string(body), "s1", "s2", 1)), ErrBadSignature},
		{"id diubah", "msg_2", tsS, good, body, ErrBadSignature},
		{"secret salah", "msg_1", tsS, Sign([]byte("salah-salah-salah-salah-salah-12"), "msg_1", ts, body), body, ErrBadSignature},
		{"versi bukan v1", "msg_1", tsS, strings.Replace(good, "v1,", "v2,", 1), body, ErrBadSignature},
		{"base64 rusak", "msg_1", tsS, "v1,@@@", body, ErrBadSignature},
		{"tanpa id", "", tsS, good, body, ErrMissingHeaders},
		{"tanpa signature", "msg_1", tsS, "", body, ErrMissingHeaders},
		{"timestamp bukan angka", "msg_1", "abc", good, body, ErrBadTimestamp},
	}
	for _, c := range cases {
		if err := v.Verify(c.id, c.tsH, c.sigH, c.body); !errors.Is(err, c.want) {
			t.Errorf("%s: dapat %v, want %v", c.name, err, c.want)
		}
	}
	if err := (Verifier{}).Verify("msg_1", tsS, good, body); !errors.Is(err, ErrNoSecret) {
		t.Errorf("tanpa secret: %v", err)
	}
}

func TestVerifyToleranceAndReplay(t *testing.T) {
	const ts = int64(1_790_000_000)
	tsS := strconv.FormatInt(ts, 10)
	sig := Sign(secret, "msg_1", ts, body)
	for _, d := range []time.Duration{-5 * time.Minute, 0, 5 * time.Minute} {
		v := Verifier{Secrets: [][]byte{secret}, Now: at(ts + int64(d.Seconds()))}
		if err := v.Verify("msg_1", tsS, sig, body); err != nil {
			t.Errorf("selisih %v harus diterima: %v", d, err)
		}
	}
	// Replay pesan lama (> 5 mnt) dengan tanda tangan aslinya ditolak; maju > 5 mnt juga.
	for _, d := range []time.Duration{-6 * time.Minute, 5*time.Minute + time.Second, time.Hour} {
		v := Verifier{Secrets: [][]byte{secret}, Now: at(ts + int64(d.Seconds()))}
		if err := v.Verify("msg_1", tsS, sig, body); !errors.Is(err, ErrTimestampRange) {
			t.Errorf("selisih %v harus ditolak, dapat %v", d, err)
		}
	}
	// Retry mitra: webhook-id sama, timestamp baru, tanda tangan baru -> sah (dedupe di DB).
	ts2 := ts + 600
	v := Verifier{Secrets: [][]byte{secret}, Now: at(ts2)}
	if err := v.Verify("msg_1", strconv.FormatInt(ts2, 10), Sign(secret, "msg_1", ts2, body), body); err != nil {
		t.Fatalf("retry dengan timestamp baru harus sah: %v", err)
	}
	// Mengganti timestamp tanpa menandatangani ulang ditolak.
	if err := v.Verify("msg_1", strconv.FormatInt(ts2, 10), sig, body); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("timestamp diganti tanpa tanda tangan baru harus ditolak: %v", err)
	}
}

func TestSecretsFromEnv(t *testing.T) {
	env := map[string]string{"ABSENSI_WEBHOOK_SECRET": " a ", "ABSENSI_WEBHOOK_SECRET_PREVIOUS": ""}
	got := SecretsFromEnv(func(k string) string { return env[k] })
	if len(got) != 1 || string(got[0]) != "a" {
		t.Fatalf("SecretsFromEnv = %q", got)
	}
}

func TestCheckInvariants(t *testing.T) {
	starts := time.Date(2026, 11, 1, 1, 0, 0, 0, time.UTC)
	base := func() *ticketState {
		return &ticketState{ID: "t", RegID: "r", EventID: "e1", OrgID: "o", UserID: "u", Status: "issued",
			RegStatus: "confirmed", EventStatus: "published", StartsAt: starts, EndsAt: starts.Add(3 * time.Hour),
			GraceSeconds: 7200}
	}
	in := starts.Add(time.Hour)
	scan := "scan-1"
	other := "scan-0"
	attID := "att"
	cases := []struct {
		name string
		mut  func(s *ticketState)
		ref  string
		at   time.Time
		want string
	}{
		{"lolos", nil, "e1", in, ""},
		{"event closed tetap lolos (webhook terlambat)", func(s *ticketState) { s.EventStatus = "closed" }, "e1", in, ""},
		{"event lain", nil, "e2", in, RejectWrongEvent},
		{"tiket void", func(s *ticketState) { s.Status = "void" }, "e1", in, RejectTicketVoid},
		{"registrasi belum confirmed", func(s *ticketState) { s.RegStatus = "refunded" }, "e1", in, RejectNotConfirmed},
		{"event dibatalkan", func(s *ticketState) { s.EventStatus = "cancelled" }, "e1", in, RejectEventNotActive},
		{"sebelum jendela", nil, "e1", starts.Add(-GateOpenBefore - time.Minute), RejectOutsideWindow},
		{"setelah ends_at+grace", nil, "e1", starts.Add(5*time.Hour + time.Minute), RejectOutsideWindow},
		{"di ujung grace", nil, "e1", starts.Add(5 * time.Hour), ""},
		{"sudah hadir lewat scan lain", func(s *ticketState) { s.AttendanceID, s.AttendanceScanID, s.Status = &attID, &other, "used" }, "e1", in, RejectAlreadyAttended},
		{"scan sama (idempoten)", func(s *ticketState) { s.AttendanceID, s.AttendanceScanID, s.Status = &attID, &scan, "used" }, "e1", in, ""},
	}
	for _, c := range cases {
		s := base()
		if c.mut != nil {
			c.mut(s)
		}
		if got := checkInvariants(s, c.ref, scan, c.at); got != c.want {
			t.Errorf("%s: dapat %q, want %q", c.name, got, c.want)
		}
	}
	if got := checkInvariants(nil, "e1", scan, in); got != RejectTicketUnknown {
		t.Errorf("tiket tidak dikenal: %q", got)
	}
}
