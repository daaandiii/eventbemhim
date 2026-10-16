package outbox

import (
	"context"
	"testing"
	"time"
)

func TestRunRelayWithoutPublisherWaits(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := RunRelay(ctx, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil {
		t.Fatal("RunRelay harus menunggu ctx selesai")
	}
}

func TestRelayDefaults(t *testing.T) {
	r := &Relay{}
	r.defaults()
	if r.Interval != time.Second || r.Batch != 100 || r.Retention != 7*24*time.Hour || r.LockRetry != 5*time.Second || r.Log == nil {
		t.Fatalf("defaults = %+v", r)
	}
	if RelayLockKey == 4097083626 {
		t.Fatal("kunci relay bentrok dengan goose")
	}
	if len(Collectors()) != 2 {
		t.Fatal("collectors")
	}
}
