// Command seed mengisi data demo minimal (docs/PLAN.md §9, gate G2):
// organisasi BEM UNIPI dan HIMA TI, admin dari ADMIN_EMAILS, panitia demo
// per org, peserta demo terverifikasi, pemberitahuan privasi aktif, serta
// tiga event (A berbayar sedang berlangsung, B gratis, C berbayar sisa 2
// kursi). Idempoten: dijalankan ulang tidak membuat duplikat; event yang
// sudah ada dibiarkan (jadwal tidak digeser).
//
// Env: DATABASE_URL (role app), AUDIT_HMAC_KEY, ADMIN_EMAILS, DEMO_PASSWORD
// (wajib, min 12 karakter). Nilai rahasia tidak pernah dicetak.
//
//	docker compose --profile tools run --rm seed
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// NoticeVersion harus sama dengan web/src/config.ts privacyNotice.version.
const NoticeVersion = "1.0"

// noticeText adalah teks kanonik yang di-hash untuk privacy_notices.sha256.
const noticeText = "Pemberitahuan Privasi Eventbemhim versi 1.0 (2026-10-17)"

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
}

var orgs = []orgSeed{
	{"bem-unipi", "BEM UNIPI", "BEM"},
	{"hima-ti", "HIMA Teknik Informatika", "HIMATI"},
}

var demoUsers = []userSeed{
	{"panitia.bem@example.com", "Panitia BEM Demo", "participant", "bem-unipi", true},
	{"panitia.hima@example.com", "Panitia HIMA Demo", "participant", "hima-ti", true},
	{"peserta@example.com", "Peserta Demo", "participant", "", true},
	{"peserta2@example.com", "Peserta Demo Dua", "participant", "", true},
}

var demoEvents = []eventSeed{
	{"seminar-nasional-bem", "Seminar Nasional Kepemimpinan Mahasiswa", "Seminar berbayar yang sedang berlangsung.",
		"Aula Utama UNIPI", "bem-unipi", -1 * time.Hour, 9 * time.Hour, 150, 25000},
	{"workshop-git-hima", "Workshop Git untuk Pemula", "Workshop gratis untuk mahasiswa.",
		"Lab Komputer 2", "hima-ti", 72 * time.Hour, 3 * time.Hour, 60, 0},
	{"talkshow-karier-bem", "Talkshow Karier Digital", "Talkshow berbayar dengan kursi terbatas.",
		"Ruang Seminar Lt. 3", "bem-unipi", 120 * time.Hour, 2 * time.Hour, 2, 15000},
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
	if err := run(context.Background(), os.Getenv, log); err != nil {
		log.Error("seed gagal", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log.Info("seed selesai")
}

func run(ctx context.Context, get platform.Getenv, log *slog.Logger) error {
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
	sum := sha256.Sum256([]byte(noticeText))
	now := time.Now().UTC().Truncate(time.Minute)

	var adminConflicts []string
	err = d.InTx(ctx, func(tx *db.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO privacy_notices (version, sha256, effective_at)
			VALUES ($1, $2, now() - interval '1 day') ON CONFLICT (version) DO NOTHING`,
			NoticeVersion, hex.EncodeToString(sum[:])); err != nil {
			return fmt.Errorf("privacy_notices: %w", err)
		}
		orgIDs := map[string]uuid.UUID{}
		for _, o := range orgs {
			id, err := scanID(tx.QueryRow(ctx, `INSERT INTO organizations (slug, name, short_code) VALUES ($1, $2, $3)
				ON CONFLICT (slug) DO UPDATE SET name = organizations.name RETURNING id::text`,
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
			if u.OrgSlug != "" {
				org := orgIDs[u.OrgSlug]
				if _, err := tx.Exec(ctx, `INSERT INTO org_members (org_id, user_id) VALUES ($1, $2)
					ON CONFLICT DO NOTHING`, org, id); err != nil {
					return fmt.Errorf("org_members: %w", err)
				}
			}
		}
		for _, e := range demoEvents {
			org := orgIDs[e.OrgSlug]
			starts := now.Add(e.StartsIn)
			var creator *uuid.UUID
			for _, u := range demoUsers {
				if u.OrgSlug == e.OrgSlug {
					id := userIDs[u.Email]
					creator = &id
					break
				}
			}
			id, err := scanID(tx.QueryRow(ctx, `INSERT INTO events (org_id, slug, title, summary, description, venue, status,
					starts_at, ends_at, capacity, price_idr, cert_title, cert_signatories, published_at, created_by)
				VALUES ($1, $2, $3, $4, $4, $5, 'published', $6, $7, $8, $9, $3,
					'[{"name":"Ketua Pelaksana","title":"Ketua Pelaksana","role":"Ketua Pelaksana"}]'::jsonb, now(), $10)
				ON CONFLICT (slug) DO NOTHING RETURNING id::text`,
				org, e.Slug, e.Title, e.Summary, e.Venue, starts, starts.Add(e.Duration), e.Capacity, e.PriceIDR, creator))
			if errors.Is(err, pgx.ErrNoRows) {
				continue // sudah ada
			}
			if err != nil {
				return fmt.Errorf("events %s: %w", e.Slug, err)
			}
			tx.Audit(audit.Entry{ActorType: "system", ActorID: "seed", SourceSystem: "seed", Action: "event.seeded",
				EntityType: "event", EntityID: id.String(), OrgID: &org, EventID: &id,
				Details: map[string]any{"slug": e.Slug, "price_idr": e.PriceIDR, "capacity": e.Capacity}})
		}
		log.Info("seed diterapkan", slog.Int("orgs", len(orgs)), slog.Int("users", len(users)), slog.Int("events", len(demoEvents)))
		return nil
	})
	if err != nil {
		return err
	}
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
