//go:build integration

package notify_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"regexp"
	"strings"
	"testing"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer/smtptest"
	"github.com/daaandiii/eventbemhim/backend/internal/mq"
	"github.com/daaandiii/eventbemhim/backend/internal/notify"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/ticketing"
)

// mimeAttachments mengurai email mentah dan mengembalikan lampiran (nama berkas -> isi terdekode).
func mimeAttachments(t *testing.T, raw string) map[string]string {
	t.Helper()
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("email tidak terbaca: %v", err)
	}
	out := map[string]string{}
	var walk func(ct, cte, disp string, body io.Reader)
	walk = func(ct, cte, disp string, body io.Reader) {
		mt, params, _ := mime.ParseMediaType(ct)
		if strings.HasPrefix(mt, "multipart/") {
			mr := multipart.NewReader(body, params["boundary"])
			for {
				p, err := mr.NextPart()
				if err != nil {
					return
				}
				walk(p.Header.Get("Content-Type"), p.Header.Get("Content-Transfer-Encoding"), p.Header.Get("Content-Disposition"), p)
			}
		}
		_, dp, _ := mime.ParseMediaType(disp)
		if dp["filename"] == "" {
			return
		}
		data, _ := io.ReadAll(body)
		if strings.EqualFold(cte, "base64") {
			data, _ = base64.StdEncoding.DecodeString(strings.Join(strings.Fields(string(data)), ""))
		}
		out[dp["filename"]] = string(data)
	}
	walk(msg.Header.Get("Content-Type"), msg.Header.Get("Content-Transfer-Encoding"), msg.Header.Get("Content-Disposition"), msg.Body)
	return out
}

// eventAt membuat event published yang mulai `in` lagi (interval SQL), durasi 3 jam.
func (e *prodEnv) eventAt(org, title, in string) string {
	return e.one(`INSERT INTO events (org_id, title, venue, status, starts_at, ends_at, capacity, price_idr, published_at)
		VALUES ($1::uuid, $2, 'Aula A', 'published', now() + $3::interval, now() + $3::interval + interval '3 hours', 100, 0, now())
		RETURNING id::text`, org, title, in)
}

// ticket membuat pendaftaran confirmed bertiket; passAgo = sejak kapan pass terdaftar di gerbang ("" = belum).
func (e *prodEnv) ticket(ev, org, name, passAgo string) (ticketID, regID string) {
	e.t.Helper()
	regID = e.reg(ev, org, e.user(name), "confirmed")
	if err := e.d.InTx(e.ctx, func(tx *db.Tx) (err error) {
		ticketID, err = ticketing.Issue(e.ctx, tx, uuid.MustParse(regID))
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
	if passAgo != "" {
		e.exec(`UPDATE tickets SET pass_registered_at = now() - $2::interval, absensi_synced_version = version WHERE id = $1::uuid`,
			ticketID, passAgo)
	}
	return ticketID, regID
}

func TestWave3Notifications(t *testing.T) {
	e := newProdEnv(t)
	t.Run("pengingat_event", e.testEventReminders)
	t.Run("lampiran_ics", e.testCalendarAttachments)
	t.Run("pengumuman_dan_promosi", e.testAnnouncements)
}

func (e *prodEnv) testEventReminders(t *testing.T) {
	e.t = t
	org := e.org("BEM Pengingat")
	ev1 := e.eventAt(org, "Seminar Besok", "23 hours")
	ev2 := e.eventAt(org, "Seminar Sebentar", "2 hours")
	ev3 := e.eventAt(org, "Seminar Mepet", "10 minutes")
	ev4 := e.eventAt(org, "Seminar Lusa", "30 hours")
	tA, rA := e.ticket(ev1, org, "Ani Hsatu", "2 days")
	e.ticket(ev1, org, "Baru Daftar", "30 minutes") // tiket siap setelah titik H-1: sudah menerima email tiket
	tC, _ := e.ticket(ev1, org, "Batal Tiket", "2 days")
	e.exec(`UPDATE tickets SET status = 'void' WHERE id = $1::uuid`, tC)
	e.ticket(ev1, org, "Belum Gerbang", "")
	tE, _ := e.ticket(ev2, org, "Eko Hnol", "1 day")
	e.ticket(ev3, org, "Fajar Mepet", "1 day")
	tG, _ := e.ticket(ev4, org, "Gita Lusa", "3 days")
	e.exec(`UPDATE events SET contact_name = 'Rina', contact_whatsapp = '+6281234567890', group_link = 'https://chat.whatsapp.com/abc'
		WHERE id = $1::uuid`, ev2)

	n, err := notify.EmitDueEventReminders(e.ctx, e.d, 100)
	if err != nil || n != 2 {
		t.Fatalf("pengingat dijadwalkan %d (mau 2: H-1 tiket A, H-0 tiket E), err %v", n, err)
	}
	if again, err := notify.EmitDueEventReminders(e.ctx, e.d, 100); err != nil || again != 0 {
		t.Fatalf("putaran kedua harus 0 (penanda), dapat %d err %v", again, err)
	}
	got := map[string]string{}
	before := sentCount(e.tr)
	for _, p := range e.drain(outbox.NotifyEventReminder) {
		got[p["ticket_id"].(string)] = p["kind"].(string)
	}
	if len(got) != 2 || got[tA] != notify.ReminderH1 || got[tE] != notify.ReminderH0 {
		t.Fatalf("pengingat = %v", got)
	}
	if sentCount(e.tr) != before+2 {
		t.Fatalf("email pengingat terkirim %d, mau 2", sentCount(e.tr)-before)
	}
	short := e.one(`SELECT short_code FROM tickets WHERE id = $1::uuid`, tA)
	var h1, h0 string
	for i := before; i < before+2; i++ {
		if m := sentText(e.tr, i); strings.Contains(m, "Seminar Besok") {
			h1 = m
		} else {
			h0 = m
		}
	}
	if !strings.Contains(h1, "Pengingat: Seminar Besok") || !strings.Contains(h1, "Kode tiket: "+short) ||
		!strings.Contains(h1, "cid:"+mailer.QRContentID) || !strings.Contains(h1, "/app/pendaftaran/"+rA) {
		t.Fatalf("pengingat H-1:\n%s", h1)
	}
	// Event 2 jam lagi: "hari ini" atau "besok" (bila tes berjalan menjelang tengah malam WIB).
	if !(strings.Contains(h0, "dimulai hari ini pukul") || strings.Contains(h0, "dimulai besok pukul")) ||
		!strings.Contains(h0, "Grup peserta: https://chat.whatsapp.com/abc") ||
		!strings.Contains(h0, "Kontak panitia: Rina (WhatsApp +6281234567890)") {
		t.Fatalf("pengingat H-0:\n%s", h0)
	}
	if e.count(`SELECT count(*) FROM email_log WHERE dedupe_key = $1 AND status = 'sent' AND registration_id = $2::uuid
		AND template = 'event_reminder'`, notify.ReminderDedupeKey(tA, notify.ReminderH1), rA) != 1 {
		t.Fatal("email_log pengingat H-1 tanpa registration_id")
	}
	// Pesan ganda (relay at-least-once) tidak mengirim dua kali.
	before = sentCount(e.tr)
	e.mustHandle(outbox.NotifyEventReminder, map[string]any{"ticket_id": tA, "kind": notify.ReminderH1})
	if sentCount(e.tr) != before {
		t.Fatal("pengingat ganda terkirim lagi")
	}
	// Event sudah dimulai: pengingat H-0 basi.
	ev5 := e.eventAt(org, "Seminar Mulai", "-5 minutes")
	tH, _ := e.ticket(ev5, org, "Hadi Telat", "1 day")
	e.mustHandle(outbox.NotifyEventReminder, map[string]any{"ticket_id": tH, "kind": notify.ReminderH0})
	// Jadwal dimundurkan setelah pengingat dijadwalkan: tidak dikirim, penanda dilepas.
	e.exec(`INSERT INTO processed_messages (consumer, message_id) VALUES ($1, $2)`, notify.EventReminderMarker, tG+":"+notify.ReminderH1)
	// Baris yang sempat ditunda kuota sebelum jadwal dimundurkan dihapus, bukan tertinggal deferred.
	e.exec(`INSERT INTO email_log (id, dedupe_key, template, status, suppress_reason) VALUES (gen_random_uuid(), $1, 'event_reminder', 'deferred', 'global_quota')`,
		notify.ReminderDedupeKey(tG, notify.ReminderH1))
	e.mustHandle(outbox.NotifyEventReminder, map[string]any{"ticket_id": tG, "kind": notify.ReminderH1})
	if e.count(`SELECT count(*) FROM email_log WHERE dedupe_key = $1`, notify.ReminderDedupeKey(tG, notify.ReminderH1)) != 0 {
		t.Fatal("baris deferred pengingat yang dimundurkan harus dihapus")
	}
	if sentCount(e.tr) != before {
		t.Fatal("pengingat basi/terlalu awal tidak boleh terkirim")
	}
	if e.count(`SELECT count(*) FROM processed_messages WHERE consumer = $1 AND message_id = $2`, notify.EventReminderMarker,
		tG+":"+notify.ReminderH1) != 0 {
		t.Fatal("penanda pengingat terlalu awal harus dilepas")
	}
	if err := e.handle(outbox.NotifyEventReminder, map[string]any{"ticket_id": tA, "kind": "h9"}); !mq.IsPermanent(err) {
		t.Fatalf("jenis tidak dikenal harus permanen, dapat %v", err)
	}
}

func (e *prodEnv) testCalendarAttachments(t *testing.T) {
	e.t = t
	org := e.org("BEM Kalender")
	ev := e.eventAt(org, "Seminar, Kalender; Uji", "5 days")
	tk, reg := e.ticket(ev, org, "Kiki Kalender", "1 minute")
	before := sentCount(e.tr)
	if err := e.handle(outbox.PassRegistered, map[string]any{"ticket_id": tk}); err != nil {
		t.Fatal(err)
	}
	if sentCount(e.tr) != before+1 {
		t.Fatal("email tiket tidak terkirim")
	}
	ics := mimeAttachments(t, e.tr.sent[len(e.tr.sent)-1])[mailer.ICSFileName]
	ics = strings.ReplaceAll(ics, "\r\n ", "")
	starts := e.one(`SELECT to_char(starts_at AT TIME ZONE 'Asia/Jakarta', 'YYYYMMDD"T"HH24MISS') FROM events WHERE id = $1::uuid`, ev)
	for _, want := range []string{"BEGIN:VCALENDAR", "METHOD:PUBLISH", "UID:event-" + ev + "@bemhim.example.id", "SEQUENCE:0",
		"DTSTART;TZID=Asia/Jakarta:" + starts, `SUMMARY:Seminar\, Kalender\; Uji`, "LOCATION:Aula A",
		"URL:https://bemhim.example.id/app/pendaftaran/" + reg} {
		if !strings.Contains(ics, want) {
			t.Fatalf("lampiran .ics tanpa %q:\n%s", want, ics)
		}
	}
	short := e.one(`SELECT short_code FROM tickets WHERE id = $1::uuid`, tk)
	if strings.Contains(ics, short) {
		t.Fatal("kode tiket tidak boleh masuk kalender")
	}
	// Perubahan jadwal: UID sama, SEQUENCE naik, waktu baru.
	e.exec(`UPDATE events SET starts_at = starts_at + interval '1 hour', ends_at = ends_at + interval '1 hour', version = version + 1
		WHERE id = $1::uuid`, ev)
	e.mustHandle(outbox.NotifyEventChanged, map[string]any{"registration_id": reg, "version": float64(2), "changes": []any{"schedule"}})
	changed := strings.ReplaceAll(mimeAttachments(t, e.tr.sent[len(e.tr.sent)-1])[mailer.ICSFileName], "\r\n ", "")
	newStart := e.one(`SELECT to_char(starts_at AT TIME ZONE 'Asia/Jakarta', 'YYYYMMDD"T"HH24MISS') FROM events WHERE id = $1::uuid`, ev)
	if !strings.Contains(changed, "UID:event-"+ev+"@bemhim.example.id") || !strings.Contains(changed, "SEQUENCE:1") ||
		!strings.Contains(changed, "DTSTART;TZID=Asia/Jakarta:"+newStart) || newStart == starts {
		t.Fatalf("lampiran .ics perubahan:\n%s", changed)
	}
	// Pendaftar yang belum bayar tidak mendapat lampiran kalender.
	pending := e.reg(ev, org, e.user("Pendi Pending"), "pending_payment")
	e.mustHandle(outbox.NotifyEventChanged, map[string]any{"registration_id": pending, "version": float64(2), "changes": []any{"schedule"}})
	if len(mimeAttachments(t, e.tr.sent[len(e.tr.sent)-1])) != 0 {
		t.Fatal("pendaftar pending tidak boleh mendapat .ics")
	}
}

func (e *prodEnv) testAnnouncements(t *testing.T) {
	e.t = t
	const keyHex = "abababababababababababababababababababababababababababababababab"
	t.Setenv("AUTH_CODE_KEY", keyHex)
	key, err := authn.ParseKey("AUTH_CODE_KEY", keyHex)
	if err != nil {
		t.Fatal(err)
	}
	e.ns.AuthKey = key
	orgA, orgB := e.org("BEM Pengumuman"), e.org("HIM Lain")
	ev := e.eventAt(orgA, "Seminar <Umum>", "2 days")
	otherA := e.eventAt(orgA, "Workshop Lama", "-30 days")
	evB := e.eventAt(orgB, "Event Org B", "5 days")
	u1, u2, u4 := e.user("Ani Hadir"), e.user("Budi Konfirmasi"), e.user("Dedi Batal")
	r1, r2, r4 := e.reg(ev, orgA, u1, "confirmed"), e.reg(ev, orgA, u2, "confirmed"), e.reg(ev, orgA, u4, "confirmed")
	e.reg(ev, orgA, e.user("Cici Pending"), "pending_payment")
	var t1 string
	if err := e.d.InTx(e.ctx, func(tx *db.Tx) (err error) { t1, err = ticketing.Issue(e.ctx, tx, uuid.MustParse(r1)); return err }); err != nil {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO attendances (ticket_id, registration_id, event_id, org_id, source, entry_method, scanned_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'panel', 'panel', now())`, t1, r1, ev, orgA)
	erased := e.user("Erni Dihapus")
	e.reg(ev, orgA, erased, "confirmed")
	e.exec(`UPDATE users SET erased_at = now() WHERE id = $1::uuid`, erased)
	consent := func(user, eventID string, granted bool, ago string) {
		var evArg any
		if eventID != "" {
			evArg = eventID
		}
		e.exec(`INSERT INTO consents (user_id, purpose, granted, notice_version, event_id, created_at)
			VALUES ($1::uuid, 'promotion', $2, '1.0', $3::uuid, now() - $4::interval)`, user, granted, evArg, ago)
	}
	pAkun, pOrgA, pOrgB, pTarik := e.user("Akun Setuju"), e.user("Setuju Org A"), e.user("Setuju Org B"), e.user("Sudah Tarik")
	consent(pAkun, "", true, "10 days")      // consent tingkat akun: semua penyelenggara
	consent(pOrgA, otherA, true, "20 days")  // consent saat mendaftar event lain org A
	consent(pOrgB, evB, true, "5 days")      // consent org lain: tidak termasuk
	consent(pTarik, otherA, true, "20 days") // ditarik sesudahnya
	consent(pTarik, "", false, "1 day")      // penarikan berlaku untuk semua penyelenggara
	consent(u2, "", true, "3 days")          // sudah terdaftar di event ini: tidak dipromosikan
	unverified := e.one(`INSERT INTO users (email, full_name) VALUES ('belum@kampus.ac.id', 'Belum Verifikasi') RETURNING id::text`)
	consent(unverified, "", true, "2 days")

	panitia := e.user("Panitia Pengumuman")
	p := &authn.Principal{UserID: uuid.MustParse(panitia), Role: "participant", Verified: true}
	inject := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithPrincipal(r.Context(), p)))
		})
	}
	rr := httpx.NewRegistrar(chi.NewRouter(), map[httpx.Policy]httpx.Guard{httpx.OrgMember: httpx.KetuaGuard(inject), httpx.Participant: inject,
		httpx.Admin: inject, httpx.Internal: inject})
	t.Setenv("PUBLIC_BASE_URL", "https://bemhim.example.id")
	notify.Register(rr, deps.Deps{DB: e.d, Log: e.log, Clock: deps.SystemClock{}})
	call := func(method, path string, body any) (int, map[string]any, http.Header) {
		t.Helper()
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req := httptest.NewRequest(method, "/api/v1"+path, rd)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		rr.Router().ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out, rec.Header()
	}
	str := func(v any) string { s, _ := v.(string); return s }
	base := "/orgs/" + orgA + "/events/" + ev + "/announcements"
	body := "Ruang pindah ke Aula B lantai 2.\nBawa KTM.\n\n<b>Sampai jumpa</b>"
	req := func(aud string) map[string]any {
		return map[string]any{"audience": aud, "subject": "Ruang pindah", "body": body}
	}

	// Pratinjau: jumlah penerima per audiens tanpa efek samping.
	for aud, want := range map[string]float64{notify.AudienceConfirmed: 3, notify.AudienceAttended: 1, notify.AudiencePromotion: 2} {
		code, out, _ := call("POST", base+"/preview", req(aud))
		if code != 200 || out["recipient_count"] != want || out["allowed"] != true {
			t.Fatalf("pratinjau %s: %d %v", aud, code, out)
		}
		if txt := str(out["text"]); !strings.Contains(txt, "Halo Nama Peserta,") || !strings.Contains(txt, "Bawa KTM.") {
			t.Fatalf("teks pratinjau %s: %q", aud, txt)
		}
		// Halaman web berhenti berlangganan belum rilis: badan email mengarah ke Profil, bukan ke halaman 404.
		if aud == notify.AudiencePromotion && (!strings.Contains(str(out["text"]), "/app/profil") ||
			strings.Contains(str(out["text"]), "/berhenti-langganan/") != notify.UnsubscribePageReady) {
			t.Fatalf("pratinjau promosi tanpa tautan berhenti berlangganan yang berfungsi: %v", out)
		}
	}
	if e.count(`SELECT count(*) FROM announcements WHERE event_id = $1::uuid`, ev) != 0 {
		t.Fatal("pratinjau tidak boleh menyimpan apa pun")
	}
	if code, out, _ := call("POST", base, map[string]any{"audience": "semua", "subject": "x", "body": "y"}); code != 422 ||
		out["code"] != notify.AnnouncementInvalid {
		t.Fatalf("validasi: %d %v", code, out)
	}
	if code, _, _ := call("POST", "/orgs/"+orgB+"/events/"+ev+"/announcements", req(notify.AudienceConfirmed)); code != 404 {
		t.Fatalf("org lain harus 404, dapat %d", code)
	}
	if code, _, _ := call("GET", "/orgs/"+orgA+"/events/bukan-uuid/announcements", nil); code != 404 {
		t.Fatalf("id rusak harus 404, dapat %d", code)
	}

	// Kirim ke peserta terkonfirmasi.
	code, out, _ := call("POST", base, req(notify.AudienceConfirmed))
	if code != 202 || out["status"] != "queued" || out["recipient_count"] != float64(3) {
		t.Fatalf("kirim: %d %v", code, out)
	}
	annID := str(out["id"])
	if e.count(`SELECT count(*) FROM audit_log WHERE action = $1 AND entity_type = 'announcement' AND entity_id = $2
		AND org_id = $3::uuid AND event_id = $4::uuid AND details->>'audience' = 'confirmed'
		AND details_text NOT LIKE '%Ruang pindah%' AND details_text NOT LIKE '%KTM%'`, notify.ActionAnnouncementSent, annID, orgA, ev) != 1 {
		t.Fatal("audit pengumuman tidak tepat atau memuat isi")
	}
	if fan := e.drain(outbox.NotifyAnnouncement); len(fan) != 1 {
		t.Fatalf("fan-out = %v", fan)
	}
	if e.count(`SELECT count(*) FROM announcements WHERE id = $1::uuid AND recipient_count = 3 AND fanned_out_at IS NOT NULL`, annID) != 1 {
		t.Fatal("recipient_count/fanned_out_at tidak diperbarui")
	}
	// Penerima yang membatalkan setelah fan-out tidak dikirimi.
	e.exec(`UPDATE registrations SET status = 'cancelled' WHERE id = $1::uuid`, r4)
	before := sentCount(e.tr)
	e.drain(outbox.NotifyAnnouncementEmail)
	if sentCount(e.tr) != before+2 {
		t.Fatalf("email pengumuman terkirim %d, mau 2", sentCount(e.tr)-before)
	}
	var m string
	for i := before; i < before+2; i++ {
		if s := sentText(e.tr, i); strings.Contains(s, "/app/pendaftaran/"+r1) {
			m = s
		}
	}
	if !strings.Contains(m, "Subject: Pengumuman Seminar <Umum>: Ruang pindah") || !strings.Contains(m, "Ruang pindah ke Aula B lantai 2.<br>Bawa KTM.") ||
		!strings.Contains(m, "&lt;b&gt;Sampai jumpa&lt;/b&gt;") || !strings.Contains(m, "Halo Ani Hadir,") {
		t.Fatalf("email pengumuman:\n%s", m)
	}
	if e.count(`SELECT count(*) FROM email_log WHERE announcement_id = $1::uuid AND registration_id = $2::uuid AND status = 'sent'
		AND dedupe_key = $3`, annID, r1, notify.AnnouncementDedupeKey(annID, u1)) != 1 ||
		e.count(`SELECT count(*) FROM email_log WHERE dedupe_key = $1`, notify.AnnouncementDedupeKey(annID, u4)) != 0 {
		t.Fatal("email_log pengumuman tanpa announcement_id/registration_id, atau peserta batal tetap dicatat")
	}
	_ = r2

	// Promosi: hanya consent yang mencakup org ini, belum ditarik, akun terverifikasi, dan belum terdaftar.
	code, out, _ = call("POST", base, req(notify.AudiencePromotion))
	if code != 202 || out["recipient_count"] != float64(2) {
		t.Fatalf("promosi: %d %v", code, out)
	}
	e.drain(outbox.NotifyAnnouncement)
	before = sentCount(e.tr)
	var targets []string
	for _, p := range e.drain(outbox.NotifyAnnouncementEmail) {
		targets = append(targets, str(p["user_id"]))
	}
	if all := strings.Join(targets, ","); len(targets) != 2 || !strings.Contains(all, pAkun) || !strings.Contains(all, pOrgA) {
		t.Fatalf("penerima promosi = %v (mau akun %s dan org A %s)", targets, pAkun, pOrgA)
	}
	if sentCount(e.tr) != before+2 {
		t.Fatalf("email promosi terkirim %d, mau 2", sentCount(e.tr)-before)
	}
	promo := sentText(e.tr, -1)
	unsubRe := regexp.MustCompile(`List-Unsubscribe: <https://bemhim\.example\.id/api/v1/email/unsubscribe/([A-Za-z0-9_-]{44})>`)
	mm := unsubRe.FindStringSubmatch(promo)
	if mm == nil || !strings.Contains(promo, "List-Unsubscribe-Post: List-Unsubscribe=One-Click") ||
		strings.Contains(promo, "https://bemhim.example.id/berhenti-langganan/"+mm[1]) != notify.UnsubscribePageReady ||
		!strings.Contains(promo, "https://bemhim.example.id/app/profil") || !strings.Contains(promo, "/events/"+ev) ||
		!strings.Contains(promo, "Info event dari BEM Pengumuman: Ruang pindah") {
		t.Fatalf("email promosi tanpa List-Unsubscribe/tautan berhenti:\n%s", promo)
	}
	tokenUser := pAkun
	if !strings.Contains(promo, "Halo Akun Setuju,") {
		tokenUser = pOrgA
	}

	// Batas: promosi kedua dalam 24 jam ditolak; pengumuman ketiga boleh, keempat ditolak.
	if code, out, hdr := call("POST", base, req(notify.AudiencePromotion)); code != 429 || out["code"] != notify.AnnouncementLimitReached ||
		hdr.Get("Retry-After") == "" {
		t.Fatalf("promosi kedua: %d %v", code, out)
	}
	if code, _, _ := call("POST", base, req(notify.AudienceAttended)); code != 202 {
		t.Fatalf("pengumuman ketiga: %d", code)
	}
	if code, out, _ := call("POST", base, req(notify.AudienceConfirmed)); code != 429 || out["code"] != notify.AnnouncementLimitReached {
		t.Fatalf("pengumuman keempat: %d %v", code, out)
	}
	code, out, _ = call("GET", base, nil)
	items, _ := out["items"].([]any)
	lim, _ := out["limits"].(map[string]any)
	if code != 200 || len(items) != 3 || lim["used_24h"] != float64(3) || lim["next_allowed_at"] == nil {
		t.Fatalf("riwayat: %d %v", code, out)
	}
	first, _ := items[2].(map[string]any)
	if d, _ := first["delivery"].(map[string]any); first["id"] != annID || d["sent"] != float64(2) || first["created_by_name"] != "Panitia Pengumuman" ||
		first["body"] != "Ruang pindah ke Aula B lantai 2.\nBawa KTM.\n\n<b>Sampai jumpa</b>" {
		t.Fatalf("statistik pengumuman pertama: %v", first)
	}

	// Berhenti berlangganan lewat token (one-click RFC 8058).
	token := mm[1]
	code, out, _ = call("GET", "/email/unsubscribe/"+token, nil)
	if code != 200 || out["subscribed"] != true || !strings.HasSuffix(str(out["email_masked"]), "***@kampus.ac.id") {
		t.Fatalf("status langganan: %d %v", code, out)
	}
	oneClick := httptest.NewRequest("POST", "/api/v1/email/unsubscribe/"+token, strings.NewReader("List-Unsubscribe=One-Click"))
	oneClick.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	rr.Router().ServeHTTP(rec, oneClick)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"changed":true`) {
		t.Fatalf("one-click: %d %s", rec.Code, rec.Body.String())
	}
	if e.count(`SELECT count(*) FROM consents WHERE user_id = $1::uuid AND purpose = 'promotion' AND NOT granted`, tokenUser) != 1 ||
		e.count(`SELECT count(*) FROM audit_log WHERE action = 'consent.withdrawn' AND subject_user_id = $1::uuid
			AND details->>'via' = 'email_unsubscribe' AND details_text NOT LIKE '%@%'`, tokenUser) != 1 {
		t.Fatal("penarikan consent lewat tautan tidak tercatat")
	}
	if code, out, _ := call("POST", "/email/unsubscribe/"+token, nil); code != 200 || out["changed"] != false || out["subscribed"] != false {
		t.Fatalf("berhenti berlangganan kedua harus idempoten: %d %v", code, out)
	}
	if code, _, _ := call("GET", "/email/unsubscribe/"+token[:40]+"AAAA", nil); code != 404 {
		t.Fatalf("token rusak harus 404, dapat %d", code)
	}
	// Penerima yang menarik consent tidak lagi masuk audiens promosi.
	if _, out, _ := call("POST", base+"/preview", req(notify.AudiencePromotion)); out["recipient_count"] != float64(1) {
		t.Fatalf("audiens promosi setelah berhenti: %v", out)
	}

	// Event batal: tidak bisa diberi pengumuman; event tanpa peserta hadir: tanpa penerima.
	evBatal := e.eventAt(orgA, "Event Batal", "3 days")
	e.exec(`UPDATE events SET status = 'cancelled' WHERE id = $1::uuid`, evBatal)
	if code, out, _ := call("POST", "/orgs/"+orgA+"/events/"+evBatal+"/announcements", req(notify.AudienceConfirmed)); code != 409 ||
		out["code"] != notify.AnnouncementEventInactive {
		t.Fatalf("event batal: %d %v", code, out)
	}
	evProd := e.eventAt(orgA, "Event Produksi", "3 days")
	if code, out, _ := call("POST", "/orgs/"+orgA+"/events/"+evProd+"/announcements", req(notify.AudienceAttended)); code != 409 ||
		out["code"] != notify.AnnouncementNoRecipients {
		t.Fatalf("tanpa penerima: %d %v", code, out)
	}

	// Mode produksi: Reply-To ke email kontak panitia dan nama pengirim per org.
	e.exec(`UPDATE events SET contact_email = 'panitia@bem-pengumuman.ac.id' WHERE id = $1::uuid`, evProd)
	u9 := e.user("Ira Produksi")
	e.reg(evProd, orgA, u9, "confirmed")
	if code, out, _ := call("POST", "/orgs/"+orgA+"/events/"+evProd+"/announcements", req(notify.AudienceConfirmed)); code != 202 {
		t.Fatalf("pengumuman produksi: %d %v", code, out)
	}
	e.drain(outbox.NotifyAnnouncement)
	prodCfg := e.cfg
	prodCfg.PaymentMode = platform.PaymentModeProduction
	prodNS, prodTr := e.service(prodCfg)
	sandboxNS := e.ns
	e.ns = prodNS
	e.drain(outbox.NotifyAnnouncementEmail)
	e.ns = sandboxNS
	pm := sentText(prodTr, -1)
	if !strings.Contains(pm, "Reply-To: <panitia@bem-pengumuman.ac.id>") || !strings.Contains(pm, `From: "BEM Pengumuman via Eventbemhim"`) ||
		!strings.Contains(pm, "Balasan email ini diteruskan ke panitia.") || strings.Contains(pm, "Jangan membalas") {
		t.Fatalf("email produksi:\n%s", pm)
	}
}

// BL-74: status sending, klasifikasi galat SMTP asli (server palsu), HELO dan
// Message-ID di domain MAIL_FROM_ADDRESS, kuota menghitung sending, pemulihan.
func TestMailerSendingAndSMTPFailures(t *testing.T) {
	e := newProdEnv(t)
	ctx := e.ctx
	srv := smtptest.Start(t)
	cfg := e.cfg
	cfg.FromAddress = "noreply@Dandi.Biz.ID"
	cfg.GlobalPerHour = 0
	m := mailer.New(cfg, e.pool, e.log)
	m.Transport = mailer.NewSinkTransport(srv.Addr, cfg.SenderDomain())
	send := func(key, to string) (mailer.Result, error) {
		return m.Send(ctx, mailer.Email{Template: mailer.TplMailtest, To: to, DedupeKey: key})
	}
	status := func(key string) (st, reason, errText string) {
		t.Helper()
		var r, et *string
		if err := e.pool.QueryRow(ctx, `SELECT status, suppress_reason, error FROM email_log WHERE dedupe_key = $1`, key).Scan(&st, &r, &et); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		if r != nil {
			reason = *r
		}
		if et != nil {
			errText = *et
		}
		return
	}

	if res, err := send("k-ok", "ok@kampus.ac.id"); err != nil || res.Status != mailer.StatusSent {
		t.Fatalf("kirim: %+v %v", res, err)
	}
	if st, _, _ := status("k-ok"); st != mailer.StatusSent {
		t.Fatalf("status = %s", st)
	}
	if h := srv.Helos(); len(h) == 0 || h[len(h)-1] != "dandi.biz.id" {
		t.Fatalf("HELO = %v", h)
	}
	if msgs := srv.Messages(); !regexp.MustCompile(`(?m)^Message-ID: <[0-9a-f]{32}@dandi\.biz\.id>\r$`).MatchString(msgs[len(msgs)-1].Data) {
		t.Fatalf("Message-ID bukan domain MAIL_FROM:\n%s", msgs[len(msgs)-1].Data)
	}

	// Alamat penerima ditolak (5.1.1): suppressed/rejected tanpa galat, tidak diulang.
	srv.Reject("RCPT", "550 5.1.1 <hilang@kampus.ac.id>: Recipient address rejected: User unknown")
	if res, err := send("k-rej", "hilang@kampus.ac.id"); err != nil || res.Status != mailer.StatusSuppressed || res.Reason != mailer.ReasonRejected {
		t.Fatalf("ditolak: %+v %v", res, err)
	}
	if st, r, et := status("k-rej"); st != mailer.StatusSuppressed || r != mailer.ReasonRejected || !strings.Contains(et, "550") ||
		strings.Contains(et, "hilang@") {
		t.Fatalf("baris ditolak = %s/%s %q", st, r, et)
	}
	if res, err := send("k-rej", "hilang@kampus.ac.id"); err != nil || !res.Duplicate {
		t.Fatalf("ditolak tidak boleh diulang: %+v %v", res, err)
	}
	// Penolakan umum (relay): PermanentError (consumer: DLQ tanpa retry).
	srv.Reject("RCPT", "554 5.7.1 Relay access denied")
	_, err := send("k-perm", "relay@kampus.ac.id")
	var pe *mailer.PermanentError
	if !errors.As(err, &pe) {
		t.Fatalf("relay ditolak harus PermanentError, dapat %v", err)
	}
	if st, r, _ := status("k-perm"); st != mailer.StatusFailed || r != mailer.ReasonSMTPPermanent {
		t.Fatalf("baris permanen = %s/%s", st, r)
	}
	// 4xx: TemporaryError lalu terkirim saat server pulih (dedupe sama).
	srv.Reject("RCPT", "451 4.3.0 Coba lagi nanti")
	_, err = send("k-temp", "sementara@kampus.ac.id")
	var te *mailer.TemporaryError
	if !errors.As(err, &te) {
		t.Fatalf("4xx harus TemporaryError, dapat %v", err)
	}
	if st, r, _ := status("k-temp"); st != mailer.StatusFailed || r != "" {
		t.Fatalf("baris sementara = %s/%s", st, r)
	}
	srv.Reject("RCPT", "")
	if res, err := send("k-temp", "sementara@kampus.ac.id"); err != nil || res.Status != mailer.StatusSent {
		t.Fatalf("setelah pulih: %+v %v", res, err)
	}

	// Baris sending yang masih baru: proses lain sedang mengirim, ditunda (in_flight) tanpa kirim.
	insert := func(key, st, sentAgo string) {
		e.exec(`INSERT INTO email_log (id, dedupe_key, template, to_masked, to_hash, status, created_at, sent_at)
			VALUES ($1::uuid, $2, 'mailtest', 'x***@kampus.ac.id', 'h', $3, now(), now() - $4::interval)`, uuid.NewV7().String(), key, st, sentAgo)
	}
	insert("k-fly", mailer.StatusSending, "10 seconds")
	n := len(srv.Messages())
	_, err = send("k-fly", "fly@kampus.ac.id")
	var de *mailer.DeferredError
	if !errors.As(err, &de) || de.Reason != mailer.ReasonInFlight || de.Wait <= 0 || de.Wait > mailer.SendingStaleAfter || len(srv.Messages()) != n {
		t.Fatalf("sending baru harus ditunda tanpa kirim: %v", err)
	}
	// Baris sending yang macet (worker berhenti di tengah kirim): dikirim ulang.
	insert("k-stuck", mailer.StatusSending, "10 minutes")
	if res, err := send("k-stuck", "stuck@kampus.ac.id"); err != nil || res.Status != mailer.StatusSent || len(srv.Messages()) != n+1 {
		t.Fatalf("sending macet harus dikirim ulang: %+v %v", res, err)
	}
	// Penutupan basi dan pemulihan: sending macet ditutup, sending baru dibiarkan.
	insert("k-drop", mailer.StatusSending, "10 minutes")
	if err := m.DropDeferred(ctx, "k-drop"); err != nil {
		t.Fatal(err)
	}
	if err := m.DropDeferred(ctx, "k-fly"); err != nil {
		t.Fatal(err)
	}
	if st, r, _ := status("k-drop"); st != mailer.StatusSuppressed || r != mailer.ReasonStale {
		t.Fatalf("DropDeferred sending macet = %s/%s", st, r)
	}
	if st, _, _ := status("k-fly"); st != mailer.StatusSending {
		t.Fatalf("DropDeferred tidak boleh menutup sending baru, status %s", st)
	}
	insert("k-lost", mailer.StatusSending, "20 minutes")
	if _, err := mailer.RecoverSending(ctx, e.pool, mailer.SendingRecoverAfter); err != nil {
		t.Fatal(err)
	}
	if st, r, _ := status("k-lost"); st != mailer.StatusFailed || r != mailer.ReasonInterrupted {
		t.Fatalf("RecoverSending = %s/%s", st, r)
	}
	if st, _, _ := status("k-fly"); st != mailer.StatusSending {
		t.Fatal("RecoverSending tidak boleh menutup sending baru")
	}

	// Kuota per jam menghitung kiriman yang sedang berjalan (sending).
	e.exec(`UPDATE email_log SET sent_at = sent_at - interval '2 hours' WHERE sent_at IS NOT NULL AND dedupe_key <> 'k-fly'`)
	e.exec(`UPDATE email_log SET sent_at = now() WHERE dedupe_key = 'k-fly'`)
	insert("k-recent", mailer.StatusSent, "1 minute")
	qcfg := cfg
	qcfg.GlobalPerHour = 2 // cadangan OTP 0: kuota mailtest 2
	qm := mailer.New(qcfg, e.pool, e.log)
	qm.Transport = mailer.NewSinkTransport(srv.Addr, qcfg.SenderDomain())
	_, err = qm.Send(ctx, mailer.Email{Template: mailer.TplMailtest, To: "kuota@kampus.ac.id", DedupeKey: "k-quota"})
	if !errors.As(err, &de) || de.Reason != mailer.ReasonGlobalQuota {
		t.Fatalf("1 sent + 1 sending dengan kuota 2 harus ditunda, dapat %v", err)
	}
}
