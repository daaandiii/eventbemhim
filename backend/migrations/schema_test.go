package migrations

import (
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Tes statis tanpa DB: urutan versi, penanda goose, dan potongan DDL kontrak platform.
// Perilaku sebenarnya diuji di migrations_integration_test.go (build tag integration).
func TestMigrationFilesWellFormed(t *testing.T) {
	names, err := fs.Glob(FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	// Migrasi yang sudah rilis tidak boleh hilang, berganti nama, atau disisipi;
	// migrasi baru wajib bernomor lebih besar dan bernama <5 digit>_<slug>.sql.
	released := []string{
		"00001_init.sql", "00002_platform.sql", "00010_identity.sql", "00020_events_registrations.sql",
		"00030_payments_ledger.sql", "00040_tickets.sql", "00050_attendance_certificates.sql", "00060_views.sql",
		"00070_event_slug.sql",
	}
	sort.Strings(names)
	if len(names) < len(released) || strings.Join(names[:len(released)], ",") != strings.Join(released, ",") {
		t.Fatalf("berkas migrasi = %v, harus diawali %v", names, released)
	}
	wellNamed := regexp.MustCompile(`^\d{5}_[a-z0-9_]+\.sql$`)
	for i, n := range names {
		if !wellNamed.MatchString(n) {
			t.Errorf("%s: nama migrasi harus <5 digit>_<slug>.sql", n)
		}
		if i > 0 && n[:5] == names[i-1][:5] {
			t.Errorf("%s dan %s: nomor versi ganda", names[i-1], n)
		}
	}
	for _, n := range names {
		b, err := fs.ReadFile(FS, n)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		up, down := strings.Index(s, "-- +goose Up"), strings.Index(s, "-- +goose Down")
		if up < 0 || down < 0 || down < up {
			t.Errorf("%s: penanda goose Up/Down tidak lengkap atau terbalik", n)
		}
		if strings.Count(s, "-- +goose StatementBegin") != strings.Count(s, "-- +goose StatementEnd") {
			t.Errorf("%s: StatementBegin/End tidak berpasangan", n)
		}
	}
}

func TestPlatformContract(t *testing.T) {
	read := func(n string) string {
		b, err := fs.ReadFile(FS, n)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	checks := map[string][]string{
		"00002_platform.sql": {
			"id       smallint PRIMARY KEY CHECK (id = 1)",
			"INSERT INTO audit_head (id, seq, last_mac) VALUES (1, 0, decode(repeat('00', 32), 'hex'))",
			"details         jsonb       GENERATED ALWAYS AS (details_text::jsonb) STORED",
			"prev_mac        bytea       NOT NULL UNIQUE",
			"BEFORE UPDATE OR DELETE ON audit_log",
			"BEFORE TRUNCATE ON audit_log",
			"REVOKE UPDATE, DELETE, TRUNCATE ON audit_log FROM eventbem_app",
			"ON outbox (created_at) WHERE published_at IS NULL",
			"PRIMARY KEY (consumer, message_id)",
			"PRIMARY KEY (source, webhook_id)",
			"CHECK (status IN ('queued', 'sent', 'failed', 'suppressed'))",
		},
		"00010_identity.sql": {"code_mac   bytea       NOT NULL", "code_enc   bytea,", "UNIQUE (provider, subject)"},
		"00020_events_registrations.sql": {
			"UNIQUE (id, org_id)",
			"WHERE status IN ('pending_payment', 'confirmed')",
		},
		"00030_payments_ledger.sql": {
			"WHERE status IN ('CREATING', 'UNPAID') AND superseded_at IS NULL",
			"amount            bigint      NOT NULL CHECK (amount > 0)",
			"UNIQUE (kind, source_type, source_id)",
			"reverses_entry_id uuid        UNIQUE",
			"REVOKE UPDATE, DELETE, TRUNCATE ON ledger_entries FROM eventbem_app",
		},
		"00040_tickets.sql": {"CHECK (short_code ~ '^[0-9A-HJKMNP-TV-Z]{8}$')", "registration_id        uuid        NOT NULL UNIQUE"},
		"00060_views.sql":   {"CREATE VIEW v_registration_lifecycle"},
	}
	for n, wants := range checks {
		s := read(n)
		for _, w := range wants {
			if !strings.Contains(s, w) {
				t.Errorf("%s tidak berisi %q", n, w)
			}
		}
	}
}
