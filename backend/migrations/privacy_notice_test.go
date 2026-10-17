package migrations_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/auth"
	"github.com/daaandiii/eventbemhim/backend/migrations"
)

// Baris notice 1.0 di migrasi 00080 sama persis dengan auth.NoticeV1 (dan baris yang dulu
// ditulis seed) agar consent yang sudah ada tetap merujuk teks yang sama.
func TestPrivacyNoticeMigrationMatchesNoticeV1(t *testing.T) {
	b, err := fs.ReadFile(migrations.FS, "00080_privacy_notice.sql")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`VALUES \('([^']+)', '([0-9a-f]{64})', '([^']+)'\)\s+ON CONFLICT \(version\) DO NOTHING;`).FindStringSubmatch(string(b))
	if m == nil {
		t.Fatal("00080: INSERT ... ON CONFLICT (version) DO NOTHING tidak ditemukan")
	}
	at, err := time.Parse("2006-01-02 15:04:05-07", m[3])
	if err != nil {
		t.Fatalf("effective_at %q: %v", m[3], err)
	}
	n := auth.NoticeV1
	if m[1] != n.Version || m[2] != n.SHA256() || !at.Equal(n.EffectiveAt) {
		t.Fatalf("00080 = (%s, %s, %s), auth.NoticeV1 = (%s, %s, %s)", m[1], m[2], at.UTC(), n.Version, n.SHA256(), n.EffectiveAt)
	}
	if s := string(b); !strings.Contains(s, "REVOKE UPDATE, DELETE, TRUNCATE ON privacy_notices FROM eventbem_app") {
		t.Fatal("00080: role app harus kehilangan UPDATE/DELETE/TRUNCATE pada privacy_notices")
	}
}

// Versi notice yang dikirim web (privacyNotice { version, date }, kini di web/src/config.ts)
// wajib dibuat oleh suatu migrasi dengan tanggal berlaku yang sama (00.00 WIB); bila tidak,
// register dan pendaftaran event ditolak di instans tanpa seed. Naik versi = migrasi baru.
func TestWebPrivacyNoticeVersionHasMigration(t *testing.T) {
	src := filepath.Join("..", "..", "web", "src")
	if _, err := os.Stat(src); errors.Is(err, fs.ErrNotExist) {
		t.Skip("web/src tidak tersedia (checkout tanpa web)")
	}
	obj := regexp.MustCompile(`privacyNotice:\s*\{([^}]*)\}`)
	verRe := regexp.MustCompile(`version:\s*"([^"]+)"`)
	dateRe := regexp.MustCompile(`date:\s*"(\d{4}-\d{2}-\d{2})"`)
	var version, date, where string
	err := filepath.WalkDir(src, func(p string, de fs.DirEntry, err error) error {
		if err != nil || de.IsDir() || where != "" || !(strings.HasSuffix(p, ".ts") || strings.HasSuffix(p, ".tsx")) {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if m := obj.FindSubmatch(b); m != nil {
			v, d := verRe.FindSubmatch(m[1]), dateRe.FindSubmatch(m[1])
			if v != nil && d != nil {
				version, date, where = string(v[1]), string(d[1]), p
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if where == "" {
		t.Fatal("web/src: privacyNotice { version, date } tidak ditemukan; versi yang dikirim web harus bisa dicocokkan dengan migrasi")
	}
	names, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		sql, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		up := string(sql)
		if i := strings.Index(up, "-- +goose Down"); i >= 0 {
			up = up[:i]
		}
		if strings.Contains(up, "INSERT INTO privacy_notices") && strings.Contains(up, "('"+version+"', '") &&
			strings.Contains(up, "'"+date+" 00:00:00+07'") {
			return
		}
	}
	t.Fatalf("%s memakai pemberitahuan privasi versi %s (berlaku %s) tetapi tidak ada migrasi yang membuatnya; "+
		"tambahkan migrasi baru seperti 00080_privacy_notice.sql", where, version, date)
}
