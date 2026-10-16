package attendance

import (
	"testing"
	"time"
)

func TestGateWindow(t *testing.T) {
	starts := time.Date(2026, 11, 1, 1, 0, 0, 0, time.UTC)
	from, until := GateWindow(starts, starts.Add(3*time.Hour), 2*time.Hour)
	if !from.Equal(starts.Add(-3*time.Hour)) || !until.Equal(starts.Add(5*time.Hour)) {
		t.Fatalf("window: %v %v", from, until)
	}
}
