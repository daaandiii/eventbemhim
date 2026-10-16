package monitor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

type fakeRow struct {
	n   int64
	err error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*(dest[0].(*int64)) = r.n
	return nil
}

type fakeQ struct{}

func (fakeQ) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "FROM outbox"):
		return fakeRow{n: 3}
	case strings.Contains(sql, "FROM payments"):
		return fakeRow{err: errors.New("db mati")}
	}
	return fakeRow{n: 0}
}

func TestCheckDB(t *testing.T) {
	got := CheckDB(context.Background(), fakeQ{})
	if len(got) != len(dbChecks) {
		t.Fatalf("jumlah stage %d, want %d", len(got), len(dbChecks))
	}
	if got[StageOutboxPending] != 3 || got[StagePaymentCreating] != -1 || got[StageUnpaidOverdue] != -1 || got[StageConfirmedNoTicket] != 0 {
		t.Fatalf("hasil: %v", got)
	}
	if (Snapshot{Stages: got}).Healthy() {
		t.Fatal("snapshot dengan outbox macet tidak sehat")
	}
	if !(Snapshot{Stages: map[string]int64{StageDLQ: 0}}).Healthy() {
		t.Fatal("semua nol harus sehat")
	}
}

func TestCountDLQWithoutURL(t *testing.T) {
	if n := countDLQ(context.Background(), ""); n != -1 {
		t.Fatalf("tanpa AMQP_URL harus -1, dapat %d", n)
	}
}
