package monitor

import (
	"context"
	"log/slog"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Jenis baris alert per stage.
const (
	KindFiring   = "firing"   // masalah baru
	KindRepeat   = "repeat"   // masih bermasalah (pengingat)
	KindResolved = "resolved" // pulih
)

const (
	// RepeatInterval adalah jendela dedupe: stage yang sudah dikabarkan tidak
	// dikirim lagi sebelum 30 menit; setelah itu dikirim sebagai pengingat
	// selama masih bermasalah.
	RepeatInterval = 30 * time.Minute
	// slowRounds: stage alur, dan stage apa pun yang bernilai -1 (tidak bisa
	// diperiksa), baru dianggap bermasalah setelah dua putaran berturut-turut.
	slowRounds = 2
	// resolveRounds: stage dianggap pulih setelah sehat dua putaran berturut-turut
	// (histeresis agar stage yang naik-turun tidak membanjiri kanal).
	resolveRounds = 2
	// maxPerHour adalah batas pengaman pesan per jam; kelebihannya ditunda
	// (status terakhir dikirim saat kuota jam itu longgar), bukan dibuang.
	maxPerHour = 20
	// Jeda kirim ulang setelah semua kanal gagal (berlipat dua sampai maksimum).
	minBackoff = time.Minute
	maxBackoff = 10 * time.Minute
	// notifyTimeout membatasi satu kanal per pesan.
	notifyTimeout = 45 * time.Second
)

// immediateStages adalah kondisi menetap (bukan transien) yang langsung dikabarkan
// pada putaran pertama bernilai > 0. Stage alur lain menunggu dua putaran.
var immediateStages = map[string]bool{
	StageDLQ: true, StageWebhookFailed: true, StageAuditChain: true, StageEmailProblem: true,
}

// stageOrder mengurutkan baris pesan dari yang paling mendesak.
var stageOrder = []string{
	StageAuditChain, StageDLQ, StageConfirmedNoTicket, StageTicketUnsynced, StageWebhookFailed,
	StageEmailProblem, StageOutboxPending, StagePaymentCreating, StageUnpaidOverdue, StageCertificateMissing,
}

// StageLabels adalah label Indonesia per stage (selaras dengan panel Integrasi).
var StageLabels = map[string]string{
	StageConfirmedNoTicket:  "Pendaftaran terkonfirmasi tanpa tiket lebih dari 2 menit",
	StageTicketUnsynced:     "Tiket belum tersinkron ke gerbang lebih dari 5 menit",
	StagePaymentCreating:    "Pembayaran tertahan di CREATING lebih dari 5 menit",
	StageUnpaidOverdue:      "Pembayaran UNPAID melewati batas waktu",
	StageCertificateMissing: "Peserta hadir tanpa sertifikat lebih dari 10 menit setelah event ditutup",
	StageOutboxPending:      "Event outbox belum terkirim lebih dari 1 menit",
	StageDLQ:                "Pesan di DLQ",
	StageWebhookFailed:      "Webhook mitra absensi yang gagal",
	StageEmailProblem:       "Email gagal atau tertahan dalam 30 menit terakhir",
	StageAuditChain:         "Rantai audit rusak pada verifikasi terakhir",
}

// Notice adalah satu baris alert. Isinya hanya nama stage dan angka (tanpa PII).
type Notice struct {
	Stage string `json:"stage"`
	Label string `json:"label"`
	Kind  string `json:"state"` // firing | repeat | resolved
	Value int64  `json:"value"` // -1 = tidak bisa diperiksa
}

// Message adalah satu pesan alert: gabungan semua baris dari satu putaran.
type Message struct {
	Title   string
	Text    string
	Status  string // firing (ada masalah) | resolved (semua baris pulih)
	At      time.Time
	Notices []Notice
}

// Notifier mengirim satu pesan ke satu kanal. Galat tidak boleh memuat URL
// rahasia atau alamat email.
type Notifier interface {
	Name() string
	Notify(ctx context.Context, m Message) error
}

// alertState adalah status histeresis satu stage.
type alertState struct {
	bad, good int       // putaran berturut-turut bermasalah / sehat
	firing    bool      // kondisi setelah histeresis
	told      bool      // kondisi terakhir yang berhasil dikabarkan (firing)
	toldAt    time.Time // waktu terakhir dikabarkan firing/pengingat
	value     int64     // nilai terakhir
}

// Alerter mengubah snapshot monitor menjadi pesan alert: masalah baru (setelah
// histeresis), pengingat tiap RepeatInterval, dan pesan pulih. Status hanya di
// memori: restart worker paling banyak mengirim ulang satu alert per masalah.
type Alerter struct {
	Notifiers []Notifier // kosong = hanya dicatat di log
	Log       *slog.Logger
	AppName   string
	BaseURL   platform.BaseURL

	mu        sync.Mutex
	state     map[string]*alertState
	busy      bool
	retryAt   time.Time
	backoff   time.Duration
	sent      []time.Time
	cappedLog time.Time
	wg        sync.WaitGroup
}

func (a *Alerter) log() *slog.Logger {
	if a.Log == nil {
		return slog.Default()
	}
	return a.Log
}

// observe memperbarui histeresis per stage dari snapshot (dipanggil dengan mu terkunci).
func (a *Alerter) observe(snap Snapshot) {
	if a.state == nil {
		a.state = map[string]*alertState{}
	}
	for stage, n := range snap.Stages {
		st := a.state[stage]
		if st == nil {
			st = &alertState{}
			a.state[stage] = st
		}
		st.value = n
		if n == 0 {
			st.good++
			st.bad = 0
			if st.firing && st.good >= resolveRounds {
				st.firing = false
			}
			continue
		}
		st.bad++
		st.good = 0
		need := slowRounds
		if n > 0 && immediateStages[stage] {
			need = 1
		}
		if !st.firing && st.bad >= need {
			st.firing = true
		}
	}
}

// pending membandingkan kondisi terkini dengan yang terakhir dikabarkan.
func (a *Alerter) pending(now time.Time) []Notice {
	var out []Notice
	for stage, st := range a.state {
		kind := ""
		switch {
		case st.firing && !st.told:
			kind = KindFiring
		case st.firing && now.Sub(st.toldAt) >= RepeatInterval:
			kind = KindRepeat
		case !st.firing && st.told:
			kind = KindResolved
		}
		if kind != "" {
			out = append(out, Notice{Stage: stage, Label: stageLabel(stage), Kind: kind, Value: st.value})
		}
	}
	sortNotices(out)
	return out
}

// markTold mencatat baris yang berhasil dikabarkan (dipanggil dengan mu terkunci).
func (a *Alerter) markTold(ns []Notice, at time.Time) {
	for _, n := range ns {
		st := a.state[n.Stage]
		if st == nil {
			continue
		}
		if n.Kind == KindResolved {
			st.told = false
			continue
		}
		st.told, st.toldAt = true, at
	}
}

// capped melaporkan apakah batas pesan per jam sudah tercapai (mu terkunci).
func (a *Alerter) capped(now time.Time) bool {
	keep := a.sent[:0]
	for _, t := range a.sent {
		if now.Sub(t) < time.Hour {
			keep = append(keep, t)
		}
	}
	a.sent = keep
	return len(a.sent) >= maxPerHour
}

// Process mencatat snapshot lalu, bila ada yang perlu dikabarkan, mengirim satu
// pesan gabungan di goroutine terpisah agar putaran monitor tidak tertahan kanal
// yang lambat. Satu pengiriman berjalan pada satu waktu; bila semua kanal gagal,
// baris yang sama dicoba lagi pada putaran berikutnya setelah jeda backoff.
func (a *Alerter) Process(ctx context.Context, snap Snapshot) {
	now := snap.CheckedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	a.mu.Lock()
	a.observe(snap)
	if a.busy || now.Before(a.retryAt) {
		a.mu.Unlock()
		return
	}
	notices := a.pending(now)
	if len(notices) == 0 {
		a.mu.Unlock()
		return
	}
	if a.capped(now) {
		if now.Sub(a.cappedLog) >= 10*time.Minute {
			a.cappedLog = now
			a.log().Warn("alert monitor ditunda: batas pesan per jam tercapai", slog.Int("batas", maxPerHour))
		}
		a.mu.Unlock()
		return
	}
	a.busy = true
	a.mu.Unlock()

	msg := a.compose(notices, now)
	a.logMessage(msg)
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		ok := a.deliver(ctx, msg)
		a.mu.Lock()
		defer a.mu.Unlock()
		a.busy = false
		if !ok {
			a.backoff = min(max(2*a.backoff, minBackoff), maxBackoff)
			a.retryAt = now.Add(a.backoff)
			return
		}
		a.backoff, a.retryAt = 0, time.Time{}
		a.sent = append(a.sent, now)
		a.markTold(msg.Notices, now)
	}()
}

// Wait menunggu pengiriman yang sedang berjalan selesai.
func (a *Alerter) Wait() { a.wg.Wait() }

// deliver mengirim ke semua kanal; sukses bila minimal satu kanal berhasil
// (atau tidak ada kanal sama sekali: pesan cukup tercatat di log).
func (a *Alerter) deliver(ctx context.Context, m Message) bool {
	if len(a.Notifiers) == 0 {
		return true
	}
	ok := false
	for _, n := range a.Notifiers {
		cctx, cancel := context.WithTimeout(ctx, notifyTimeout)
		err := n.Notify(cctx, m)
		cancel()
		if err != nil {
			a.log().Warn("kirim alert gagal", slog.String("kanal", n.Name()), slog.String("error", err.Error()))
			continue
		}
		ok = true
	}
	return ok
}

// logMessage mencatat ringkasan pesan (hanya nama stage).
func (a *Alerter) logMessage(m Message) {
	byKind := map[string][]string{}
	for _, n := range m.Notices {
		byKind[n.Kind] = append(byKind[n.Kind], n.Stage)
	}
	level := slog.LevelWarn
	if m.Status == KindResolved {
		level = slog.LevelInfo
	}
	a.log().Log(context.Background(), level, "alert monitor",
		slog.Any("baru", byKind[KindFiring]), slog.Any("masih", byKind[KindRepeat]),
		slog.Any("pulih", byKind[KindResolved]), slog.Int("kanal", len(a.Notifiers)))
}

// origin adalah identitas lingkungan di judul: "Eventbemhim (bemhim.dandi.biz.id)".
func (a *Alerter) origin() string {
	name := strings.TrimSpace(a.AppName)
	if name == "" {
		name = "Eventbemhim"
	}
	if u, err := url.Parse(a.BaseURL.String()); err == nil && u.Hostname() != "" {
		name += " (" + u.Hostname() + ")"
	}
	return name
}

// compose menyusun judul dan teks pesan (bahasa Indonesia, waktu WIB).
func (a *Alerter) compose(ns []Notice, at time.Time) Message {
	count := map[string]int{}
	for _, n := range ns {
		count[n.Kind]++
	}
	var parts []string
	if c := count[KindFiring]; c > 0 {
		parts = append(parts, strconv.Itoa(c)+" masalah baru")
	}
	if c := count[KindRepeat]; c > 0 {
		parts = append(parts, strconv.Itoa(c)+" masih bermasalah")
	}
	if c := count[KindResolved]; c > 0 {
		parts = append(parts, strconv.Itoa(c)+" pulih")
	}
	status := KindFiring
	if count[KindFiring]+count[KindRepeat] == 0 {
		status = KindResolved
	}
	title := a.origin() + ": " + strings.Join(parts, ", ")

	var b strings.Builder
	b.WriteString(title + "\n")
	b.WriteString("Waktu: " + idfmt.TanggalJam(at) + "\n")
	section := func(head, kind string) {
		first := true
		for _, n := range ns {
			if n.Kind != kind {
				continue
			}
			if first {
				b.WriteString("\n" + head + "\n")
				first = false
			}
			if kind == KindResolved {
				b.WriteString("- " + n.Label + "\n")
				continue
			}
			b.WriteString("- " + n.Label + ": " + formatValue(n.Stage, n.Value) + "\n")
		}
	}
	section("Masalah baru:", KindFiring)
	section("Masih bermasalah (pengingat tiap 30 menit):", KindRepeat)
	section("Pulih:", KindResolved)
	if base := a.BaseURL.String(); base != "" {
		b.WriteString("\nRincian: " + a.BaseURL.Abs("/admin/integrasi") + "\n")
	}
	return Message{Title: title, Text: b.String(), Status: status, At: at.UTC(), Notices: ns}
}

func formatValue(stage string, v int64) string {
	switch {
	case v < 0:
		return "tidak bisa diperiksa"
	case stage == StageAuditChain:
		return "terdeteksi"
	}
	return strconv.FormatInt(v, 10)
}

func stageLabel(stage string) string {
	if l, ok := StageLabels[stage]; ok {
		return l
	}
	return stage
}

// sortNotices: urut stageOrder, stage tak dikenal alfabetis di akhir.
func sortNotices(ns []Notice) {
	rank := func(s string) int {
		if i := slices.Index(stageOrder, s); i >= 0 {
			return i
		}
		return len(stageOrder)
	}
	sort.SliceStable(ns, func(i, j int) bool {
		ri, rj := rank(ns[i].Stage), rank(ns[j].Stage)
		if ri != rj {
			return ri < rj
		}
		return ns[i].Stage < ns[j].Stage
	})
}
