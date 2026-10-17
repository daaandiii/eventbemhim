package main

// contoh.go: mode `seed --contoh`, data contoh yang AMAN untuk produksi agar
// halaman publik tidak sepi (docs/ops/contoh.md).
//
//   - Pagar (contohGuard): TIDAK butuh DEMO_MODE; wajib CONTOH_CONFIRM sama
//     dengan host PUBLIC_BASE_URL (mis. bemhim.dandi.biz.id) agar tidak jalan
//     tak sengaja. Tidak pernah DROP/TRUNCATE/DELETE.
//   - Org BEM UNIPI (bem-unipi) dan HIMA Teknologi Informasi (hima-ti) dibuat
//     bila belum ada; org yang sudah ada hanya dilengkapi contact_email kosong
//     (PDP_CONTACT_EMAIL). Tidak ada anggota org atau akun yang bisa masuk.
//   - 6 event GRATIS terbit (3 hari s.d. 6 minggu ke depan, jendela pendaftaran
//     terbuka) + 1 event BERBAYAR terbit dengan pendaftaran SUDAH DITUTUP
//     (registration_closes_at di masa lalu) sehingga checkout Tripay mustahil.
//     Pembuat event = akun sintetis is_demo tanpa sandi (contohOwnerEmail),
//     sehingga API memberi is_demo=true dan UI menampilkan chip "Data contoh".
//   - Pendaftar contoh 10-60% kapasitas per event gratis: akun sintetis
//     @example.com (is_demo, tanpa sandi; email ke domain cadangan selalu
//     disuppress mailer), registrasi confirmed lewat aturan jalur event gratis
//     (seats.Lock + seats.Check, consent privasi, outbox ticket.requested) agar
//     tiket terbit lewat worker seperti biasa. Tanpa payment/ledger/sertifikat.
//
// Idempoten: org/akun/event memakai slug/email tetap (ON CONFLICT); pendaftar
// hanya ditambah sampai target per event. Event yang sudah ada tidak digeser.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	mrand "math/rand/v2"
	"net/url"
	"strings"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/events/seats"
	"github.com/daaandiii/eventbemhim/backend/internal/outbox"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
	"github.com/daaandiii/eventbemhim/backend/internal/registration"
)

const (
	// contohMarker mengawali deskripsi dan ringkasan setiap event contoh.
	contohMarker = "Event contoh untuk memperkenalkan EventBEMHIM."
	// contohOwnerEmail: pembuat event contoh (is_demo, tanpa sandi, tidak bisa masuk).
	contohOwnerEmail = "tim.contoh@example.com"
	contohOwnerName  = "Tim Contoh EventBEMHIM"
	// contohUserFmt: peserta sintetis contoh (berbeda dari peserta demo pesertaNNN).
	contohUserFmt = "peserta.contoh%03d@example.com"
)

var wibZone = time.FixedZone("WIB", 7*3600)

type contohEvent struct {
	Slug, Title, Summary, Body, Venue, OrgSlug string
	ContactName, ContactEmail                  string
	Day                                        int // hari dari hari ini (WIB)
	Hour, Minute                               int // jam mulai WIB
	Duration                                   time.Duration
	Capacity                                   int
	FillPct                                    int // persen kapasitas yang diisi pendaftar contoh (10..60)
	PriceIDR                                   int64
	RegClosed                                  bool // pendaftaran sudah ditutup (event berbayar contoh)
}

var contohEvents = []contohEvent{
	{Slug: "seminar-literasi-digital-bem", Title: "Seminar Nasional Literasi Digital Mahasiswa",
		Summary: "Seminar tentang cara mahasiswa memilah informasi dan menjaga jejak digital.",
		Body: "Seminar ini membahas cara mahasiswa memilah informasi di media sosial, mengenali hoaks, dan menjaga jejak digital sejak bangku kuliah. " +
			"Pembicara berasal dari kalangan akademisi dan praktisi media. Peserta mendapat sesi tanya jawab dan materi presentasi setelah acara.",
		Venue: "Aula Utama UNIPI", OrgSlug: "bem-unipi", ContactName: "Panitia Seminar BEM", ContactEmail: "seminar.bem@example.com",
		Day: 4, Hour: 9, Duration: 3*time.Hour + 30*time.Minute, Capacity: 200, FillPct: 35},
	{Slug: "workshop-desain-ui-figma-hima", Title: "Workshop Desain Antarmuka dengan Figma",
		Summary: "Praktik langsung merancang antarmuka aplikasi dari wireframe hingga prototipe.",
		Body: "Workshop praktik merancang antarmuka aplikasi seluler dengan Figma, mulai dari wireframe, komponen, hingga prototipe interaktif. " +
			"Peserta membawa laptop sendiri dan akun Figma gratis. Kuota dibatasi agar pendampingan tetap maksimal.",
		Venue: "Lab Komputer Gedung B", OrgSlug: "hima-ti", ContactName: "Divisi Pendidikan HIMA TI", ContactEmail: "workshop.hima@example.com",
		Day: 9, Hour: 13, Duration: 3 * time.Hour, Capacity: 40, FillPct: 55},
	{Slug: "pelatihan-public-speaking-bem", Title: "Pelatihan Public Speaking untuk Pengurus Organisasi",
		Summary: "Latihan berbicara di depan umum, menyusun materi, dan memandu rapat.",
		Body: "Pelatihan ini melatih pengurus organisasi berbicara di depan umum, menyusun materi singkat, dan memandu rapat dengan efektif. " +
			"Setiap peserta mendapat kesempatan praktik dan masukan langsung dari fasilitator.",
		Venue: "Ruang Seminar Gedung A Lantai 3", OrgSlug: "bem-unipi", ContactName: "Biro PSDM BEM", ContactEmail: "psdm.bem@example.com",
		Day: 13, Hour: 9, Duration: 4 * time.Hour, Capacity: 60, FillPct: 45},
	{Slug: "lomba-karya-tulis-ilmiah-bem", Title: "Lomba Karya Tulis Ilmiah Mahasiswa",
		Summary: "Presentasi final karya tulis ilmiah antarprogram studi di hadapan dewan juri.",
		Body: "Babak final lomba karya tulis ilmiah antarprogram studi dengan tema inovasi kampus berkelanjutan. " +
			"Finalis mempresentasikan karyanya di hadapan dewan juri, dan penonton dapat mendaftar untuk menyaksikan langsung. " +
			"Pengumuman pemenang dilakukan di akhir acara.",
		Venue: "Auditorium UNIPI", OrgSlug: "bem-unipi", ContactName: "Kementerian Riset BEM", ContactEmail: "riset.bem@example.com",
		Day: 20, Hour: 8, Duration: 7 * time.Hour, Capacity: 120, FillPct: 20},
	{Slug: "bakti-sosial-donor-darah-bem", Title: "Bakti Sosial dan Donor Darah Kampus",
		Summary: "Donor darah bersama dan pengumpulan donasi kebutuhan pokok untuk warga sekitar kampus.",
		Body: "Kegiatan donor darah bersama unit transfusi darah setempat dan pengumpulan donasi kebutuhan pokok untuk warga sekitar kampus. " +
			"Calon pendonor diharapkan sarapan terlebih dahulu dan membawa kartu identitas.",
		Venue: "Halaman Gedung Rektorat UNIPI", OrgSlug: "bem-unipi", ContactName: "Kementerian Sosial BEM", ContactEmail: "baksos.bem@example.com",
		Day: 27, Hour: 7, Minute: 30, Duration: 5 * time.Hour, Capacity: 150, FillPct: 15},
	{Slug: "webinar-karier-bidang-data-hima", Title: "Webinar Karier di Bidang Data",
		Summary: "Diskusi daring tentang jalur karier analis data dan cara membangun portofolio.",
		Body: "Webinar daring tentang jalur karier analis data, ilmuwan data, dan rekayasa data bersama alumni yang bekerja di industri. " +
			"Sesi membahas keterampilan yang dicari perusahaan dan cara membangun portofolio sejak kuliah. Tautan Zoom dikirim kepada peserta terdaftar.",
		Venue: "Daring (Zoom)", OrgSlug: "hima-ti", ContactName: "Divisi Karier HIMA TI", ContactEmail: "karier.hima@example.com",
		Day: 38, Hour: 19, Duration: 2 * time.Hour, Capacity: 200, FillPct: 25},
	// Berbayar, tetapi pendaftaran sengaja sudah ditutup: tidak ada orang sungguhan
	// yang bisa membayar event contoh di Tripay produksi. Tanpa pendaftar.
	{Slug: "seminar-nasional-inovasi-kampus-bem", Title: "Seminar Nasional Teknologi dan Inovasi Kampus",
		Summary: "Seminar berbayar tentang pemanfaatan teknologi untuk inovasi layanan kampus.",
		Body: "Seminar berbayar yang membahas pemanfaatan teknologi untuk inovasi layanan kampus bersama pembicara dari perguruan tinggi dan industri. " +
			"Pendaftaran event contoh ini sengaja ditutup sehingga tidak ada pembayaran yang dapat dilakukan.",
		Venue: "Auditorium UNIPI", OrgSlug: "bem-unipi", ContactName: "Panitia Seminar Nasional BEM", ContactEmail: "semnas.bem@example.com",
		Day: 34, Hour: 8, Minute: 30, Duration: 6 * time.Hour, Capacity: 150, PriceIDR: 25000, RegClosed: true},
}

var (
	contohFirst = []string{"Ahmad", "Aisyah", "Bagas", "Bunga", "Cahya", "Dimas", "Dinda", "Eko", "Fadli", "Farah",
		"Galih", "Hana", "Ilham", "Intan", "Jihan", "Kevin", "Laras", "Maulana", "Nabila", "Naufal",
		"Oktaviani", "Putra", "Qori", "Rani", "Reza", "Salsabila", "Taufik", "Ulfa", "Vina", "Wulan", "Yoga", "Zahra"}
	contohLast = []string{"Ramadhan", "Lestari", "Firmansyah", "Puspitasari", "Hakim", "Anggraini", "Kurniawan",
		"Maharani", "Prasetyo", "Safitri", "Gunawan", "Utami", "Santoso", "Fitriani", "Hermawan", "Nurhaliza"}
)

// contohUser mengembalikan email dan nama peserta contoh ke-i (deterministik).
func contohUser(i int) (email, name string) {
	r := mrand.New(mrand.NewPCG(0x5eed_c0_70, uint64(i)+1))
	return fmt.Sprintf(contohUserFmt, i+1), contohFirst[r.IntN(len(contohFirst))] + " " + contohLast[r.IntN(len(contohLast))]
}

// contohTarget: jumlah pendaftar contoh untuk event (0 untuk event tertutup).
func contohTarget(e contohEvent) int {
	if e.RegClosed || e.PriceIDR > 0 {
		return 0
	}
	return e.Capacity * e.FillPct / 100
}

// contohPoolSize: jumlah akun peserta contoh = target terbesar (akun dipakai lintas event).
func contohPoolSize() int {
	n := 0
	for _, e := range contohEvents {
		n = max(n, contohTarget(e))
	}
	return n
}

// contohSchedule menghitung mulai/selesai event (WIB) relatif terhadap now.
func contohSchedule(e contohEvent, now time.Time) (starts, ends time.Time) {
	w := now.In(wibZone)
	day := time.Date(w.Year(), w.Month(), w.Day(), 0, 0, 0, 0, wibZone).AddDate(0, 0, e.Day)
	starts = day.Add(time.Duration(e.Hour)*time.Hour + time.Duration(e.Minute)*time.Minute).UTC()
	return starts, starts.Add(e.Duration)
}

// contohWindow: jendela pendaftaran. Event gratis: dibuka 7 hari lalu, ditutup 2 jam
// sebelum mulai. Event berbayar contoh: dibuka 14 hari lalu, ditutup 1 hari lalu.
func contohWindow(e contohEvent, now, starts time.Time) (opens, closes time.Time) {
	if e.RegClosed {
		return now.Add(-14 * 24 * time.Hour), now.Add(-24 * time.Hour)
	}
	return now.Add(-7 * 24 * time.Hour), starts.Add(-2 * time.Hour)
}

func baseHost(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	b, err := platform.ParseBaseURL(raw)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(b.String())
	if err != nil {
		return "", errors.New("PUBLIC_BASE_URL tidak valid")
	}
	return strings.ToLower(u.Hostname()), nil
}

// contohGuard: CONTOH_CONFIRM wajib sama dengan host PUBLIC_BASE_URL (host lokal
// localhost/127.0.0.1/::1 dianggap setara). Tidak memeriksa DEMO_MODE.
func contohGuard(get platform.Getenv) error {
	host, err := baseHost(get("PUBLIC_BASE_URL"))
	if err != nil {
		return fmt.Errorf("seed --contoh ditolak: %w", err)
	}
	if host == "" {
		return errors.New("seed --contoh ditolak: PUBLIC_BASE_URL kosong")
	}
	confirm := strings.ToLower(strings.TrimSpace(get("CONTOH_CONFIRM")))
	if confirm == "" {
		return fmt.Errorf("seed --contoh ditolak: setel CONTOH_CONFIRM=%s untuk mengonfirmasi instans tujuan", host)
	}
	if confirm == host || (localHosts[confirm] && localHosts[host]) {
		return nil
	}
	return fmt.Errorf("seed --contoh ditolak: CONTOH_CONFIRM (%s) tidak sama dengan host PUBLIC_BASE_URL (%s)", confirm, host)
}

// validContactEmail: pemeriksaan longgar PDP_CONTACT_EMAIL (CHECK skema: 3..254).
func validContactEmail(s string) bool {
	at := strings.LastIndex(s, "@")
	return len(s) >= 3 && len(s) <= 254 && at > 0 && at < len(s)-1 && !strings.ContainsAny(s, " \t\r\n<>")
}

// contohSummary adalah ringkasan hasil mode contoh.
type contohSummary struct {
	OrgsCreated, OrgContactFilled int
	EventsCreated, EventsExisting int
	UsersReady                    int
	RegsAdded, RegsTotal          int
	Skipped                       []string
}

func runContoh(ctx context.Context, get platform.Getenv, log *slog.Logger, out io.Writer) error {
	if err := contohGuard(get); err != nil {
		return err
	}
	dsn := platform.Secret(strings.TrimSpace(get("DATABASE_URL")))
	if dsn.IsZero() {
		return errors.New("variabel wajib hilang: DATABASE_URL")
	}
	keys, err := audit.ParseKeys(get("AUDIT_HMAC_KEY"))
	if err != nil {
		return fmt.Errorf("AUDIT_HMAC_KEY tidak valid: %w", err)
	}
	pdpEmail := strings.TrimSpace(get("PDP_CONTACT_EMAIL"))
	if pdpEmail != "" && !validContactEmail(pdpEmail) {
		log.Warn("PDP_CONTACT_EMAIL tidak valid; kontak org dibiarkan kosong")
		pdpEmail = ""
	}
	pool, err := platform.ConnectDB(ctx, log, dsn, 2, 60*time.Second)
	if err != nil {
		return err
	}
	defer pool.Close()
	d := db.New(pool, audit.NewChain(keys, log), log)
	now := time.Now().UTC().Truncate(time.Minute)

	var sum contohSummary
	err = d.InTx(ctx, func(tx *db.Tx) error {
		sum = contohSummary{}
		orgIDs, err := contohOrgs(ctx, tx, pdpEmail, &sum)
		if err != nil {
			return err
		}
		owner, err := contohAccount(ctx, tx, contohOwnerEmail, contohOwnerName, now)
		if err != nil {
			return err
		}
		if owner == nil {
			return fmt.Errorf("akun %s sudah ada dan bukan buatan seed; mode contoh dihentikan tanpa perubahan", contohOwnerEmail)
		}
		users := make([]*uuid.UUID, contohPoolSize())
		for i := range users {
			email, name := contohUser(i)
			if users[i], err = contohAccount(ctx, tx, email, name, now); err != nil {
				return err
			}
			if users[i] == nil {
				sum.Skipped = append(sum.Skipped, maskEmail(email))
			} else {
				sum.UsersReady++
			}
		}
		for _, e := range contohEvents {
			if err := contohEventSeed(ctx, tx, log, e, orgIDs[e.OrgSlug], *owner, users, now, &sum); err != nil {
				return fmt.Errorf("event %s: %w", e.Slug, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	log.Info("seed contoh diterapkan", slog.Int("events_baru", sum.EventsCreated), slog.Int("events_ada", sum.EventsExisting),
		slog.Int("pendaftar_baru", sum.RegsAdded), slog.Int("pendaftar_total", sum.RegsTotal))
	fmt.Fprintf(out, "Ringkasan seed contoh:\n")
	fmt.Fprintf(out, "  organisasi dibuat      : %d (kontak dilengkapi: %d)\n", sum.OrgsCreated, sum.OrgContactFilled)
	free, closed := 0, 0
	for _, e := range contohEvents {
		if e.RegClosed {
			closed++
		} else {
			free++
		}
	}
	fmt.Fprintf(out, "  event dibuat / sudah ada: %d / %d (gratis %d, berbayar pendaftaran ditutup %d)\n",
		sum.EventsCreated, sum.EventsExisting, free, closed)
	fmt.Fprintf(out, "  akun peserta contoh    : %d (dilewati %d)\n", sum.UsersReady, len(sum.Skipped))
	fmt.Fprintf(out, "  pendaftar baru / total : %d / %d (tiket terbit lewat worker)\n", sum.RegsAdded, sum.RegsTotal)
	return nil
}

// contohOrgs menjamin dua org ada. Org yang sudah ada tidak diubah selain
// melengkapi contact_email yang kosong dengan PDP_CONTACT_EMAIL.
func contohOrgs(ctx context.Context, tx *db.Tx, pdpEmail string, sum *contohSummary) (map[string]uuid.UUID, error) {
	ids := map[string]uuid.UUID{}
	for _, o := range orgs {
		var contact *string
		if pdpEmail != "" {
			contact = &pdpEmail
		}
		id, err := scanID(tx.QueryRow(ctx, `INSERT INTO organizations (slug, name, short_code, contact_email) VALUES ($1, $2, $3, $4)
			ON CONFLICT DO NOTHING RETURNING id::text`, o.Slug, o.Name, o.ShortCode, contact))
		switch {
		case err == nil:
			sum.OrgsCreated++
			tx.Audit(seedAudit("org.seeded", "organization", id.String(), nil, &id, nil,
				map[string]any{"slug": o.Slug, "mode": "contoh"}))
		case errors.Is(err, pgx.ErrNoRows):
			id, err = scanID(tx.QueryRow(ctx, `SELECT id::text FROM organizations WHERE slug = $1`, o.Slug))
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, fmt.Errorf("org %s tidak bisa dibuat (short_code %s sudah dipakai org lain)", o.Slug, o.ShortCode)
			}
			if err != nil {
				return nil, fmt.Errorf("organizations %s: %w", o.Slug, err)
			}
			if contact != nil {
				tag, err := tx.Exec(ctx, `UPDATE organizations SET contact_email = $2, updated_at = now()
					WHERE id = $1::uuid AND contact_email IS NULL`, id.String(), *contact)
				if err != nil {
					return nil, fmt.Errorf("kontak org %s: %w", o.Slug, err)
				}
				if tag.RowsAffected() > 0 {
					sum.OrgContactFilled++
					tx.Audit(seedAudit("org.contact_completed", "organization", id.String(), nil, &id, nil,
						map[string]any{"fields": []string{"contact_email"}, "mode": "contoh"}))
				}
			}
		default:
			return nil, fmt.Errorf("organizations %s: %w", o.Slug, err)
		}
		ids[o.Slug] = id
	}
	return ids, nil
}

// contohAccount meng-upsert akun sintetis is_demo tanpa sandi (tidak bisa masuk:
// tanpa password_hash, email domain cadangan tidak pernah menerima OTP, dan akun
// is_demo ditolak saat DEMO_MODE=false). nil = email dipakai akun bukan buatan seed.
func contohAccount(ctx context.Context, tx *db.Tx, email, name string, now time.Time) (*uuid.UUID, error) {
	created := now.Add(-14 * 24 * time.Hour)
	var id string
	var inserted bool
	err := tx.QueryRow(ctx, `INSERT INTO users (email, full_name, role, email_verified_at, created_via, is_demo, adult_confirmed_at, created_at)
		VALUES ($1, $2, 'participant', $3, 'seed', true, $3, $3)
		ON CONFLICT (email) DO UPDATE SET updated_at = users.updated_at
		WHERE users.created_via = 'seed' AND users.is_demo
		RETURNING id::text, (xmax = 0)`, email, name, created).Scan(&id, &inserted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("users contoh: %w", err)
	}
	uid := uuid.MustParse(id)
	if inserted {
		tx.Audit(seedAudit("user.seeded", "user", id, &uid, nil, nil, map[string]any{"role": "participant", "mode": "contoh"}))
	}
	// Persetujuan privasi tingkat akun, setara formulir daftar (tidak menimpa penarikan).
	if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version, created_at)
		SELECT $1::uuid, 'privacy_notice', true, $2, $3
		WHERE NOT EXISTS (SELECT 1 FROM consents WHERE user_id = $1::uuid AND purpose = 'privacy_notice' AND event_id IS NULL)`,
		id, notice.Version, created); err != nil {
		return nil, fmt.Errorf("consents akun contoh: %w", err)
	}
	return &uid, nil
}

func contohEventSeed(ctx context.Context, tx *db.Tx, log *slog.Logger, e contohEvent, org, owner uuid.UUID,
	users []*uuid.UUID, now time.Time, sum *contohSummary) error {
	starts, ends := contohSchedule(e, now)
	opens, closes := contohWindow(e, now, starts)
	summary := contohMarker + " " + e.Summary
	desc := contohMarker + " " + e.Body
	id, err := scanID(tx.QueryRow(ctx, `INSERT INTO events (org_id, slug, title, summary, description, venue, status,
			starts_at, ends_at, timezone, registration_opens_at, registration_closes_at, capacity, price_idr, cert_title,
			contact_name, contact_email, published_at, created_by)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, 'published', $7, $8, 'Asia/Jakarta', $9, $10, $11, $12, $3, $13, $14, $15, $16::uuid)
		ON CONFLICT (slug) DO NOTHING RETURNING id::text`,
		org.String(), e.Slug, e.Title, summary, desc, e.Venue, starts, ends, opens, closes, e.Capacity, e.PriceIDR,
		e.ContactName, e.ContactEmail, now, owner.String()))
	if errors.Is(err, pgx.ErrNoRows) {
		// Sudah ada: hanya dilanjutkan bila event itu buatan mode contoh (pembuat = akun contoh).
		var sid string
		var createdBy *string
		if err := tx.QueryRow(ctx, `SELECT id::text, created_by::text FROM events WHERE slug = $1`, e.Slug).
			Scan(&sid, &createdBy); err != nil {
			return err
		}
		if createdBy == nil || *createdBy != owner.String() {
			log.Warn("slug event contoh dipakai event lain; dilewati tanpa perubahan", slog.String("slug", e.Slug))
			sum.Skipped = append(sum.Skipped, e.Slug)
			return nil
		}
		id = uuid.MustParse(sid)
		sum.EventsExisting++
	} else if err != nil {
		return err
	} else {
		sum.EventsCreated++
		tx.Audit(seedAudit("event.seeded", "event", id.String(), nil, &org, &id,
			map[string]any{"slug": e.Slug, "price_idr": e.PriceIDR, "capacity": e.Capacity, "mode": "contoh",
				"registration_closed": e.RegClosed}))
	}
	return contohRegistrations(ctx, tx, e, id, users, now, sum)
}

// contohRegistrations menambah pendaftar contoh sampai target, mengikuti jalur
// POST /events/{id}/registrations untuk event gratis: kunci event (seats.Lock),
// cek status/jendela/kuota (seats.Check), consent privasi versi terbaru,
// registrasi confirmed, outbox ticket.requested (tiket terbit lewat worker).
func contohRegistrations(ctx context.Context, tx *db.Tx, e contohEvent, eventID uuid.UUID, users []*uuid.UUID,
	now time.Time, sum *contohSummary) error {
	target := contohTarget(e)
	var have int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM registrations r JOIN users u ON u.id = r.user_id
		WHERE r.event_id = $1::uuid AND r.status IN ('pending_payment', 'confirmed')
		  AND u.created_via = 'seed' AND u.is_demo AND u.email LIKE 'peserta.contoh%@example.com'`, eventID.String()).Scan(&have); err != nil {
		return err
	}
	if have >= target {
		sum.RegsTotal += have
		return nil
	}
	var latest string
	if err := tx.QueryRow(ctx, `SELECT version FROM privacy_notices WHERE effective_at <= now()
		ORDER BY effective_at DESC, created_at DESC LIMIT 1`).Scan(&latest); err != nil {
		return fmt.Errorf("pemberitahuan privasi aktif: %w", err)
	}
	// Urutan peserta deterministik per event (pendaftar tidak sama persis antar-event).
	order := mrand.New(mrand.NewPCG(0xc0_70, uint64(len(e.Slug))*0x9e37+uint64(e.Day))).Perm(len(users))
	for _, idx := range order {
		if have >= target {
			break
		}
		uid := users[idx]
		if uid == nil {
			continue
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM registrations WHERE event_id = $1::uuid AND user_id = $2::uuid
			AND status IN ('pending_payment', 'confirmed'))`, eventID.String(), uid.String()).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		var fullName string
		if err := tx.QueryRow(ctx, `SELECT full_name FROM users WHERE id = $1::uuid AND erased_at IS NULL FOR UPDATE`,
			uid.String()).Scan(&fullName); errors.Is(err, pgx.ErrNoRows) {
			continue
		} else if err != nil {
			return err
		}
		ev, err := seats.Lock(ctx, tx, eventID)
		if err != nil {
			return err
		}
		if !ev.IsFree() {
			return errors.New("pendaftar contoh hanya untuk event gratis")
		}
		if err := seats.Check(ev, now, false); err != nil {
			return err
		}
		var certName *string
		if n, ok := registration.NormalizeCertificateName(fullName); ok {
			certName = &n
		}
		// Waktu daftar tersebar dalam 6 hari terakhir (setelah pendaftaran dibuka).
		created := now.Add(-time.Duration(1+(have*137)%(6*24*60-1)) * time.Minute)
		regID := uuid.NewV7()
		if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version, event_id, created_at)
			VALUES ($1::uuid, 'privacy_notice', true, $2, $3::uuid, $4)`, uid.String(), latest, eventID.String(), created); err != nil {
			return fmt.Errorf("consents: %w", err)
		}
		u, oid := *uid, ev.OrgID
		tx.Audit(seedAudit("consent.granted", "consent", "privacy_notice", &u, &oid, &eventID,
			map[string]any{"purpose": "privacy_notice", "notice_version": latest, "mode": "contoh"}))
		if _, err := tx.Exec(ctx, `INSERT INTO registrations
			(id, event_id, org_id, user_id, status, amount_idr, certificate_name, confirmed_at, npm_required, created_at, updated_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'confirmed', 0, $5, $6, $7, $6, $6)`,
			regID.String(), eventID.String(), ev.OrgID.String(), uid.String(), certName, created, ev.RequiresNPM); err != nil {
			return fmt.Errorf("registrations: %w", err)
		}
		tx.Audit(seedAudit("registration.created", "registration", regID.String(), &u, &oid, &eventID,
			map[string]any{"status": "confirmed", "amount_idr": 0, "free": true, "npm_required": ev.RequiresNPM, "mode": "contoh"}))
		if err := tx.Emit(outbox.Event{Type: outbox.TicketRequested, AggregateType: "registration", AggregateID: regID.String(),
			CorrelationID: regID.String(), Payload: map[string]any{"registration_id": regID.String()}}); err != nil {
			return fmt.Errorf("outbox: %w", err)
		}
		tx.Audit(seedAudit("registration.confirmed", "registration", regID.String(), &u, &oid, &eventID,
			map[string]any{"reason": "free_event", "mode": "contoh"}))
		have++
		sum.RegsAdded++
	}
	sum.RegsTotal += have
	return nil
}
