package main

// demo.go: data demo lengkap PLAN §10.7 di atas fondasi main.go.
//
//   - Event A (BEM, Rp25.000, sedang berlangsung): 120 registrasi = 95 lunas
//     (87 hadir), 10 menunggu pembayaran, 15 kedaluwarsa. Pembayaran memakai
//     provider "seed" (simulated, tidak pernah menghubungi Tripay), ledger
//     ticket_income per pembayaran + 2 sponsor + 3 pengeluaran + 1 pembalikan.
//     Tiket diterbitkan lewat ticketing.Issue (outbox ticket.issued, worker
//     menyinkronkan pass ke Absensi), kehadiran dicatat seperti webhook mitra.
//   - Event D (HIMA, sudah lewat, closed): 30 registrasi gratis, 26 hadir,
//     sertifikat diterbitkan lewat certificate.Issue setelah tx utama commit.
//   - Kondisi khusus: 1 tiket Event B belum tersinkron (galat sinkron simulasi)
//     dan 1 pesan outbox racun yang berakhir di DLQ eventbem.absensi-sync.dlq.
//
// Idempoten: tiap blok dilewati bila event sudah berisi registrasi peserta
// buatan seed; entri ledger memakai kunci (kind, source_type, source_id).

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	mrand "math/rand/v2"
	"strconv"
	"strings"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/certificate"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/ledger"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/ticketing"
)

const (
	eventASlug = "seminar-nasional-bem"
	eventBSlug = "workshop-git-hima"
	eventDSlug = "webinar-keamanan-siber-hima"

	eventAPaid     = 95
	eventAAttended = 87
	eventAPending  = 10
	eventAExpired  = 15

	eventDRegistered = 30
	eventDAttended   = 26

	// bulkParticipants: peserta massal peserta001..peserta120@example.com (tanpa sandi, tidak bisa login).
	bulkParticipants = eventAPaid + eventAPending + eventAExpired

	defaultEventHours = 8
	defaultPublicBase = "http://127.0.0.1:3017"

	// dlqOutboxID: id tetap pesan racun agar seed ulang tidak menambah pesan DLQ.
	dlqOutboxID = "5eed0d1a-0000-4000-8000-000000000001"

	unsyncedError = "simulasi seed: mitra Absensi tidak terjangkau saat sinkron pass"
)

// regPlan adalah rencana satu registrasi peserta massal.
type regPlan struct {
	User     int    // indeks peserta massal (0-based)
	Status   string // confirmed | pending_payment | expired
	Attended bool
}

// planEventA: 95 confirmed (87 hadir, sebaran merata), 10 pending, 15 expired.
func planEventA() []regPlan {
	out := make([]regPlan, 0, bulkParticipants)
	u := 0
	for i := range eventAPaid {
		// Sebaran Bresenham: tepat eventAAttended dari eventAPaid hadir, tidak berkelompok.
		attended := (i+1)*eventAAttended/eventAPaid > i*eventAAttended/eventAPaid
		out = append(out, regPlan{User: u, Status: "confirmed", Attended: attended})
		u++
	}
	for range eventAPending {
		out = append(out, regPlan{User: u, Status: "pending_payment"})
		u++
	}
	for range eventAExpired {
		out = append(out, regPlan{User: u, Status: "expired"})
		u++
	}
	return out
}

// planEventD: 30 registrasi gratis confirmed, 26 hadir. Peserta demo utama
// (peserta@example.com) diwakili User = -1 dan selalu hadir.
func planEventD() []regPlan {
	out := []regPlan{{User: -1, Status: "confirmed", Attended: true}}
	for i := range eventDRegistered - 1 {
		attended := (i+1)*(eventDAttended-1)/(eventDRegistered-1) > i*(eventDAttended-1)/(eventDRegistered-1)
		out = append(out, regPlan{User: bulkParticipants - 1 - i, Status: "confirmed", Attended: attended})
	}
	return out
}

// ledgerSeed adalah entri ledger manual Event A.
type ledgerSeed struct {
	Key, Kind, Direction, Description string
	Amount                            int64
	DaysBefore                        int // relatif terhadap mulai event
}

var eventALedger = []ledgerSeed{
	{"sponsor-1", ledger.KindSponsor, ledger.DirIn, "Sponsor utama: Bank Mitra Kampus", 1_500_000, 10},
	{"sponsor-2", ledger.KindSponsor, ledger.DirIn, "Sponsor pendukung: Kedai Kopi Kampus", 500_000, 8},
	{"expense-1", ledger.KindExpense, ledger.DirOut, "Sewa sound system dan proyektor", 750_000, 3},
	{"expense-2", ledger.KindExpense, ledger.DirOut, "Konsumsi panitia dan pembicara", 450_000, 1},
	{"expense-3", ledger.KindExpense, ledger.DirOut, "Cetak banner dan spanduk", 200_000, 2},
}

const (
	reversalOf   = "expense-3"
	reversalNote = "biaya banner ditanggung sponsor"
)

// expectedEventANet adalah saldo bersih ledger Event A setelah seed segar.
func expectedEventANet(price int64) int64 {
	net := int64(eventAPaid) * price
	var reversed int64
	for _, l := range eventALedger {
		if l.Direction == ledger.DirIn {
			net += l.Amount
		} else {
			net -= l.Amount
		}
		if l.Key == reversalOf {
			reversed = l.Amount
		}
	}
	return net + reversed
}

var (
	firstNames = []string{"Adi", "Budi", "Citra", "Dewi", "Eka", "Fajar", "Gita", "Hendra", "Indah", "Joko",
		"Kartika", "Lestari", "Made", "Nur", "Putri", "Rizky", "Sari", "Teguh", "Utami", "Wahyu"}
	lastNames = []string{"Pratama", "Saputra", "Wijaya", "Hidayat", "Nugroho", "Kusuma", "Siregar",
		"Rahmawati", "Setiawan", "Permata", "Halim"}
	payMethods = []string{"QRIS", "BRIVA", "QRIS", "BNIVA", "MANDIRIVA", "QRIS", "BCAVA"}
)

// bulkUser mengembalikan email dan nama peserta massal ke-i (0-based).
func bulkUser(i int) (email, name string) {
	return fmt.Sprintf("peserta%03d@example.com", i+1),
		firstNames[i%len(firstNames)] + " " + lastNames[(i/len(firstNames)+i)%len(lastNames)]
}

// eventHours membaca DEMO_EVENT_HOURS (1..72, default 8).
func eventHours(get platform.Getenv) int {
	h, err := strconv.Atoi(strings.TrimSpace(get("DEMO_EVENT_HOURS")))
	if err != nil || h < 1 || h > 72 {
		return defaultEventHours
	}
	return h
}

// seedAudit membuat entri audit dengan source_system=seed.
func seedAudit(action, entityType, entityID string, user, org, event *uuid.UUID, details map[string]any) audit.Entry {
	return audit.Entry{ActorType: "system", ActorID: "seed", SourceSystem: "seed", Action: action,
		EntityType: entityType, EntityID: entityID, SubjectUserID: user, OrgID: org, EventID: event, Details: details}
}

// merchantRef membuat merchant_ref sesuai CHECK skema (^EBH-[0-9a-f]{32}$).
func merchantRef() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "EBH-" + hex.EncodeToString(b), nil
}

// demoCtx adalah konteks bersama pengisian data demo di dalam tx utama.
type demoCtx struct {
	tx     *db.Tx
	log    *slog.Logger
	now    time.Time
	rng    *mrand.Rand
	orgs   map[string]uuid.UUID
	users  map[string]uuid.UUID // akun demo utama (email -> id)
	events map[string]eventRow
	bulk   []bulkRow // indeks = peserta massal; ID nol = dilewati
}

type eventRow struct {
	ID, OrgID        uuid.UUID
	StartsAt, EndsAt time.Time
	Price            int64
}

type bulkRow struct {
	ID   uuid.UUID
	Name string
}

// seedBulkUsers membuat peserta massal. Akun dengan email sama yang BUKAN
// buatan seed tidak disentuh dan indeksnya dilewati (SEC-SEED-ADMIN).
func (c *demoCtx) seedBulkUsers(ctx context.Context) error {
	c.bulk = make([]bulkRow, bulkParticipants)
	skipped := 0
	for i := range bulkParticipants {
		email, name := bulkUser(i)
		id, err := scanID(c.tx.QueryRow(ctx, `INSERT INTO users (email, full_name, role, email_verified_at, created_via, is_demo, adult_confirmed_at, created_at)
			VALUES ($1, $2, 'participant', $3, 'seed', true, $3, $3)
			ON CONFLICT (email) DO UPDATE SET updated_at = users.updated_at
			WHERE users.created_via = 'seed'
			RETURNING id::text`, email, name, c.now.Add(-30*24*time.Hour)))
		if errors.Is(err, pgx.ErrNoRows) {
			skipped++
			continue
		}
		if err != nil {
			return fmt.Errorf("peserta massal: %w", err)
		}
		c.bulk[i] = bulkRow{ID: id, Name: name}
	}
	if skipped > 0 {
		c.log.Warn("sebagian peserta massal dilewati (akun bukan buatan seed)", slog.Int("jumlah", skipped))
	}
	return nil
}

// hasSeedRegistrations melaporkan apakah event sudah berisi registrasi peserta buatan seed.
func (c *demoCtx) hasSeedRegistrations(ctx context.Context, eventID uuid.UUID) (bool, error) {
	var n int
	err := c.tx.QueryRow(ctx, `SELECT count(*) FROM registrations r JOIN users u ON u.id = r.user_id
		WHERE r.event_id = $1::uuid AND u.created_via = 'seed'`, eventID.String()).Scan(&n)
	return n > 0, err
}

// insertRegistration menulis registrasi + consent privasi + audit.
func (c *demoCtx) insertRegistration(ctx context.Context, ev eventRow, userID uuid.UUID, name, status string,
	created time.Time, hold, confirmed, expired *time.Time) (uuid.UUID, error) {
	id, err := scanID(c.tx.QueryRow(ctx, `INSERT INTO registrations
		(event_id, org_id, user_id, status, hold_until, amount_idr, certificate_name, confirmed_at, expired_at, created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::timestamptz, $6, $7, $8::timestamptz, $9::timestamptz, $10::timestamptz,
			COALESCE($9::timestamptz, $8::timestamptz, $10::timestamptz))
		RETURNING id::text`,
		ev.ID.String(), ev.OrgID.String(), userID.String(), status, hold, ev.Price, name, confirmed, expired, created))
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("registrations: %w", err)
	}
	if _, err := c.tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version, event_id, created_at)
		VALUES ($1::uuid, 'privacy_notice', true, $2, $3::uuid, $4)`, userID.String(), notice.Version, ev.ID.String(), created); err != nil {
		return uuid.UUID{}, fmt.Errorf("consents: %w", err)
	}
	c.tx.Audit(seedAudit("registration.seeded", "registration", id.String(), &userID, &ev.OrgID, &ev.ID,
		map[string]any{"status": status, "amount_idr": ev.Price}))
	return id, nil
}

// insertPayment menulis pembayaran provider "seed" (simulated; sweeper Tripay melewatinya).
func (c *demoCtx) insertPayment(ctx context.Context, ev eventRow, regID, userID uuid.UUID, status string,
	created, expires time.Time, paid *time.Time) (string, string, error) {
	ref, err := merchantRef()
	if err != nil {
		return "", "", err
	}
	var received *int64
	if status == "PAID" {
		received = &ev.Price
	}
	method := payMethods[c.rng.IntN(len(payMethods))]
	var payID string
	err = c.tx.QueryRow(ctx, `INSERT INTO payments
		(registration_id, event_id, org_id, provider, merchant_ref, provider_ref, method, status, amount,
		 fee_merchant, fee_customer, total_fee, total_amount, amount_received, expires_at, paid_at, simulated, created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'seed', $4, $5, $6, $7, $8::bigint, 0, 0, 0, $8::bigint, $9::bigint,
			$10::timestamptz, $11::timestamptz, true, $12::timestamptz, COALESCE($11::timestamptz, $12::timestamptz))
		RETURNING id::text`,
		regID.String(), ev.ID.String(), ev.OrgID.String(), ref, "SEED"+strings.ToUpper(ref[4:20]), method, status,
		ev.Price, received, expires, paid, created).Scan(&payID)
	if err != nil {
		return "", "", fmt.Errorf("payments: %w", err)
	}
	c.tx.Audit(seedAudit("payment.seeded", "payment", payID, &userID, &ev.OrgID, &ev.ID,
		map[string]any{"status": status, "provider": "seed", "simulated": true, "method": method, "registration_id": regID.String()}))
	return payID, ref, nil
}

// recordAttendance mencatat kehadiran seperti webhook mitra (source absensi).
func (c *demoCtx) recordAttendance(ctx context.Context, ev eventRow, regID, userID uuid.UUID, ticketID string,
	scanned time.Time, method string) error {
	var attID string
	if err := c.tx.QueryRow(ctx, `INSERT INTO attendances
		(ticket_id, registration_id, event_id, org_id, external_scan_id, source, entry_method, scanned_at, received_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, 'absensi', $6, $7::timestamptz, $7::timestamptz + interval '2 seconds')
		RETURNING id::text`,
		ticketID, regID.String(), ev.ID.String(), ev.OrgID.String(), "seed-"+ticketID, method, scanned).Scan(&attID); err != nil {
		return fmt.Errorf("attendances: %w", err)
	}
	if _, err := c.tx.Exec(ctx, `UPDATE tickets SET status = 'used', used_at = $2::timestamptz, updated_at = $2::timestamptz
		WHERE id = $1::uuid AND status = 'issued'`, ticketID, scanned); err != nil {
		return fmt.Errorf("tickets used: %w", err)
	}
	c.tx.Audit(seedAudit("attendance.seeded", "attendance", attID, &userID, &ev.OrgID, &ev.ID,
		map[string]any{"ticket_id": ticketID, "registration_id": regID.String(), "entry_method": method, "source": "absensi"}))
	return nil
}

// seedEventA mengisi registrasi, pembayaran, tiket, kehadiran, dan ledger Event A.
func (c *demoCtx) seedEventA(ctx context.Context, actor *uuid.UUID) error {
	ev, ok := c.events[eventASlug]
	if !ok {
		return nil
	}
	done, err := c.hasSeedRegistrations(ctx, ev.ID)
	if err != nil {
		return err
	}
	if !done {
		if err := c.seedEventARegistrations(ctx, ev); err != nil {
			return err
		}
	}
	return c.seedEventALedger(ctx, ev, actor)
}

func (c *demoCtx) seedEventARegistrations(ctx context.Context, ev eventRow) error {
	plan := planEventA()
	var paidIdx, attIdx, pendIdx, expIdx int
	for _, p := range plan {
		u := c.bulk[p.User]
		if u.ID == (uuid.UUID{}) {
			continue
		}
		switch p.Status {
		case "confirmed":
			// Pendaftaran tersebar 7 hari sebelum mulai; bayar 3-15 menit kemudian.
			created := ev.StartsAt.Add(-7 * 24 * time.Hour).Add(time.Duration(paidIdx) * (6 * 24 * time.Hour) / eventAPaid)
			paid := created.Add(time.Duration(3+c.rng.IntN(13)) * time.Minute)
			regID, err := c.insertRegistration(ctx, ev, u.ID, u.Name, "confirmed", created, nil, &paid, nil)
			if err != nil {
				return err
			}
			payID, ref, err := c.insertPayment(ctx, ev, regID, u.ID, "PAID", created, created.Add(time.Hour), &paid)
			if err != nil {
				return err
			}
			if _, err := c.tx.Exec(ctx, `UPDATE registrations SET confirmed_payment_id = $2::uuid WHERE id = $1::uuid`,
				regID.String(), payID); err != nil {
				return err
			}
			if _, _, err := ledger.Insert(ctx, c.tx, ledger.Entry{OrgID: ev.OrgID.String(), EventID: ev.ID.String(),
				Amount: ev.Price, Direction: ledger.DirIn, Kind: ledger.KindTicketIncome, SourceType: ledger.SourcePayment,
				SourceID: payID, Description: "Pemasukan tiket " + ref, OccurredAt: paid}); err != nil {
				return err
			}
			// Tiket lewat domain service: outbox ticket.issued -> worker menyinkronkan pass ke Absensi.
			ticketID, err := ticketing.Issue(ctx, c.tx, regID)
			if err != nil {
				return fmt.Errorf("ticketing.Issue: %w", err)
			}
			issued := paid.Add(5 * time.Second)
			if _, err := c.tx.Exec(ctx, `UPDATE tickets SET issued_at = $2::timestamptz, created_at = $2::timestamptz, updated_at = $2::timestamptz WHERE id = $1::uuid`,
				ticketID, issued); err != nil {
				return err
			}
			if p.Attended {
				// Scan antara 30 menit sebelum mulai s.d. sebelum sekarang.
				window := c.now.Sub(ev.StartsAt.Add(-30*time.Minute)) - 5*time.Minute
				scanned := ev.StartsAt.Add(-30 * time.Minute).Add(time.Duration(attIdx) * window / eventAAttended)
				method := "qr"
				if attIdx%7 == 3 {
					method = "short_code"
				}
				if err := c.recordAttendance(ctx, ev, regID, u.ID, ticketID, scanned, method); err != nil {
					return err
				}
				attIdx++
			}
			paidIdx++
		case "pending_payment":
			created := c.now.Add(-time.Duration(10+pendIdx*4) * time.Minute)
			// Attempt UNPAID (mis. VA) kedaluwarsa menjelang akhir event; hold = expires + 15 mnt
			// seperti extendHold. Status "menunggu" stabil selama event berlangsung (sesi demo).
			expires := ev.EndsAt.Add(-time.Duration(30+pendIdx*7) * time.Minute)
			if floor := c.now.Add(45 * time.Minute); expires.Before(floor) {
				expires = floor
			}
			hold := expires.Add(15 * time.Minute)
			regID, err := c.insertRegistration(ctx, ev, u.ID, u.Name, "pending_payment", created, &hold, nil, nil)
			if err != nil {
				return err
			}
			if _, _, err := c.insertPayment(ctx, ev, regID, u.ID, "UNPAID", created.Add(time.Minute), expires, nil); err != nil {
				return err
			}
			pendIdx++
		case "expired":
			created := ev.StartsAt.Add(-5 * 24 * time.Hour).Add(time.Duration(expIdx) * 6 * time.Hour)
			hold := created.Add(30 * time.Minute)
			expired := hold.Add(time.Minute)
			regID, err := c.insertRegistration(ctx, ev, u.ID, u.Name, "expired", created, &hold, nil, &expired)
			if err != nil {
				return err
			}
			if _, _, err := c.insertPayment(ctx, ev, regID, u.ID, "EXPIRED", created.Add(time.Minute), hold, nil); err != nil {
				return err
			}
			expIdx++
		}
	}
	c.log.Info("Event A terisi", slog.Int("lunas", paidIdx), slog.Int("hadir", attIdx),
		slog.Int("menunggu", pendIdx), slog.Int("kedaluwarsa", expIdx))
	return nil
}

// seedEventALedger: 2 sponsor, 3 pengeluaran, 1 pembalikan (idempoten lewat kunci sumber).
func (c *demoCtx) seedEventALedger(ctx context.Context, ev eventRow, actor *uuid.UUID) error {
	createdBy := ""
	if actor != nil {
		createdBy = actor.String()
	}
	ids := map[string]string{}
	for _, l := range eventALedger {
		src := "seed:" + eventASlug + ":" + l.Key
		occurred := ev.StartsAt.Add(-time.Duration(l.DaysBefore) * 24 * time.Hour)
		id, inserted, err := ledger.Insert(ctx, c.tx, ledger.Entry{OrgID: ev.OrgID.String(), EventID: ev.ID.String(),
			Amount: l.Amount, Direction: l.Direction, Kind: l.Kind, SourceType: ledger.SourceManual, SourceID: src,
			Description: l.Description, CreatedBy: createdBy, OccurredAt: occurred})
		if err != nil {
			return err
		}
		if !inserted {
			found, err := ledger.Find(ctx, c.tx, l.Kind, ledger.SourceManual, src)
			if err != nil {
				return err
			}
			if found == nil {
				return fmt.Errorf("ledger %s tidak ditemukan", src)
			}
			id = found.ID
		} else {
			c.tx.Audit(seedAudit("ledger.seeded", "ledger_entry", id, nil, &ev.OrgID, &ev.ID,
				map[string]any{"kind": l.Kind, "direction": l.Direction, "amount": l.Amount}))
		}
		ids[l.Key] = id
	}
	orig := eventALedger[len(eventALedger)-1]
	for _, l := range eventALedger {
		if l.Key == reversalOf {
			orig = l
		}
	}
	opp := ledger.DirIn
	if orig.Direction == ledger.DirIn {
		opp = ledger.DirOut
	}
	target := ids[reversalOf]
	id, inserted, err := ledger.Insert(ctx, c.tx, ledger.Entry{OrgID: ev.OrgID.String(), EventID: ev.ID.String(),
		Amount: orig.Amount, Direction: opp, Kind: orig.Kind, SourceType: ledger.SourceReversal, SourceID: target,
		ReversesEntryID: target, Description: "Pembalikan: " + reversalNote, CreatedBy: createdBy,
		OccurredAt: ev.StartsAt.Add(-24 * time.Hour)})
	if err != nil {
		return err
	}
	if inserted {
		c.tx.Audit(seedAudit("ledger.reversed", "ledger_entry", id, nil, &ev.OrgID, &ev.ID,
			map[string]any{"reverses_entry_id": target, "note": reversalNote}))
	}
	return nil
}

// insertTicket menulis tiket langsung tanpa outbox: synced=true untuk data historis (pass dianggap
// sudah tersinkron, worker tidak mengirim pass event lampau); synced=false untuk tiket macet demo.
func (c *demoCtx) insertTicket(ctx context.Context, ev eventRow, regID, userID uuid.UUID, issued time.Time,
	synced bool) (string, error) {
	for range 5 {
		code, short, err := ticketing.NewCodes()
		if err != nil {
			return "", err
		}
		syncedVersion := 0
		var registered *time.Time
		var syncErr *string
		var attempt *time.Time
		if synced {
			syncedVersion = 1
			r := issued.Add(10 * time.Second)
			registered = &r
		} else {
			e, a := unsyncedError, c.now
			syncErr, attempt = &e, &a
		}
		var id string
		err = c.tx.QueryRow(ctx, `INSERT INTO tickets
			(registration_id, event_id, org_id, user_id, code, short_code, status, version, absensi_synced_version,
			 pass_registered_at, last_sync_attempt_at, last_sync_error, issued_at, created_at, updated_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, 'issued', 1, $7, $8::timestamptz, $9::timestamptz, $10,
				$11::timestamptz, $11::timestamptz, $11::timestamptz)
			ON CONFLICT DO NOTHING RETURNING id::text`,
			regID.String(), ev.ID.String(), ev.OrgID.String(), userID.String(), code, short, syncedVersion,
			registered, attempt, syncErr, issued).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("tickets: %w", err)
		}
		c.tx.Audit(seedAudit("ticket.seeded", "ticket", id, &userID, &ev.OrgID, &ev.ID,
			map[string]any{"registration_id": regID.String(), "synced": synced}))
		return id, nil
	}
	return "", errors.New("gagal membuat kode tiket unik")
}

// seedEventD mengisi event lampau (closed): registrasi gratis, tiket, kehadiran.
// Sertifikat diterbitkan sesudah commit (issueCertificates).
func (c *demoCtx) seedEventD(ctx context.Context) error {
	ev, ok := c.events[eventDSlug]
	if !ok {
		return nil
	}
	done, err := c.hasSeedRegistrations(ctx, ev.ID)
	if err != nil || done {
		return err
	}
	att := 0
	for i, p := range planEventD() {
		var uid uuid.UUID
		var name string
		if p.User < 0 {
			uid, name = c.users["peserta@example.com"], "Peserta Demo"
		} else {
			uid, name = c.bulk[p.User].ID, c.bulk[p.User].Name
		}
		if uid == (uuid.UUID{}) {
			continue
		}
		created := ev.StartsAt.Add(-10 * 24 * time.Hour).Add(time.Duration(i) * 4 * time.Hour)
		regID, err := c.insertRegistration(ctx, ev, uid, name, "confirmed", created, nil, &created, nil)
		if err != nil {
			return err
		}
		ticketID, err := c.insertTicket(ctx, ev, regID, uid, created.Add(5*time.Second), true)
		if err != nil {
			return err
		}
		if p.Attended {
			scanned := ev.StartsAt.Add(-20 * time.Minute).Add(time.Duration(att) * 2 * time.Minute)
			if err := c.recordAttendance(ctx, ev, regID, uid, ticketID, scanned, "qr"); err != nil {
				return err
			}
			att++
		}
	}
	c.log.Info("Event D terisi", slog.Int("registrasi", eventDRegistered), slog.Int("hadir", att))
	return nil
}

// seedUnsyncedTicket: peserta2 terdaftar di Event B (gratis) dengan tiket yang
// belum tersinkron (galat sinkron simulasi). Sweeper worker akan mencoba ulang
// (>=30 dtk); kondisi ini sengaja sementara untuk demo panel "macet".
func (c *demoCtx) seedUnsyncedTicket(ctx context.Context) error {
	ev, ok := c.events[eventBSlug]
	uid, okU := c.users["peserta2@example.com"]
	if !ok || !okU {
		return nil
	}
	var n int
	if err := c.tx.QueryRow(ctx, `SELECT count(*) FROM registrations WHERE event_id = $1::uuid AND user_id = $2::uuid`,
		ev.ID.String(), uid.String()).Scan(&n); err != nil || n > 0 {
		return err
	}
	created := c.now.Add(-10 * time.Minute)
	regID, err := c.insertRegistration(ctx, ev, uid, "Peserta Demo Dua", "confirmed", created, nil, &created, nil)
	if err != nil {
		return err
	}
	_, err = c.insertTicket(ctx, ev, regID, uid, created.Add(5*time.Second), false)
	return err
}

// seedDLQMessage menaruh satu pesan racun di outbox (ticket.revoked dengan
// ticket_id bukan UUID). Consumer absensi-sync menolaknya permanen sehingga
// pesan berakhir di eventbem.absensi-sync.dlq. Id tetap = idempoten.
func (c *demoCtx) seedDLQMessage(ctx context.Context) error {
	tag, err := c.tx.Exec(ctx, `INSERT INTO outbox (id, event_type, aggregate_type, aggregate_id, correlation_id, payload)
		VALUES ($1::uuid, 'ticket.revoked', 'seed', 'seed-dlq-demo', 'seed-dlq-demo',
			'{"ticket_id":"contoh-dlq-bukan-uuid","catatan":"pesan contoh DLQ dari seed demo"}'::jsonb)
		ON CONFLICT (id) DO NOTHING`, dlqOutboxID)
	if err != nil {
		return fmt.Errorf("outbox DLQ: %w", err)
	}
	if tag.RowsAffected() > 0 {
		c.tx.Audit(seedAudit("outbox.dlq_sample_seeded", "outbox", dlqOutboxID, nil, nil, nil,
			map[string]any{"event_type": "ticket.revoked", "queue": "eventbem.absensi-sync.dlq"}))
	}
	return nil
}

// fixedClock membuat waktu terbit sertifikat historis (sesaat setelah event ditutup).
type fixedClock struct{ t time.Time }

func (f fixedClock) Now() time.Time { return f.t }

// issueCertificates menerbitkan sertifikat Event D lewat certificate.Issue
// (domain service: nomor seri, PDF, outbox certificate.issued). Idempoten.
func issueCertificates(ctx context.Context, d *db.DB, log *slog.Logger, get platform.Getenv) (int, error) {
	var eventID string
	var closedAt *time.Time
	err := d.Pool.QueryRow(ctx, `SELECT id::text, closed_at FROM events WHERE slug = $1 AND status = 'closed'`, eventDSlug).
		Scan(&eventID, &closedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	base := strings.TrimSpace(get("PUBLIC_BASE_URL"))
	if base == "" {
		base = defaultPublicBase
	}
	pub, err := platform.ParseBaseURL(base)
	if err != nil {
		return 0, fmt.Errorf("PUBLIC_BASE_URL tidak valid: %w", err)
	}
	at := time.Now()
	if closedAt != nil {
		at = closedAt.Add(15 * time.Minute)
	}
	dp := deps.Deps{Cfg: platform.Config{PublicBaseURL: pub}, Log: log, DB: d, Clock: fixedClock{at}}
	rows, err := d.Pool.Query(ctx, `SELECT r.id::text FROM registrations r
		JOIN attendances a ON a.registration_id = r.id
		LEFT JOIN certificates c ON c.registration_id = r.id
		WHERE r.event_id = $1::uuid AND r.status = 'confirmed' AND c.id IS NULL ORDER BY r.created_at`, eventID)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	issued := 0
	for _, id := range ids {
		_, created, skip, err := certificate.Issue(ctx, dp, uuid.MustParse(id), "", "")
		if err != nil {
			return issued, fmt.Errorf("certificate.Issue: %w", err)
		}
		if skip != certificate.SkipNone {
			log.Warn("sertifikat dilewati", slog.String("alasan", string(skip)))
		}
		if created {
			issued++
		}
	}
	return issued, nil
}

// deterministicSeed menurunkan seed PRNG dari tanggal agar sebaran waktu stabil per hari.
func deterministicSeed(now time.Time) (uint64, uint64) {
	sum := sha256.Sum256([]byte("eventbemhim-seed-" + now.Format("2006-01-02")))
	var a, b uint64
	for i := range 8 {
		a = a<<8 | uint64(sum[i])
		b = b<<8 | uint64(sum[8+i])
	}
	return a, b
}
