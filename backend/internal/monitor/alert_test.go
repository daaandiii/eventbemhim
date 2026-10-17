package monitor

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// fakeNotifier mencatat pesan; fail=true membuat Notify gagal.
type fakeNotifier struct {
	mu   sync.Mutex
	fail bool
	msgs []Message
}

func (f *fakeNotifier) Name() string { return "palsu" }

func (f *fakeNotifier) Notify(_ context.Context, m Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("kanal mati")
	}
	f.msgs = append(f.msgs, m)
	return nil
}

func (f *fakeNotifier) take() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.msgs
	f.msgs = nil
	return out
}

var t0 = time.Date(2026, 10, 17, 7, 0, 0, 0, time.UTC) // 14.00 WIB

func newTestAlerter(t *testing.T, ns ...Notifier) *Alerter {
	t.Helper()
	base, err := platform.ParseBaseURL("https://bemhim.contoh.id")
	if err != nil {
		t.Fatal(err)
	}
	return &Alerter{Notifiers: ns, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), AppName: "Eventbemhim", BaseURL: base}
}

// step memproses satu snapshot pada menit ke-min lalu menunggu pengiriman.
func step(a *Alerter, minute float64, stages map[string]int64) {
	at := t0.Add(time.Duration(minute * float64(time.Minute)))
	a.Process(context.Background(), Snapshot{CheckedAt: at, Stages: stages})
	a.Wait()
}

func kinds(m Message) map[string]string {
	out := map[string]string{}
	for _, n := range m.Notices {
		out[n.Stage] = n.Kind
	}
	return out
}

func TestAlerterFlowStageNeedsTwoRounds(t *testing.T) {
	fn := &fakeNotifier{}
	a := newTestAlerter(t, fn)
	step(a, 0, map[string]int64{StageConfirmedNoTicket: 3, StageDLQ: 0})
	if got := fn.take(); len(got) != 0 {
		t.Fatalf("satu putaran stage alur belum boleh alert: %+v", got)
	}
	step(a, 0.5, map[string]int64{StageConfirmedNoTicket: 4, StageDLQ: 0})
	got := fn.take()
	if len(got) != 1 || kinds(got[0])[StageConfirmedNoTicket] != KindFiring || got[0].Status != KindFiring {
		t.Fatalf("putaran kedua harus alert masalah baru: %+v", got)
	}
	if got[0].Notices[0].Value != 4 {
		t.Fatalf("nilai terakhir dipakai: %+v", got[0].Notices)
	}
}

func TestAlerterImmediateStagesAndUnknown(t *testing.T) {
	fn := &fakeNotifier{}
	a := newTestAlerter(t, fn)
	step(a, 0, map[string]int64{StageDLQ: 2, StageWebhookFailed: -1, StageAuditChain: 1, StageEmailProblem: 5})
	got := fn.take()
	if len(got) != 1 {
		t.Fatalf("DLQ/audit/email langsung alert: %+v", got)
	}
	k := kinds(got[0])
	if k[StageDLQ] != KindFiring || k[StageAuditChain] != KindFiring || k[StageEmailProblem] != KindFiring {
		t.Fatalf("stage menetap harus langsung: %v", k)
	}
	if _, ok := k[StageWebhookFailed]; ok {
		t.Fatalf("-1 (tidak bisa diperiksa) harus menunggu dua putaran: %v", k)
	}
	step(a, 0.5, map[string]int64{StageDLQ: 2, StageWebhookFailed: -1, StageAuditChain: 1, StageEmailProblem: 5})
	got = fn.take()
	if len(got) != 1 || len(got[0].Notices) != 1 || got[0].Notices[0].Stage != StageWebhookFailed {
		t.Fatalf("putaran kedua: hanya webhook -1 yang baru (dedupe sisanya): %+v", got)
	}
	if !strings.Contains(got[0].Text, "tidak bisa diperiksa") {
		t.Fatalf("nilai -1 harus ditulis 'tidak bisa diperiksa': %s", got[0].Text)
	}
}

func TestAlerterDedupeRepeatAndResolve(t *testing.T) {
	fn := &fakeNotifier{}
	a := newTestAlerter(t, fn)
	step(a, 0, map[string]int64{StageDLQ: 1})
	if len(fn.take()) != 1 {
		t.Fatal("alert pertama")
	}
	for m := 0.5; m < 30; m += 0.5 {
		step(a, m, map[string]int64{StageDLQ: 1})
	}
	if got := fn.take(); len(got) != 0 {
		t.Fatalf("dedupe 30 menit dilanggar: %d pesan", len(got))
	}
	step(a, 30, map[string]int64{StageDLQ: 7})
	got := fn.take()
	if len(got) != 1 || kinds(got[0])[StageDLQ] != KindRepeat || !strings.Contains(got[0].Text, "Masih bermasalah") ||
		!strings.Contains(got[0].Text, "Pesan di DLQ: 7") {
		t.Fatalf("pengingat setelah 30 menit: %+v", got)
	}
	step(a, 30.5, map[string]int64{StageDLQ: 0})
	if got := fn.take(); len(got) != 0 {
		t.Fatalf("pulih butuh dua putaran sehat: %+v", got)
	}
	step(a, 31, map[string]int64{StageDLQ: 0})
	got = fn.take()
	if len(got) != 1 || kinds(got[0])[StageDLQ] != KindResolved || got[0].Status != KindResolved ||
		!strings.Contains(got[0].Title, "1 pulih") {
		t.Fatalf("pesan pulih: %+v", got)
	}
	step(a, 31.5, map[string]int64{StageDLQ: 0})
	if got := fn.take(); len(got) != 0 {
		t.Fatalf("pulih hanya sekali: %+v", got)
	}
	// Kambuh setelah pulih adalah episode baru: langsung dikabarkan.
	step(a, 32, map[string]int64{StageDLQ: 1})
	if got := fn.take(); len(got) != 1 || kinds(got[0])[StageDLQ] != KindFiring {
		t.Fatalf("kambuh: %+v", got)
	}
}

func TestAlerterFlapDoesNotSpam(t *testing.T) {
	fn := &fakeNotifier{}
	a := newTestAlerter(t, fn)
	// Naik-turun tiap putaran: alert sekali, tidak pernah "pulih" karena sehat tidak dua putaran.
	for i := 0; i < 20; i++ {
		v := int64(i % 2)
		step(a, float64(i)*0.5, map[string]int64{StageDLQ: v})
	}
	if got := fn.take(); len(got) != 1 {
		t.Fatalf("stage naik-turun harus satu alert saja, dapat %d", len(got))
	}
}

func TestAlerterRetriesAfterFailure(t *testing.T) {
	fn := &fakeNotifier{fail: true}
	a := newTestAlerter(t, fn)
	step(a, 0, map[string]int64{StageDLQ: 1})
	fn.mu.Lock()
	fn.fail = false
	fn.mu.Unlock()
	step(a, 0.5, map[string]int64{StageDLQ: 1})
	if got := fn.take(); len(got) != 0 {
		t.Fatalf("masih dalam jeda backoff 1 menit: %+v", got)
	}
	step(a, 1, map[string]int64{StageDLQ: 1})
	got := fn.take()
	if len(got) != 1 || kinds(got[0])[StageDLQ] != KindFiring {
		t.Fatalf("alert yang gagal harus dicoba lagi sebagai masalah baru: %+v", got)
	}
}

func TestAlerterResolvedBeforeDeliveredIsSilent(t *testing.T) {
	fn := &fakeNotifier{fail: true}
	a := newTestAlerter(t, fn)
	step(a, 0, map[string]int64{StageDLQ: 1}) // gagal terkirim
	fn.mu.Lock()
	fn.fail = false
	fn.mu.Unlock()
	step(a, 0.5, map[string]int64{StageDLQ: 0})
	step(a, 1, map[string]int64{StageDLQ: 0})
	step(a, 2, map[string]int64{StageDLQ: 0})
	if got := fn.take(); len(got) != 0 {
		t.Fatalf("masalah yang belum pernah dikabarkan lalu pulih tidak perlu pesan: %+v", got)
	}
}

func TestAlerterNoNotifiersLogsOnly(t *testing.T) {
	a := newTestAlerter(t)
	step(a, 0, map[string]int64{StageDLQ: 1})
	a.mu.Lock()
	told := a.state[StageDLQ].told
	a.mu.Unlock()
	if !told {
		t.Fatal("tanpa kanal, pesan dianggap tersampaikan lewat log (tidak diulang tiap putaran)")
	}
}

func TestAlerterHourlyCap(t *testing.T) {
	fn := &fakeNotifier{}
	a := newTestAlerter(t, fn)
	a.sent = make([]time.Time, maxPerHour)
	for i := range a.sent {
		a.sent[i] = t0.Add(-time.Minute)
	}
	step(a, 0, map[string]int64{StageDLQ: 1})
	if got := fn.take(); len(got) != 0 {
		t.Fatalf("batas per jam: %+v", got)
	}
	step(a, 60, map[string]int64{StageDLQ: 1})
	if got := fn.take(); len(got) != 1 {
		t.Fatalf("setelah jendela satu jam lewat, alert tertunda dikirim: %d", len(got))
	}
}

func TestAlerterMessageContent(t *testing.T) {
	fn := &fakeNotifier{}
	a := newTestAlerter(t, fn)
	step(a, 0, map[string]int64{StageAuditChain: 1, StageEmailProblem: 2, StageOutboxPending: 3})
	step(a, 0.5, map[string]int64{StageAuditChain: 1, StageEmailProblem: 2, StageOutboxPending: 3})
	all := fn.take()
	if len(all) != 2 {
		t.Fatalf("dua pesan (audit+email, lalu outbox): %d", len(all))
	}
	m := all[0]
	for _, want := range []string{
		"Eventbemhim (bemhim.contoh.id): 2 masalah baru",
		"Waktu: Sabtu, 17 Oktober 2026, 14.00 WIB",
		"Masalah baru:",
		"- Rantai audit rusak pada verifikasi terakhir: terdeteksi",
		"- Email gagal atau tertahan dalam 30 menit terakhir: 2",
		"Rincian: https://bemhim.contoh.id/admin/integrasi",
	} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("teks tidak memuat %q:\n%s", want, m.Text)
		}
	}
	if strings.Index(m.Text, "Rantai audit") > strings.Index(m.Text, "Email gagal") {
		t.Error("audit harus di atas email (urutan mendesak)")
	}
	if strings.ContainsAny(m.Text, "\u2014") || strings.Contains(m.Text, "@") {
		t.Errorf("teks tidak boleh memuat em-dash atau alamat email:\n%s", m.Text)
	}
	if m.Title != "Eventbemhim (bemhim.contoh.id): 2 masalah baru" {
		t.Errorf("judul: %q", m.Title)
	}
}
