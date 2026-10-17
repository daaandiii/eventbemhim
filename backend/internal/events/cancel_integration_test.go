//go:build integration

package events

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/absensiclient"
	"github.com/daaandiii/eventbemhim/backend/internal/absensisync"
	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/payment"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
	"github.com/daaandiii/eventbemhim/backend/internal/ticketing"
)

// passRecorder meniru PUT /passes mitra dan menyimpan permintaan terakhir per tiket.
type passRecorder struct {
	mu   sync.Mutex
	last map[string]absensiclient.PassUpsert
}

func (p *passRecorder) PutPass(_ context.Context, ref string, in absensiclient.PassUpsert) (*absensiclient.PassUpsertResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last == nil {
		p.last = map[string]absensiclient.PassUpsert{}
	}
	p.last[ref] = in
	return &absensiclient.PassUpsertResult{}, nil
}

// TestBatalEventDenganPendaftar (BL-25): pembatalan event berpendaftar dengan
// peserta lunas, menunggu bayar, gratis, dan sudah hadir; PAID sesudah batal
// berujung refund event_cancelled; alur PATCH lama tetap kompatibel.
func TestBatalEventDenganPendaftar(t *testing.T) {
	pg := testutil.Start(t)
	ctx := context.Background()
	owner := testutil.Conn(t, pg.OwnerDSN)
	one := func(sql string, args ...any) string {
		t.Helper()
		var v string
		if err := owner.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
		return v
	}
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := owner.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("count: %v\n%s", err, sql)
		}
		return n
	}
	org := one(`INSERT INTO organizations (slug, name, short_code) VALUES ('bem-batal', 'BEM Batal', 'BEMB') RETURNING id::text`)
	other := one(`INSERT INTO organizations (slug, name, short_code) VALUES ('hima-lain', 'HIMA Lain', 'HIML') RETURNING id::text`)
	panitia := one(`INSERT INTO users (email, full_name) VALUES ('panitia@batal.id', 'Panitia Batal') RETURNING id::text`)
	user := func(email string) string {
		return one(`INSERT INTO users (email, full_name) VALUES ($1, 'Peserta Uji') RETURNING id::text`, email)
	}
	event := func(title, status string, price int, startsIn string) string {
		return one(`INSERT INTO events (org_id, title, status, starts_at, ends_at, capacity, price_idr, created_by, published_at)
			VALUES ($1::uuid, $2, $3, now() + $5::interval, now() + $5::interval + interval '4 hour', 50, $4, $6::uuid,
				CASE WHEN $3 = 'published' THEN now() - interval '2 day' END) RETURNING id::text`,
			org, title, status, price, startsIn, panitia)
	}
	reg := func(ev, u, status string, amount int) string {
		return one(`INSERT INTO registrations (event_id, org_id, user_id, status, amount_idr, confirmed_at, hold_until, expired_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, CASE WHEN $4 = 'confirmed' THEN now() END,
				CASE WHEN $4 = 'pending_payment' THEN now() + interval '1 hour' END, CASE WHEN $4 = 'expired' THEN now() END)
			RETURNING id::text`, ev, org, u, status, amount)
	}
	pay := func(r, ev, merchantRef, status string, amount int) string {
		return one(`INSERT INTO payments (registration_id, event_id, org_id, provider, method, merchant_ref, provider_ref, amount, status,
				paid_at, expires_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, 'tripay', 'QRIS', $4, 'T-' || $4, $5, $6,
				CASE WHEN $6 = 'PAID' THEN now() END, now() + interval '1 hour') RETURNING id::text`, r, ev, org, merchantRef, amount, status)
	}
	confirmWith := func(r, p string) {
		one(`UPDATE registrations SET confirmed_payment_id = $2::uuid WHERE id = $1::uuid RETURNING id::text`, r, p)
	}
	ticket := func(r, ev, u, status string) string {
		code, short, err := ticketing.NewCodes()
		if err != nil {
			t.Fatal(err)
		}
		return one(`INSERT INTO tickets (registration_id, event_id, org_id, user_id, code, short_code, status, absensi_synced_version, used_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, 1, CASE WHEN $7 = 'used' THEN now() END) RETURNING id::text`,
			r, ev, org, u, code, short, status)
	}

	kr, _ := audit.ParseKeys(testKey)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := deps.Deps{DB: db.New(pg.App, audit.NewChain(kr, log), log), Log: log, Clock: deps.SystemClock{}}
	p := &authn.Principal{UserID: uuid.MustParse(panitia), Role: "participant", Verified: true}
	inject := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithPrincipal(r.Context(), p)))
		})
	}
	rg := httpx.NewRegistrar(chi.NewRouter(), map[httpx.Policy]httpx.Guard{httpx.OrgMember: httpx.KetuaGuard(inject), httpx.Participant: inject,
		httpx.Admin: inject, httpx.Internal: inject})
	Register(rg, d)
	call := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		var rd io.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, "/api/v1"+path, rd)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		rg.Router().ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	num := func(m map[string]any, k string) int {
		v, _ := m[k].(float64)
		return int(v)
	}

	// Event berbayar yang sedang berjalan: lunas (+ bayar ganda yang sudah tercatat
	// refund duplicate_payment), menunggu bayar dengan kode aktif, lunas dan sudah
	// hadir, serta pendaftaran kedaluwarsa yang tidak boleh tersentuh.
	evA := event("Seminar Batal", "published", 25000, "-1 hour")
	u1, u2, u3, u4 := user("lunas@batal.id"), user("tunggu@batal.id"), user("hadir@batal.id"), user("lewat@batal.id")
	r1 := reg(evA, u1, "confirmed", 25000)
	p1 := pay(r1, evA, payment.NewMerchantRef(), "PAID", 25000)
	confirmWith(r1, p1)
	t1 := ticket(r1, evA, u1, "issued")
	p1b := pay(r1, evA, payment.NewMerchantRef(), "PAID", 25000)
	dupRefund := one(`INSERT INTO refunds (payment_id, registration_id, event_id, org_id, amount, reason)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 25000, 'duplicate_payment') RETURNING id::text`, p1b, r1, evA, org)
	r2 := reg(evA, u2, "pending_payment", 25000)
	p2Ref := payment.NewMerchantRef()
	p2 := pay(r2, evA, p2Ref, "UNPAID", 25000)
	r3 := reg(evA, u3, "confirmed", 25000)
	p3 := pay(r3, evA, payment.NewMerchantRef(), "PAID", 25000)
	confirmWith(r3, p3)
	t3 := ticket(r3, evA, u3, "used")
	one(`INSERT INTO attendances (ticket_id, registration_id, event_id, org_id, external_scan_id, source, entry_method, scanned_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'scan-hadir-1', 'absensi', 'qr', now() - interval '30 minute') RETURNING id::text`,
		t3, r3, evA, org)
	r4 := reg(evA, u4, "expired", 25000)
	pathA := "/orgs/" + org + "/events/" + evA

	// 1) Dialog: dampak dihitung tanpa kunci.
	code, info := call("GET", pathA+"/cancel", "")
	if code != 200 || num(info, "confirmed") != 2 || num(info, "pending_payment") != 1 || num(info, "attended") != 1 ||
		info["attended_confirmation_required"] != true || num(info, "tickets_active") != 2 || num(info, "attempts_active") != 1 ||
		num(info, "paid_payments") != 2 || num(info, "paid_total_idr") != 50000 || info["can_cancel"] != true ||
		info["started"] != true || info["ended"] != false || num(info, "version") != 1 {
		t.Fatalf("info batal: %d %v", code, info)
	}
	for _, m := range info["messages"].([]any) {
		if s := m.(string); strings.Contains(s, "—") || strings.Contains(s, "akan dikembalikan") {
			t.Fatalf("pesan dialog tidak sesuai kebijakan/UI: %q", s)
		}
	}
	if code, _ := call("GET", "/orgs/"+other+"/events/"+evA+"/cancel", ""); code != 404 {
		t.Fatalf("info event org lain harus 404: %d", code)
	}

	// 2) Pagar: alasan wajib, org lain 404, versi beda 409, peserta hadir wajib
	// dikonfirmasi, PATCH lama ditolak. Semuanya tanpa efek apa pun.
	reason := "Pembicara utama berhalangan hadir karena sakit."
	for _, body := range []string{`{}`, `{"reason":"   "}`, `{"reason":"Ujan"}`, `{"reason":"` + strings.Repeat("x", 501) + `"}`} {
		if code, out := call("POST", pathA+"/cancel", body); code != 422 || out["code"] != "INVALID_CANCEL_REASON" {
			t.Fatalf("alasan tidak valid %s: %d %v", body, code, out)
		}
	}
	if code, out := call("POST", pathA+"/cancel", `{"reason":"`+reason+`","extra":1}`); code != 400 || out["code"] != "INVALID_JSON" {
		t.Fatalf("field asing: %d %v", code, out)
	}
	if code, _ := call("POST", "/orgs/"+other+"/events/"+evA+"/cancel", `{"reason":"`+reason+`"}`); code != 404 {
		t.Fatalf("batal event org lain harus 404: %d", code)
	}
	if code, out := call("POST", pathA+"/cancel", `{"reason":"`+reason+`","version":7}`); code != 409 || out["code"] != "VERSION_CONFLICT" {
		t.Fatalf("versi beda: %d %v", code, out)
	}
	code, out := call("POST", pathA+"/cancel", `{"reason":"`+reason+`"}`)
	if code != 409 || out["code"] != "ATTENDED_CONFIRMATION_REQUIRED" || !strings.Contains(out["detail"].(string), "1 peserta") {
		t.Fatalf("peserta hadir tanpa konfirmasi: %d %v", code, out)
	}
	if code, out := call("PATCH", pathA, `{"status":"cancelled","version":1}`); code != 409 || out["code"] != "EVENT_HAS_CONFIRMED" {
		t.Fatalf("PATCH lama dengan peserta terkonfirmasi: %d %v", code, out)
	}
	if n := count(`SELECT count(*) FROM registrations WHERE event_id = $1::uuid AND status = 'cancelled'`, evA); n != 0 {
		t.Fatalf("pagar yang menolak tidak boleh membatalkan registrasi (%d)", n)
	}
	if n := count(`SELECT count(*) FROM refunds WHERE event_id = $1::uuid`, evA); n != 1 {
		t.Fatalf("pagar yang menolak tidak boleh membuat refund (%d, mau hanya refund ganda lama)", n)
	}
	if n := count(`SELECT count(*) FROM outbox WHERE event_type IN ('event.cancelled', 'ticket.revoked', 'refund.created')`); n != 0 {
		t.Fatalf("pagar yang menolak tidak boleh menulis outbox (%d)", n)
	}

	// 3) Batal dengan alasan dan konfirmasi hadir: satu tx untuk semua efek.
	code, out = call("POST", pathA+"/cancel", `{"reason":"  `+reason+`  ","version":1,"confirm_attended":true}`)
	ev, _ := out["event"].(map[string]any)
	if code != 200 || ev == nil || ev["status"] != "cancelled" || ev["cancel_reason"] != reason || ev["cancelled_at"] == nil ||
		num(ev, "version") != 2 || num(ev, "seats_taken") != 0 {
		t.Fatalf("batal event: %d %v", code, out)
	}
	if num(out, "registrations_cancelled") != 3 || num(out, "confirmed_cancelled") != 2 || num(out, "pending_cancelled") != 1 ||
		num(out, "attended") != 1 || num(out, "tickets_voided") != 2 || num(out, "attempts_superseded") != 1 ||
		num(out, "refunds_created") != 2 || num(out, "refund_total_idr") != 50000 {
		t.Fatalf("ringkasan batal: %v", out)
	}
	for _, r := range []string{r1, r2, r3} {
		if n := count(`SELECT count(*) FROM registrations WHERE id = $1::uuid AND status = 'cancelled'
			AND cancel_reason = 'event_cancelled' AND cancelled_at IS NOT NULL AND hold_until IS NULL`, r); n != 1 {
			t.Fatalf("registrasi %s belum batal (event_cancelled)", r)
		}
	}
	if n := count(`SELECT count(*) FROM registrations WHERE id = $1::uuid AND status = 'expired'`, r4); n != 1 {
		t.Fatal("registrasi kedaluwarsa tidak boleh tersentuh")
	}
	if n := count(`SELECT count(*) FROM payments WHERE id = $1::uuid AND status = 'UNPAID' AND superseded_at IS NOT NULL`, p2); n != 1 {
		t.Fatal("attempt aktif harus ditandai superseded")
	}
	if n := count(`SELECT count(*) FROM refunds WHERE payment_id = $1::uuid AND reason = 'event_cancelled' AND status = 'pending'
		AND amount = 25000 AND reason_note IS NULL`, p1); n != 1 {
		t.Fatal("refund pending event_cancelled untuk peserta lunas")
	}
	if n := count(`SELECT count(*) FROM refunds WHERE payment_id = $1::uuid AND reason = 'event_cancelled' AND status = 'pending'
		AND reason_note = $2`, p3, attendedRefundNote); n != 1 {
		t.Fatal("refund peserta hadir harus bercatatan untuk keputusan panitia")
	}
	if n := count(`SELECT count(*) FROM refunds WHERE id = $1::uuid AND reason = 'duplicate_payment' AND payment_id = $2::uuid`, dupRefund, p1b); n != 1 ||
		count(`SELECT count(*) FROM refunds WHERE event_id = $1::uuid`, evA) != 3 {
		t.Fatal("refund ganda yang sudah ada tidak boleh berubah atau digandakan")
	}
	if n := count(`SELECT count(*) FROM payments WHERE id = ANY($1::uuid[]) AND refund_state = 'pending'`, []string{p1, p3}); n != 2 {
		t.Fatal("payments.refund_state harus pending")
	}
	for _, tk := range []string{t1, t3} {
		if n := count(`SELECT count(*) FROM tickets WHERE id = $1::uuid AND status = 'void' AND void_reason = 'event_cancelled'
			AND voided_at IS NOT NULL AND version = 2`, tk); n != 1 {
			t.Fatalf("tiket %s harus void dengan versi naik", tk)
		}
		if n := count(`SELECT count(*) FROM outbox WHERE event_type = 'ticket.revoked' AND aggregate_id = $1
			AND payload->>'ticket_id' = $1`, tk); n != 1 {
			t.Fatalf("outbox ticket.revoked tiket %s = %d", tk, n)
		}
	}
	if n := count(`SELECT count(*) FROM attendances WHERE registration_id = $1::uuid`, r3); n != 1 {
		t.Fatal("catatan kehadiran tetap disimpan")
	}
	if n := count(`SELECT count(*) FROM outbox WHERE event_type = 'event.cancelled' AND aggregate_id = $1
		AND payload::text = '{"event_id": "' || $1 || '"}'`, evA); n != 1 {
		t.Fatalf("outbox event.cancelled (payload hanya ID) = %d", n)
	}
	if n := count(`SELECT count(*) FROM outbox o JOIN refunds f ON f.id::text = o.aggregate_id
		WHERE o.event_type = 'refund.created' AND f.event_id = $1::uuid`, evA); n != 2 {
		t.Fatalf("outbox refund.created = %d, mau 2", n)
	}

	// 4) Absensi-sync: pass kedua tiket dicabut di mitra (PUT berversi status revoked).
	passes := &passRecorder{}
	syncer := &absensisync.Service{DB: d.DB, Client: passes, Log: log, GateOpenBefore: 3 * time.Hour}
	if n, err := syncer.SweepOnce(ctx, 50); err != nil || n != 2 {
		t.Fatalf("sweeper absensi: %d %v", n, err)
	}
	for _, tk := range []string{t1, t3} {
		if got := passes.last[tk]; got.Status != absensiclient.PassRevoked || got.Version != 2 {
			t.Fatalf("pass %s: %+v", tk, got)
		}
	}

	// 5) Peserta tetap membayar kode lama (Tripay tidak punya API cancel): PAID
	// lewat ApplyProviderStatus berujung refund event_cancelled, tanpa konfirmasi.
	svc := &payment.Service{DB: d.DB, Log: log}
	outcome, paymentID, err := svc.ApplyProviderStatus(ctx, payment.Update{MerchantRef: p2Ref, Status: "PAID", Actor: payment.ActorProvider})
	if err != nil || outcome != payment.OutcomeProcessed || paymentID != p2 {
		t.Fatalf("PAID setelah batal: %s %s %v", outcome, paymentID, err)
	}
	if n := count(`SELECT count(*) FROM refunds WHERE payment_id = $1::uuid AND reason = 'event_cancelled' AND status = 'pending'`, p2); n != 1 {
		t.Fatal("PAID setelah batal harus menjadi refund event_cancelled")
	}
	if n := count(`SELECT count(*) FROM registrations WHERE id = $1::uuid AND status = 'cancelled'`, r2); n != 1 {
		t.Fatal("PAID setelah batal tidak boleh mengonfirmasi registrasi")
	}
	if n := count(`SELECT count(*) FROM outbox WHERE (event_type = 'payment.received' AND aggregate_id = $1)
		OR (event_type = 'ticket.requested' AND aggregate_id = $2)`, p2, r2); n != 0 {
		t.Fatal("PAID setelah batal tidak boleh mengemisi payment.received/ticket.requested")
	}
	if n := count(`SELECT count(*) FROM ledger_entries WHERE source_id = $1 AND kind = 'ticket_income'`, p2); n != 1 {
		t.Fatal("PAID terverifikasi tetap tercatat di ledger")
	}

	// 6) Sudah batal: POST ulang 409, PATCH apa pun 409, dialog menunjukkan status.
	if code, out := call("POST", pathA+"/cancel", `{"reason":"`+reason+`","confirm_attended":true}`); code != 409 ||
		out["code"] != "EVENT_ALREADY_CANCELLED" {
		t.Fatalf("batal ulang: %d %v", code, out)
	}
	if code, out := call("PATCH", pathA, `{"title":"Ganti","version":2}`); code != 409 || out["code"] != "EVENT_LOCKED" {
		t.Fatalf("ubah event batal: %d %v", code, out)
	}
	if code, info = call("GET", pathA+"/cancel", ""); code != 200 || info["status"] != "cancelled" || info["can_cancel"] != false ||
		info["cancel_reason"] != reason || info["attended_confirmation_required"] != false {
		t.Fatalf("info setelah batal: %d %v", code, info)
	}

	// 7) Publik: event yang pernah terbit tetap terlihat beserta alasan pembatalan.
	if code, pub := call("GET", "/events/"+evA, ""); code != 200 || pub["status"] != "cancelled" || pub["cancel_reason"] != reason {
		t.Fatalf("detail publik event batal: %d %v", code, pub)
	}

	// 8) Event gratis: PATCH lama ditolak karena ada peserta terkonfirmasi; POST
	// membatalkan tanpa refund (tidak ada pembayaran).
	evB := event("Kajian Gratis", "published", 0, "1 day")
	u5 := user("gratis@batal.id")
	r5 := reg(evB, u5, "confirmed", 0)
	t5 := ticket(r5, evB, u5, "issued")
	pathB := "/orgs/" + org + "/events/" + evB
	if code, out := call("PATCH", pathB, `{"status":"cancelled","version":1}`); code != 409 || out["code"] != "EVENT_HAS_CONFIRMED" {
		t.Fatalf("PATCH event gratis: %d %v", code, out)
	}
	code, out = call("POST", pathB+"/cancel", `{"reason":"Ruangan dipakai ujian susulan."}`)
	if code != 200 || num(out, "registrations_cancelled") != 1 || num(out, "confirmed_cancelled") != 1 || num(out, "tickets_voided") != 1 ||
		num(out, "refunds_created") != 0 || num(out, "refund_total_idr") != 0 || num(out, "attended") != 0 {
		t.Fatalf("batal event gratis: %d %v", code, out)
	}
	if n := count(`SELECT count(*) FROM tickets WHERE id = $1::uuid AND status = 'void'`, t5) +
		count(`SELECT count(*) FROM registrations WHERE id = $1::uuid AND status = 'cancelled' AND cancel_reason = 'event_cancelled'`, r5); n != 2 {
		t.Fatal("event gratis: tiket void dan registrasi batal")
	}

	// 9) Draft dibatalkan lewat PATCH lama (dulu INVALID_TRANSITION): tanpa alasan,
	// tidak pernah terlihat publik.
	evC := event("Draf Batal", "draft", 0, "3 day")
	code, out = call("PATCH", "/orgs/"+org+"/events/"+evC, `{"status":"cancelled","version":1}`)
	if code != 200 || out["status"] != "cancelled" || out["cancel_reason"] != nil {
		t.Fatalf("batal draft lewat PATCH: %d %v", code, out)
	}
	if code, _ := call("GET", "/events/"+evC, ""); code != 404 {
		t.Fatalf("draft yang dibatalkan tidak boleh terlihat publik: %d", code)
	}

	// 10) PATCH lama untuk event yang hanya punya pendaftar menunggu bayar: attempt
	// aktifnya ikut superseded agar tidak lagi dianggap aktif.
	evD := event("Pelatihan Tunggu", "published", 25000, "2 day")
	u6 := user("tunggu2@batal.id")
	r6 := reg(evD, u6, "pending_payment", 25000)
	p6 := pay(r6, evD, payment.NewMerchantRef(), "UNPAID", 25000)
	if code, out := call("PATCH", "/orgs/"+org+"/events/"+evD, `{"status":"cancelled","version":1}`); code != 200 || out["status"] != "cancelled" {
		t.Fatalf("PATCH lama pending saja: %d %v", code, out)
	}
	if n := count(`SELECT count(*) FROM registrations WHERE id = $1::uuid AND status = 'cancelled' AND cancel_reason = 'event_cancelled'`, r6) +
		count(`SELECT count(*) FROM payments WHERE id = $1::uuid AND superseded_at IS NOT NULL`, p6); n != 2 {
		t.Fatal("PATCH lama: registrasi batal dan attempt superseded")
	}

	// 11) Cakupan berubah di antara kunci registrasi dan kunci event (mis. PAID
	// terlambat diterima): verify meminta tx diulang; POST berikutnya mencakupnya.
	evE := event("Workshop Balapan", "published", 25000, "1 day")
	err = d.DB.InTx(ctx, func(tx *db.Tx) error {
		sc, err := lockCancelScope(ctx, tx, evE)
		if err != nil {
			return err
		}
		reg(evE, user("telat@batal.id"), "confirmed", 25000) // commit dari koneksi lain
		if _, err := tx.Exec(ctx, `SELECT 1 FROM events WHERE id = $1::uuid FOR UPDATE`, evE); err != nil {
			return err
		}
		return sc.verify(ctx, tx, evE)
	})
	if !errors.Is(err, errCancelStale) {
		t.Fatalf("cakupan berubah harus errCancelStale: %v", err)
	}
	if code, out := call("POST", "/orgs/"+org+"/events/"+evE+"/cancel", `{"reason":"Narasumber membatalkan jadwal."}`); code != 200 ||
		num(out, "confirmed_cancelled") != 1 {
		t.Fatalf("batal setelah cakupan berubah: %d %v", code, out)
	}

	// 11b) Batal bersamaan dengan callback PAID untuk pendaftar menunggu bayar: apa pun
	// urutannya, tanpa deadlock, hasil akhirnya sama (registrasi batal, PAID tercatat,
	// tepat satu refund event_cancelled).
	quiet := func(method, path, body string) int {
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		rg.Router().ServeHTTP(rec, req)
		return rec.Code
	}
	for i := range 4 {
		ev := event("Balapan Bayar", "published", 25000, "1 day")
		r := reg(ev, user("balap"+string(rune('a'+i))+"@batal.id"), "pending_payment", 25000)
		ref := payment.NewMerchantRef()
		pid := pay(r, ev, ref, "UNPAID", 25000)
		var wg sync.WaitGroup
		var cancelCode int
		var payErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			cancelCode = quiet("POST", "/orgs/"+org+"/events/"+ev+"/cancel", `{"reason":"Venue banjir, acara dibatalkan."}`)
		}()
		go func() {
			defer wg.Done()
			_, _, payErr = svc.ApplyProviderStatus(ctx, payment.Update{MerchantRef: ref, Status: "PAID", Actor: payment.ActorProvider})
		}()
		wg.Wait()
		if cancelCode != 200 || payErr != nil {
			t.Fatalf("balapan %d: batal %d, PAID %v", i, cancelCode, payErr)
		}
		if n := count(`SELECT count(*) FROM registrations WHERE id = $1::uuid AND status = 'cancelled' AND cancel_reason = 'event_cancelled'`, r) +
			count(`SELECT count(*) FROM payments WHERE id = $1::uuid AND status = 'PAID' AND refund_state = 'pending'`, pid) +
			count(`SELECT count(*) FROM refunds WHERE payment_id = $1::uuid AND reason = 'event_cancelled'`, pid); n != 3 {
			t.Fatalf("balapan %d: keadaan akhir tidak konsisten (%d/3)", i, n)
		}
	}

	// 12) Audit utuh: event.cancelled berisi jumlah saja, registration.cancelled per
	// peserta (feed aktivitas), tanpa teks alasan (teks bebas panitia).
	vres, err := audit.Verify(ctx, pg.App, kr)
	if err != nil || !vres.Valid() {
		t.Fatalf("audit: %+v %v", vres, err)
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE action = 'event.cancelled' AND entity_id = $1
		AND (details->>'refunds_created')::int = 2 AND (details->>'attended')::int = 1 AND details->>'from_status' = 'published'`, evA); n != 1 {
		t.Fatalf("audit event.cancelled = %d", n)
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE action = 'registration.cancelled' AND event_id = $1::uuid
		AND details->>'reason' = 'event_cancelled' AND subject_user_id = ANY($2::uuid[])`, evA, []string{u1, u2, u3}); n != 3 {
		t.Fatalf("audit registration.cancelled per peserta = %d", n)
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE action = 'registration.cancelled' AND entity_id = $1
		AND (details->>'attended')::boolean AND details->>'ticket_id' = $2 AND details ? 'refund_id'`, r3, t3); n != 1 {
		t.Fatal("audit registrasi hadir harus mencatat tiket, refund, dan kehadiran")
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE entity_id = $1`, r4); n != 0 {
		t.Fatal("registrasi kedaluwarsa tidak boleh diaudit sebagai batal")
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE details_text LIKE '%berhalangan%' OR details_text LIKE '%ujian susulan%'`); n != 0 {
		t.Fatalf("teks alasan tidak boleh masuk audit (%d baris)", n)
	}
	if n := count(`SELECT count(*) FROM outbox WHERE payload::text LIKE '%berhalangan%'`); n != 0 {
		t.Fatal("teks alasan tidak boleh masuk outbox")
	}
}
