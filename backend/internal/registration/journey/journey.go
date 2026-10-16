// Package journey berisi fungsi murni DeriveJourney (docs/PLAN.md §4g): status
// perjalanan peserta dan aksi berikutnya, diturunkan dari baris sumber
// (registrasi, attempt pembayaran, tiket, kehadiran, sertifikat, event) dan
// waktu sekarang. Tidak ada I/O; dipakai /me/registrations, panel, dan view 360.
package journey

import "time"

// Code adalah kode status perjalanan.
type Code string

// Kode perjalanan (enum Journey.code di OpenAPI).
const (
	AwaitingPayment   Code = "awaiting_payment"
	TicketPending     Code = "ticket_pending"
	TicketIssued      Code = "ticket_issued"
	CheckedIn         Code = "checked_in"
	CertificateIssued Code = "certificate_issued"
	Absent            Code = "absent"
	Expired           Code = "expired"
	Cancelled         Code = "cancelled"
	Refunded          Code = "refunded"
)

// Flag adalah penanda tambahan journey.
type Flag string

// Flag journey.
const (
	FlagDelayed     Flag = "delayed"       // ticket_pending > TicketDelay
	FlagReadyToScan Flag = "ready_to_scan" // tiket sudah tersinkron ke gerbang mitra
)

// ActionKind adalah jenis aksi berikutnya untuk peserta.
type ActionKind string

// Jenis aksi berikutnya (enum NextAction.kind).
const (
	ActionPay                 ActionKind = "pay"
	ActionWaitTicket          ActionKind = "wait_ticket"
	ActionShowTicket          ActionKind = "show_ticket"
	ActionWaitCertificate     ActionKind = "wait_certificate"
	ActionDownloadCertificate ActionKind = "download_certificate"
	ActionRegisterAgain       ActionKind = "register_again"
	ActionNone                ActionKind = "none"
)

// Alasan untuk cancelled/expired/refunded.
const (
	ReasonUserCancelled  = "user_cancelled"
	ReasonEventCancelled = "event_cancelled"
	ReasonPaymentExpired = "payment_expired"
	ReasonRefunded       = "payment_refunded"
)

// TicketDelay adalah batas sebelum ticket_pending diberi flag delayed.
const TicketDelay = 120 * time.Second

// Reg adalah potongan baris registrations yang relevan.
type Reg struct {
	Status       string // pending_payment|confirmed|expired|cancelled|refunded
	HoldUntil    *time.Time
	ConfirmedAt  *time.Time
	CancelReason string
	CreatedAt    time.Time
}

// Payment adalah attempt pembayaran aktif/terakhir (nil bila belum ada).
type Payment struct {
	Status     string // CREATING|UNPAID|PAID|EXPIRED|FAILED|CREATE_FAILED|REFUND
	ExpiresAt  *time.Time
	PaidAt     *time.Time
	Superseded bool
}

// Active melaporkan apakah attempt masih bisa dibayar.
func (p *Payment) Active() bool {
	return p != nil && !p.Superseded && (p.Status == "CREATING" || p.Status == "UNPAID")
}

// Ticket adalah potongan baris tickets (nil bila belum terbit).
type Ticket struct {
	Status        string // issued|used|void
	Version       int
	SyncedVersion int
	IssuedAt      time.Time
	UsedAt        *time.Time
}

// ReadyToScan: absensi_synced_version >= version.
func (t *Ticket) ReadyToScan() bool {
	return t != nil && t.Status != "void" && t.SyncedVersion >= t.Version
}

// Attendance adalah kehadiran (nil bila belum hadir).
type Attendance struct {
	ScannedAt time.Time
}

// Cert adalah sertifikat (nil bila belum terbit).
type Cert struct {
	IssuedAt time.Time
	Revoked  bool
}

// Event adalah potongan baris events.
type Event struct {
	Status               string // draft|published|closed|cancelled
	StartsAt             time.Time
	EndsAt               time.Time
	CloseGrace           time.Duration
	RegistrationClosesAt *time.Time
}

// registrationOpen: masih bisa mendaftar ulang (published dan jendela belum lewat).
func (e Event) registrationOpen(now time.Time) bool {
	if e.Status != "published" {
		return false
	}
	closes := e.EndsAt
	if e.RegistrationClosesAt != nil {
		closes = *e.RegistrationClosesAt
	}
	return now.Before(closes)
}

// ended: event sudah ditutup atau lewat ends_at + close_grace.
func (e Event) ended(now time.Time) bool {
	return e.Status == "closed" || now.After(e.EndsAt.Add(e.CloseGrace))
}

// NextAction adalah aksi berikutnya beserta tenggatnya.
type NextAction struct {
	Kind       ActionKind `json:"kind"`
	DeadlineAt *time.Time `json:"deadline_at"`
}

// Journey adalah hasil DeriveJourney (skema Journey di OpenAPI).
type Journey struct {
	Code       Code       `json:"code"`
	Flags      []Flag     `json:"flags"`
	Reason     *string    `json:"reason"`
	NextAction NextAction `json:"next_action"`
}

func str(s string) *string { return &s }

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}

func closedJourney(code Code, reason string, ev Event, now time.Time) Journey {
	j := Journey{Code: code, Flags: []Flag{}, Reason: str(reason), NextAction: NextAction{Kind: ActionNone}}
	if code != Refunded && ev.registrationOpen(now) {
		j.NextAction.Kind = ActionRegisterAgain
	}
	return j
}

// Derive menghitung journey. Murni: hasil hanya bergantung pada argumen.
func Derive(reg Reg, pay *Payment, t *Ticket, att *Attendance, cert *Cert, ev Event, now time.Time) Journey {
	switch reg.Status {
	case "refunded":
		reason := ReasonRefunded
		if ev.Status == "cancelled" {
			reason = ReasonEventCancelled
		}
		return closedJourney(Refunded, reason, ev, now)
	case "cancelled":
		reason := reg.CancelReason
		if reason == "" {
			reason = ReasonUserCancelled
			if ev.Status == "cancelled" {
				reason = ReasonEventCancelled
			}
		}
		return closedJourney(Cancelled, reason, ev, now)
	case "expired":
		return closedJourney(Expired, ReasonPaymentExpired, ev, now)
	case "pending_payment":
		if ev.Status == "cancelled" {
			return closedJourney(Cancelled, ReasonEventCancelled, ev, now)
		}
		deadline := reg.HoldUntil
		if pay.Active() && pay.ExpiresAt != nil {
			deadline = pay.ExpiresAt
		}
		// Hold lewat tanpa attempt aktif: secara efektif kedaluwarsa (sweeper menyusul).
		if !pay.Active() && reg.HoldUntil != nil && !now.Before(*reg.HoldUntil) {
			return closedJourney(Expired, ReasonPaymentExpired, ev, now)
		}
		return Journey{Code: AwaitingPayment, Flags: []Flag{}, NextAction: NextAction{Kind: ActionPay, DeadlineAt: utc(deadline)}}
	}

	// confirmed
	if cert != nil && !cert.Revoked {
		return Journey{Code: CertificateIssued, Flags: []Flag{}, NextAction: NextAction{Kind: ActionDownloadCertificate}}
	}
	if att != nil || (t != nil && t.Status == "used") {
		return Journey{Code: CheckedIn, Flags: []Flag{}, NextAction: NextAction{Kind: ActionWaitCertificate}}
	}
	if ev.ended(now) {
		return Journey{Code: Absent, Flags: []Flag{}, NextAction: NextAction{Kind: ActionNone}}
	}
	if t == nil || t.Status == "void" {
		j := Journey{Code: TicketPending, Flags: []Flag{}, NextAction: NextAction{Kind: ActionWaitTicket}}
		since := reg.CreatedAt
		if reg.ConfirmedAt != nil {
			since = *reg.ConfirmedAt
		} else if pay != nil && pay.PaidAt != nil {
			since = *pay.PaidAt
		}
		if now.Sub(since) > TicketDelay {
			j.Flags = append(j.Flags, FlagDelayed)
		}
		return j
	}
	j := Journey{Code: TicketIssued, Flags: []Flag{}, NextAction: NextAction{Kind: ActionShowTicket}}
	if t.ReadyToScan() {
		j.Flags = append(j.Flags, FlagReadyToScan)
	}
	return j
}

// Milestone funnel kumulatif (DashboardSummary.funnel).
type Milestone string

// Milestone funnel berurutan.
const (
	MilestoneRegistered        Milestone = "registered"
	MilestonePaid              Milestone = "paid"
	MilestoneTicketIssued      Milestone = "ticket_issued"
	MilestoneCheckedIn         Milestone = "checked_in"
	MilestoneCertificateIssued Milestone = "certificate_issued"
)

// Milestones adalah urutan funnel.
var Milestones = []Milestone{MilestoneRegistered, MilestonePaid, MilestoneTicketIssued, MilestoneCheckedIn, MilestoneCertificateIssued}

// Reached mengembalikan indeks milestone tertinggi yang pernah dicapai satu
// registrasi (0 = registered). Kumulatif: tahap lebih lanjut menyiratkan
// tahap sebelumnya (mis. sertifikat menyiratkan hadir dan tiket).
func Reached(regStatus string, confirmedEver, hasTicket, attended, hasCert bool) int {
	switch {
	case hasCert:
		return 4
	case attended:
		return 3
	case hasTicket:
		return 2
	case confirmedEver || regStatus == "confirmed" || regStatus == "refunded":
		return 1
	}
	return 0
}

// FunnelStep adalah satu baris funnel.
type FunnelStep struct {
	Milestone Milestone `json:"milestone"`
	Count     int       `json:"count"`
}

// Funnel menghitung jumlah kumulatif per milestone dari indeks Reached.
func Funnel(reached []int) []FunnelStep {
	out := make([]FunnelStep, len(Milestones))
	for i, m := range Milestones {
		out[i] = FunnelStep{Milestone: m}
	}
	for _, r := range reached {
		for i := 0; i <= r && i < len(out); i++ {
			out[i].Count++
		}
	}
	return out
}
