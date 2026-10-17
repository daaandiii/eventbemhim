package journey

import (
	"reflect"
	"testing"
	"time"
)

func TestDeriveTable(t *testing.T) {
	now := time.Date(2026, 10, 17, 3, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	open := Event{Status: "published", StartsAt: now.Add(24 * time.Hour), EndsAt: now.Add(26 * time.Hour), CloseGrace: 2 * time.Hour}
	running := Event{Status: "published", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour), CloseGrace: 2 * time.Hour}
	closed := Event{Status: "closed", StartsAt: now.Add(-5 * time.Hour), EndsAt: now.Add(-3 * time.Hour), CloseGrace: 2 * time.Hour}
	cancelledEv := Event{Status: "cancelled", StartsAt: now.Add(24 * time.Hour), EndsAt: now.Add(26 * time.Hour)}
	pastNotClosed := Event{Status: "published", StartsAt: now.Add(-10 * time.Hour), EndsAt: now.Add(-5 * time.Hour), CloseGrace: 2 * time.Hour}
	regClosedEv := open
	regClosedEv.RegistrationClosesAt = at(-time.Minute)

	confirmed := Reg{Status: "confirmed", ConfirmedAt: at(-30 * time.Second), CreatedAt: now.Add(-time.Hour)}
	confirmedOld := Reg{Status: "confirmed", ConfirmedAt: at(-5 * time.Minute), CreatedAt: now.Add(-time.Hour)}
	pending := Reg{Status: "pending_payment", HoldUntil: at(10 * time.Minute), CreatedAt: now.Add(-5 * time.Minute)}
	pendingLapsed := Reg{Status: "pending_payment", HoldUntil: at(-time.Minute), CreatedAt: now.Add(-20 * time.Minute)}
	issued := &Ticket{Status: "issued", Version: 2, SyncedVersion: 2, IssuedAt: now.Add(-time.Minute)}
	unsynced := &Ticket{Status: "issued", Version: 2, SyncedVersion: 1, IssuedAt: now.Add(-time.Minute)}
	voided := &Ticket{Status: "void", Version: 3, SyncedVersion: 3}
	used := &Ticket{Status: "used", Version: 1, SyncedVersion: 1, UsedAt: at(-time.Minute)}
	unpaid := &Payment{Status: "UNPAID", ExpiresAt: at(40 * time.Minute)}
	expiredPay := &Payment{Status: "EXPIRED", ExpiresAt: at(-time.Hour)}
	att := &Attendance{ScannedAt: now.Add(-time.Minute)}

	tests := []struct {
		name     string
		reg      Reg
		pay      *Payment
		ticket   *Ticket
		att      *Attendance
		cert     *Cert
		ev       Event
		code     Code
		flags    []Flag
		reason   string
		action   ActionKind
		deadline *time.Time
	}{
		{name: "pending tanpa attempt pakai hold", reg: pending, ev: open, code: AwaitingPayment, action: ActionPay, deadline: pending.HoldUntil},
		{name: "pending dengan attempt aktif pakai expires_at", reg: pending, pay: unpaid, ev: open, code: AwaitingPayment, action: ActionPay, deadline: unpaid.ExpiresAt},
		{name: "pending attempt superseded pakai hold", reg: pending, pay: &Payment{Status: "UNPAID", ExpiresAt: at(time.Hour), Superseded: true}, ev: open, code: AwaitingPayment, action: ActionPay, deadline: pending.HoldUntil},
		{name: "pending hold lewat tanpa attempt = expired efektif", reg: pendingLapsed, pay: expiredPay, ev: open, code: Expired, reason: ReasonPaymentExpired, action: ActionRegisterAgain},
		{name: "pending hold lewat tapi attempt masih aktif", reg: pendingLapsed, pay: unpaid, ev: open, code: AwaitingPayment, action: ActionPay, deadline: unpaid.ExpiresAt},
		{name: "pending di event batal", reg: pending, ev: cancelledEv, code: Cancelled, reason: ReasonEventCancelled, action: ActionNone},
		{name: "confirmed tiket belum terbit", reg: confirmed, ev: open, code: TicketPending, action: ActionWaitTicket},
		{name: "confirmed tiket tertunda >120 dtk", reg: confirmedOld, ev: open, code: TicketPending, flags: []Flag{FlagDelayed}, action: ActionWaitTicket},
		{name: "confirmed tiket void dianggap pending", reg: confirmed, ticket: voided, ev: open, code: TicketPending, action: ActionWaitTicket},
		{name: "tiket terbit belum sinkron", reg: confirmed, ticket: unsynced, ev: open, code: TicketIssued, action: ActionShowTicket},
		{name: "tiket terbit siap pindai", reg: confirmed, ticket: issued, ev: running, code: TicketIssued, flags: []Flag{FlagReadyToScan}, action: ActionShowTicket},
		{name: "hadir", reg: confirmed, ticket: issued, att: att, ev: running, code: CheckedIn, action: ActionWaitCertificate},
		{name: "tiket used tanpa baris hadir tetap checked_in", reg: confirmed, ticket: used, ev: running, code: CheckedIn, action: ActionWaitCertificate},
		{name: "sertifikat terbit", reg: confirmed, ticket: used, att: att, cert: &Cert{IssuedAt: now}, ev: closed, code: CertificateIssued, action: ActionDownloadCertificate},
		{name: "sertifikat dicabut kembali ke hadir", reg: confirmed, ticket: used, att: att, cert: &Cert{IssuedAt: now, Revoked: true}, ev: closed, code: CheckedIn, action: ActionWaitCertificate},
		{name: "event ditutup tanpa hadir = absent", reg: confirmed, ticket: issued, ev: closed, code: Absent, action: ActionNone},
		{name: "event lewat grace belum ditutup = absent", reg: confirmed, ticket: issued, ev: pastNotClosed, code: Absent, action: ActionNone},
		{name: "expired masih bisa daftar lagi", reg: Reg{Status: "expired"}, ev: open, code: Expired, reason: ReasonPaymentExpired, action: ActionRegisterAgain},
		{name: "expired jendela tutup", reg: Reg{Status: "expired"}, ev: regClosedEv, code: Expired, reason: ReasonPaymentExpired, action: ActionNone},
		{name: "cancelled oleh user", reg: Reg{Status: "cancelled"}, ev: open, code: Cancelled, reason: ReasonUserCancelled, action: ActionRegisterAgain},
		{name: "cancelled dengan alasan tersimpan", reg: Reg{Status: "cancelled", CancelReason: "user_erased"}, ev: open, code: Cancelled, reason: "user_erased", action: ActionRegisterAgain},
		{name: "cancelled karena event batal", reg: Reg{Status: "cancelled"}, ev: cancelledEv, code: Cancelled, reason: ReasonEventCancelled, action: ActionNone},
		{name: "refunded", reg: Reg{Status: "refunded"}, ev: open, code: Refunded, reason: ReasonRefunded, action: ActionNone},
		{name: "refunded event batal", reg: Reg{Status: "refunded"}, ev: cancelledEv, code: Refunded, reason: ReasonEventCancelled, action: ActionNone},
		// Pembayaran masuk setelah kuota penuh (late_payment_full) atau ganda: bukan "Daftar lagi".
		{name: "expired dengan refund pending tanpa daftar lagi", reg: Reg{Status: "expired", Refund: RefundPending}, ev: open, code: Expired, reason: ReasonRefundPending, action: ActionNone},
		{name: "expired dengan refund selesai boleh daftar lagi", reg: Reg{Status: "expired", Refund: RefundCompleted}, ev: open, code: Expired, reason: ReasonRefundCompleted, action: ActionRegisterAgain},
		{name: "expired refund selesai jendela tutup", reg: Reg{Status: "expired", Refund: RefundCompleted}, ev: regClosedEv, code: Expired, reason: ReasonRefundCompleted, action: ActionNone},
		{name: "expired refund tidak dikembalikan", reg: Reg{Status: "expired", Refund: RefundDeclined}, ev: open, code: Expired, reason: ReasonRefundDeclined, action: ActionNone},
		{name: "cancelled peserta lalu bayar telat", reg: Reg{Status: "cancelled", CancelReason: ReasonUserCancelled, Refund: RefundPending}, ev: open, code: Cancelled, reason: ReasonRefundPending, action: ActionNone},
		{name: "cancelled event batal tetap event_cancelled", reg: Reg{Status: "cancelled", CancelReason: ReasonEventCancelled, Refund: RefundPending}, ev: cancelledEv, code: Cancelled, reason: ReasonEventCancelled, action: ActionNone},
		{name: "cancelled tanpa alasan di event batal dengan refund", reg: Reg{Status: "cancelled", Refund: RefundCompleted}, ev: cancelledEv, code: Cancelled, reason: ReasonEventCancelled, action: ActionNone},
		{name: "confirmed dengan pembayaran ganda tetap tiket", reg: Reg{Status: "confirmed", ConfirmedAt: at(-30 * time.Second), CreatedAt: now.Add(-time.Hour), Refund: RefundPending}, ticket: issued, ev: running, code: TicketIssued, flags: []Flag{FlagReadyToScan}, action: ActionShowTicket},
		// Pembayaran ditahan untuk ditinjau (BL-58): tanpa ajakan membayar/daftar ulang.
		{name: "pending pembayaran ditinjau tanpa ajakan bayar", reg: Reg{Status: "pending_payment", HoldUntil: at(10 * time.Minute), CreatedAt: now.Add(-5 * time.Minute), PaymentUnderReview: true}, pay: unpaid, ev: open, code: AwaitingPayment, reason: ReasonPaymentUnderReview, action: ActionNone},
		{name: "pending hold lewat pembayaran ditinjau bukan expired", reg: Reg{Status: "pending_payment", HoldUntil: at(-time.Minute), CreatedAt: now.Add(-20 * time.Minute), PaymentUnderReview: true}, pay: expiredPay, ev: open, code: AwaitingPayment, reason: ReasonPaymentUnderReview, action: ActionNone},
		{name: "expired pembayaran ditinjau tanpa daftar lagi", reg: Reg{Status: "expired", PaymentUnderReview: true}, ev: open, code: Expired, reason: ReasonPaymentExpired, action: ActionNone},
		{name: "confirmed pembayaran ditinjau tetap tiket", reg: Reg{Status: "confirmed", ConfirmedAt: at(-30 * time.Second), CreatedAt: now.Add(-time.Hour), PaymentUnderReview: true}, ticket: issued, ev: running, code: TicketIssued, flags: []Flag{FlagReadyToScan}, action: ActionShowTicket},
		{name: "refunded mengabaikan ringkasan refund", reg: Reg{Status: "refunded", Refund: RefundCompleted}, ev: open, code: Refunded, reason: ReasonRefunded, action: ActionNone},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Derive(tc.reg, tc.pay, tc.ticket, tc.att, tc.cert, tc.ev, now)
			if got.Code != tc.code {
				t.Fatalf("code = %s, mau %s", got.Code, tc.code)
			}
			wantFlags := tc.flags
			if wantFlags == nil {
				wantFlags = []Flag{}
			}
			if !reflect.DeepEqual(got.Flags, wantFlags) {
				t.Fatalf("flags = %v, mau %v", got.Flags, wantFlags)
			}
			gotReason := ""
			if got.Reason != nil {
				gotReason = *got.Reason
			}
			if gotReason != tc.reason {
				t.Fatalf("reason = %q, mau %q", gotReason, tc.reason)
			}
			if got.NextAction.Kind != tc.action {
				t.Fatalf("next_action = %s, mau %s", got.NextAction.Kind, tc.action)
			}
			if (tc.deadline == nil) != (got.NextAction.DeadlineAt == nil) ||
				(tc.deadline != nil && !tc.deadline.Equal(*got.NextAction.DeadlineAt)) {
				t.Fatalf("deadline = %v, mau %v", got.NextAction.DeadlineAt, tc.deadline)
			}
		})
	}
}

func TestSummarizeRefunds(t *testing.T) {
	cases := []struct {
		in   []string
		want RefundState
	}{
		{nil, RefundNone},
		{[]string{"pending"}, RefundPending},
		{[]string{"completed"}, RefundCompleted},
		{[]string{"completed", "completed"}, RefundCompleted},
		{[]string{"completed", "pending"}, RefundPending},
		{[]string{"declined"}, RefundDeclined},
		{[]string{"completed", "rejected"}, RefundDeclined},
		{[]string{"rejected", "pending"}, RefundPending},
	}
	for _, c := range cases {
		if got := SummarizeRefunds(c.in...); got != c.want {
			t.Errorf("SummarizeRefunds(%v) = %q, mau %q", c.in, got, c.want)
		}
	}
}

func TestDeriveDeterministic(t *testing.T) {
	now := time.Date(2026, 10, 17, 3, 0, 0, 0, time.UTC)
	ev := Event{Status: "published", StartsAt: now.Add(time.Hour), EndsAt: now.Add(2 * time.Hour)}
	reg := Reg{Status: "confirmed", CreatedAt: now.Add(-time.Minute)}
	a := Derive(reg, nil, nil, nil, nil, ev, now)
	b := Derive(reg, nil, nil, nil, nil, ev, now)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("Derive tidak deterministik")
	}
}

func TestFunnelCumulative(t *testing.T) {
	reached := []int{
		Reached("pending_payment", false, false, false, false), // registered
		Reached("expired", false, false, false, false),         // registered
		Reached("confirmed", true, false, false, false),        // paid
		Reached("confirmed", true, true, false, false),         // ticket
		Reached("confirmed", true, true, true, false),          // hadir
		Reached("confirmed", true, true, true, true),           // sertifikat
		Reached("refunded", true, false, false, false),         // paid
		Reached("cancelled", false, true, false, false),        // tiket (gratis lalu batal)
	}
	got := Funnel(reached)
	want := []FunnelStep{
		{MilestoneRegistered, 8},
		{MilestonePaid, 6},
		{MilestoneTicketIssued, 4},
		{MilestoneCheckedIn, 2},
		{MilestoneCertificateIssued, 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("funnel = %+v, mau %+v", got, want)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Count > got[i-1].Count {
			t.Fatalf("funnel tidak monoton di %s", got[i].Milestone)
		}
	}
}
