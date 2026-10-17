// Command seed mengisi data demo lengkap (docs/PLAN.md §10.7):
// organisasi BEM UNIPI dan HIMA TI, admin dari ADMIN_EMAILS, panitia demo
// per org, peserta demo terverifikasi beserta consent-nya, empat
// event (A berbayar sedang berlangsung berisi 120 registrasi, B gratis,
// C berbayar sisa 2 kursi, D lampau dengan sertifikat terbit), ledger,
// 1 tiket belum tersinkron, dan 1 pesan contoh DLQ (lihat demo.go).
// Idempoten: dijalankan ulang tidak membuat duplikat; event yang sudah ada
// dibiarkan (jadwal tidak digeser; make demo-reset untuk jadwal segar).
// Tidak pernah menghubungi Tripay (provider pembayaran "seed", simulated).
//
// Pagar produksi (guard.go): ditolak kecuali DEMO_MODE=true dan PUBLIC_BASE_URL
// menunjuk localhost/127.0.0.1 (atau DEMO_HOST_VERIFIED=1 dari scripts/demo
// setelah memeriksa penanda .demo-host). Pemberitahuan privasi aktif dibuat
// migrasi 00080; seed hanya meng-upsert baris yang sama (auth.NoticeV1).
//
// Env: DEMO_MODE, PUBLIC_BASE_URL, DATABASE_URL (role app), AUDIT_HMAC_KEY,
// ADMIN_EMAILS, DEMO_PASSWORD (wajib, min 12 karakter), DEMO_EVENT_HOURS
// (opsional, default 8), DEMO_HOST_VERIFIED (hanya dari scripts/demo).
// Nilai rahasia tidak pernah dicetak.
//
//	make seed        # scripts/demo/seed.sh --seed-only: pagar host lalu compose run seed
//	make demo-seed   # seed + gerbang Event A + self-check
//
// Mode lain: `seed --contoh` (contoh.go) mengisi data contoh yang aman untuk
// produksi (event gratis + 1 event berbayar berpendaftaran tertutup) tanpa
// DEMO_MODE, dengan pagar CONTOH_CONFIRM=<host PUBLIC_BASE_URL>. Lihat
// docs/ops/contoh.md dan scripts/ops/contoh.sh.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	mrand "math/rand/v2"
	"os"
	"strings"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/auth"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// notice adalah pemberitahuan privasi yang dirujuk consent demo; barisnya dibuat
// migrasi 00080 dengan nilai yang sama (versi = web/src/config.ts privacyNotice).
var notice = auth.NoticeV1

type orgSeed struct{ Slug, Name, ShortCode string }

type userSeed struct {
	Email, Name, Role, OrgSlug string
	Demo                       bool
}

type eventSeed struct {
	Slug, Title, Summary, Venue, OrgSlug string
	StartsIn, Duration                   time.Duration
	Capacity                             int
	PriceIDR                             int64
	Closed                               bool // event lampau yang sudah ditutup (Event D)
}

var orgs = []orgSeed{
	{"bem-unipi", "BEM UNIPI", "BEM"},
	{"hima-ti", "HIMA Teknologi Informasi", "HIMATI"},
}

var demoUsers = []userSeed{
	{"panitia.bem@example.com", "Panitia BEM Demo", "participant", "bem-unipi", true},
	{"panitia.hima@example.com", "Panitia HIMA Demo", "participant", "hima-ti", true},
	{"peserta@example.com", "Peserta Demo", "participant", "", true},
	{"peserta2@example.com", "Peserta Demo Dua", "participant", "", true},
	// Satu akun demo per peran panitia selain ketua (BL-60), di org BEM.
	{"bendahara@example.com", "Bendahara BEM Demo", "participant", "bem-unipi", true},
	{"sekretaris@example.com", "Sekretaris BEM Demo", "participant", "bem-unipi", true},
	{"gerbang@example.com", "Petugas Gerbang BEM Demo", "participant", "bem-unipi", true},
	{"anggota@example.com", "Anggota BEM Demo", "participant", "bem-unipi", true},
}

// demoOrgRoles adalah peran panitia akun demo (BL-60); akun lain yang punya
// OrgSlug menjadi ketua.
var demoOrgRoles = map[string]string{
	"bendahara@example.com":  "bendahara",
	"sekretaris@example.com": "sekretaris",
	"gerbang@example.com":    "gerbang",
	"anggota@example.com":    "anggota",
}

func demoOrgRole(email string) string {
	if r, ok := demoOrgRoles[email]; ok {
		return r
	}
	return "ketua"
}

var demoEvents = []eventSeed{
	{"seminar-nasional-bem", "Seminar Nasional Kepemimpinan Mahasiswa", "Seminar berbayar yang sedang berlangsung.",
		"Aula Utama UNIPI", "bem-unipi", -1 * time.Hour, 9 * time.Hour, 150, 25000, false},
	{"workshop-git-hima", "Workshop Git untuk Pemula", "Workshop gratis untuk mahasiswa.",
		"Lab Komputer 2", "hima-ti", 72 * time.Hour, 3 * time.Hour, 60, 0, false},
	{"talkshow-karier-bem", "Talkshow Karier Digital", "Talkshow berbayar dengan kursi terbatas.",
		"Ruang Seminar Lt. 3", "bem-unipi", 120 * time.Hour, 2 * time.Hour, 2, 15000, false},
	{eventDSlug, "Webinar Keamanan Siber untuk Mahasiswa", "Webinar yang sudah selesai; sertifikat peserta telah terbit.",
		"Daring (Zoom)", "hima-ti", -14 * 24 * time.Hour, 3 * time.Hour, 80, 0, true},
}

// scanID memindai kolom id::text ke uuid (stdlib).
func scanID(row pgx.Row) (uuid.UUID, error) {
	var s string
	if err := row.Scan(&s); err != nil {
		return uuid.UUID{}, err
	}
	return uuid.Parse(s)
}

func main() {
	log := platform.NewLogger(os.Stdout, "seed")
	fs := flag.NewFlagSet("seed", flag.ContinueOnError)
	contoh := fs.Bool("contoh", false, "data contoh aman-produksi (event gratis + 1 berbayar tertutup); butuh CONTOH_CONFIRM=<host PUBLIC_BASE_URL>")
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if fs.NArg() > 0 {
		log.Error("argumen tidak dikenal", slog.String("arg", fs.Arg(0)))
		os.Exit(2)
	}
	var err error
	if *contoh {
		err = runContoh(context.Background(), os.Getenv, log, os.Stdout)
	} else {
		err = run(context.Background(), os.Getenv, log)
	}
	if err != nil {
		log.Error("seed gagal", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log.Info("seed selesai")
}

func run(ctx context.Context, get platform.Getenv, log *slog.Logger) error {
	if err := demoGuard(get); err != nil {
		return err
	}
	dsn := platform.Secret(strings.TrimSpace(get("DATABASE_URL")))
	if dsn.IsZero() {
		return errors.New("variabel wajib hilang: DATABASE_URL")
	}
	password := get("DEMO_PASSWORD")
	if len(password) < 12 {
		return errors.New("DEMO_PASSWORD wajib diisi (min 12 karakter)")
	}
	keys, err := audit.ParseKeys(get("AUDIT_HMAC_KEY"))
	if err != nil {
		return fmt.Errorf("AUDIT_HMAC_KEY tidak valid: %w", err)
	}
	var admins []string
	for _, e := range strings.Split(get("ADMIN_EMAILS"), ",") {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
			admins = append(admins, e)
		}
	}
	pool, err := platform.ConnectDB(ctx, log, dsn, 2, 60*time.Second)
	if err != nil {
		return err
	}
	defer pool.Close()
	d := db.New(pool, audit.NewChain(keys, log), log)

	hash, err := authn.HashPassword(password)
	if err != nil {
		return err
	}
	users := append([]userSeed{}, demoUsers...)
	for i, a := range admins {
		users = append(users, userSeed{a, fmt.Sprintf("Admin %d", i+1), "admin", "", false})
	}
	now := time.Now().UTC().Truncate(time.Minute)
	hours := eventHours(get)

	var adminConflicts []string
	err = d.InTx(ctx, func(tx *db.Tx) error {
		// Biasanya sudah ada dari migrasi 00080 (DO NOTHING); baris lama tidak diubah.
		if _, err := tx.Exec(ctx, `INSERT INTO privacy_notices (version, sha256, effective_at)
			VALUES ($1, $2, $3) ON CONFLICT (version) DO NOTHING`,
			notice.Version, notice.SHA256(), notice.EffectiveAt); err != nil {
			return fmt.Errorf("privacy_notices: %w", err)
		}
		orgIDs := map[string]uuid.UUID{}
		for _, o := range orgs {
			id, err := scanID(tx.QueryRow(ctx, `INSERT INTO organizations (slug, name, short_code) VALUES ($1, $2, $3)
				ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name RETURNING id::text`,
				o.Slug, o.Name, o.ShortCode))
			if err != nil {
				return fmt.Errorf("organizations %s: %w", o.Slug, err)
			}
			orgIDs[o.Slug] = id
			tx.Audit(audit.Entry{ActorType: "system", ActorID: "seed", SourceSystem: "seed", Action: "org.seeded",
				EntityType: "organization", EntityID: id.String(), OrgID: &id})
		}
		userIDs := map[string]uuid.UUID{}
		for _, u := range users {
			// Hanya baris buatan seed yang boleh diperbarui. Akun yang sudah ada dan
			// BUKAN buatan seed tidak pernah diverifikasi, dipromosikan, atau diubah
			// sandinya (cegah account pre-hijacking; temuan SEC-SEED-ADMIN).
			id, err := scanID(tx.QueryRow(ctx, `INSERT INTO users (email, full_name, role, email_verified_at, password_hash, created_via, is_demo, adult_confirmed_at)
				VALUES ($1, $2, $3, now(), $4, 'seed', $5, now())
				ON CONFLICT (email) DO UPDATE SET
					email_verified_at = COALESCE(users.email_verified_at, now()),
					role = CASE WHEN EXCLUDED.role = 'admin' THEN 'admin' ELSE users.role END,
					updated_at = now()
				WHERE users.created_via = 'seed'
				RETURNING id::text`, u.Email, u.Name, u.Role, hash, u.Demo))
			if errors.Is(err, pgx.ErrNoRows) {
				var verified bool
				if err := tx.QueryRow(ctx, `SELECT id::text, email_verified_at IS NOT NULL FROM users WHERE email = $1`, u.Email).
					Scan(new(string), &verified); err != nil {
					return fmt.Errorf("users (akun yang sudah ada): %w", err)
				}
				if verified {
					log.Info("akun milik pengguna sudah ada dan terverifikasi; dibiarkan apa adanya", slog.String("email", maskEmail(u.Email)))
				} else {
					log.Warn("akun sudah ada, belum terverifikasi, dan bukan buatan seed; dilewati tanpa verifikasi/promosi",
						slog.String("email", maskEmail(u.Email)), slog.String("role", u.Role))
					if u.Role == "admin" {
						adminConflicts = append(adminConflicts, maskEmail(u.Email))
					}
				}
				continue
			}
			if err != nil {
				return fmt.Errorf("users: %w", err)
			}
			userIDs[u.Email] = id
			tx.Audit(audit.Entry{ActorType: "system", ActorID: "seed", SourceSystem: "seed", Action: "user.seeded",
				EntityType: "user", EntityID: id.String(), SubjectUserID: &id, Details: map[string]any{"role": u.Role}})
			// Persetujuan privasi tingkat akun, setara formulir daftar, agar /me akun demo
			// tidak meminta persetujuan (privacy_consent_required, BL-80). Idempoten dan
			// tidak menimpa penarikan yang sudah ada.
			if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, granted, notice_version)
				SELECT $1::uuid, 'privacy_notice', true, $2
				WHERE NOT EXISTS (SELECT 1 FROM consents WHERE user_id = $1::uuid AND purpose = 'privacy_notice' AND event_id IS NULL)`,
				id.String(), notice.Version); err != nil {
				return fmt.Errorf("consents akun: %w", err)
			}
			if u.OrgSlug != "" {
				org := orgIDs[u.OrgSlug]
				if _, err := tx.Exec(ctx, `INSERT INTO org_members (org_id, user_id, role) VALUES ($1, $2, $3)
					ON CONFLICT (org_id, user_id) DO UPDATE SET role = EXCLUDED.role`, org, id, demoOrgRole(u.Email)); err != nil {
					return fmt.Errorf("org_members: %w", err)
				}
			}
		}
		events := map[string]eventRow{}
		for _, e := range demoEvents {
			org := orgIDs[e.OrgSlug]
			starts := now.Add(e.StartsIn)
			ends := starts.Add(e.Duration)
			if e.Slug == eventASlug {
				ends = now.Add(time.Duration(hours) * time.Hour) // sedang berlangsung: selesai now + DEMO_EVENT_HOURS
			}
			status, publishedAt := "published", now
			var closedAt *time.Time
			if e.Closed {
				status, publishedAt = "closed", starts.Add(-20*24*time.Hour)
				c := ends.Add(2 * time.Hour)
				closedAt = &c
			}
			var creator *uuid.UUID
			for _, u := range demoUsers {
				if u.OrgSlug == e.OrgSlug {
					id := userIDs[u.Email]
					creator = &id
					break
				}
			}
			id, err := scanID(tx.QueryRow(ctx, `INSERT INTO events (org_id, slug, title, summary, description, venue, status,
					starts_at, ends_at, capacity, price_idr, cert_title, cert_signatories, published_at, closed_at, created_by)
				VALUES ($1, $2, $3, $4, $4, $5, $11, $6, $7, $8, $9, $3,
					'[{"name":"Ketua Pelaksana","title":"Ketua Pelaksana","role":"Ketua Pelaksana"}]'::jsonb, $12, $13, $10)
				ON CONFLICT (slug) DO NOTHING RETURNING id::text`,
				org, e.Slug, e.Title, e.Summary, e.Venue, starts, ends, e.Capacity, e.PriceIDR, creator,
				status, publishedAt, closedAt))
			if errors.Is(err, pgx.ErrNoRows) {
				// Sudah ada: jadwal tidak digeser (make demo-reset untuk jadwal segar).
				var row eventRow
				var sid, soid string
				if err := tx.QueryRow(ctx, `SELECT id::text, org_id::text, starts_at, ends_at, price_idr FROM events WHERE slug = $1`, e.Slug).
					Scan(&sid, &soid, &row.StartsAt, &row.EndsAt, &row.Price); err != nil {
					return fmt.Errorf("events %s (sudah ada): %w", e.Slug, err)
				}
				row.ID, row.OrgID = uuid.MustParse(sid), uuid.MustParse(soid)
				events[e.Slug] = row
				continue
			}
			if err != nil {
				return fmt.Errorf("events %s: %w", e.Slug, err)
			}
			events[e.Slug] = eventRow{ID: id, OrgID: org, StartsAt: starts, EndsAt: ends, Price: e.PriceIDR}
			tx.Audit(audit.Entry{ActorType: "system", ActorID: "seed", SourceSystem: "seed", Action: "event.seeded",
				EntityType: "event", EntityID: id.String(), OrgID: &org, EventID: &id,
				Details: map[string]any{"slug": e.Slug, "price_idr": e.PriceIDR, "capacity": e.Capacity}})
		}
		a, b := deterministicSeed(now)
		dc := &demoCtx{tx: tx, log: log, now: now, rng: mrand.New(mrand.NewPCG(a, b)), orgs: orgIDs, users: userIDs, events: events}
		if err := dc.seedBulkUsers(ctx); err != nil {
			return err
		}
		var actor *uuid.UUID
		if id, ok := userIDs["panitia.bem@example.com"]; ok {
			actor = &id
		}
		if err := dc.seedEventA(ctx, actor); err != nil {
			return fmt.Errorf("event A: %w", err)
		}
		if err := dc.seedEventD(ctx); err != nil {
			return fmt.Errorf("event D: %w", err)
		}
		if err := dc.seedUnsyncedTicket(ctx); err != nil {
			return fmt.Errorf("tiket belum tersinkron: %w", err)
		}
		if err := dc.seedDLQMessage(ctx); err != nil {
			return err
		}
		log.Info("seed diterapkan", slog.Int("orgs", len(orgs)), slog.Int("users", len(users)+bulkParticipants),
			slog.Int("events", len(demoEvents)), slog.Int("event_hours", hours))
		return nil
	})
	if err != nil {
		return err
	}
	n, err := issueCertificates(ctx, d, log, get)
	if err != nil {
		return fmt.Errorf("sertifikat Event D: %w", err)
	}
	log.Info("sertifikat Event D", slog.Int("terbit_baru", n))
	if len(adminConflicts) > 0 {
		return fmt.Errorf("akun admin %s sudah ada tetapi belum terverifikasi dan bukan buatan seed; seed tidak memverifikasi/mempromosikannya. "+
			"Hapus akun tersebut atau verifikasi lewat OTP, lalu jalankan seed lagi", strings.Join(adminConflicts, ", "))
	}
	return nil
}

// maskEmail menyamarkan email untuk log (a***@domain).
func maskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at <= 0 {
		return "***"
	}
	return email[:1] + "***" + email[at:]
}
