//go:build integration

package monitor

import (
	"testing"
	"time"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

// Tahap email_problem juga menghitung email berstatus deferred (penundaan kuota BL-16,
// tambahan jalur C untuk BL-41): menunggu MAIL_SMTP_MAX_SENDS, atau tertunda kuota lebih
// dari 1 jam. Penundaan kuota yang masih wajar (kurang dari 1 jam) bukan masalah.
func TestEmailProblemCountsDeferred(t *testing.T) {
	pg := testutil.Start(t)
	ctx := t.Context()
	ins := func(status, reason string, age time.Duration) {
		t.Helper()
		_, err := pg.App.Exec(ctx, `INSERT INTO email_log (id, template, to_masked, to_hash, status, suppress_reason, created_at)
			VALUES ($1::uuid, 'uji', 'a***@kampus.ac.id', 'hash', $2, nullif($3, ''), now() - make_interval(secs => $4))`,
			uuid.NewV7().String(), status, reason, age.Seconds())
		if err != nil {
			t.Fatalf("insert email_log: %v", err)
		}
	}
	reasons := emailProblemReasons(envMap(nil))
	ins("deferred", "global_quota", 10*time.Minute) // wajar: belum dihitung
	if n := countEmailProblems(ctx, pg.App, reasons); n != 0 {
		t.Fatalf("penundaan kuota wajar = %d, mau 0", n)
	}
	ins("deferred", "global_quota", 2*time.Hour) // tertunda terlalu lama
	ins("deferred", "max_sends", 5*time.Minute)  // perlu tindakan operator
	ins("deferred", "max_sends", 20*time.Hour)   // tetap dihitung walau di luar jendela 30 menit
	ins("sent", "", 3*time.Hour)                 // sudah terkirim setelah tertunda
	// Lebih dari 26 jam: semestinya sudah ditutup mailer.ExpireDeferred (pesan di DLQ);
	// tidak memicu alarm berulang sampai retensi 90 hari.
	ins("deferred", "global_quota", 30*time.Hour)
	ins("deferred", "max_sends", 30*time.Hour)
	if n := countEmailProblems(ctx, pg.App, reasons); n != 3 {
		t.Fatalf("email_problem dengan deferred = %d, mau 3", n)
	}
}
