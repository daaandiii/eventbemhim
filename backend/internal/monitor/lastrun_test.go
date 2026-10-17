package monitor

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func TestParseLastRun(t *testing.T) {
	text := `# HELP monitor_last_run_timestamp_seconds_total metrik lain berawalan sama
monitor_last_run_timestamp_seconds_total 1
# HELP monitor_last_run_timestamp_seconds Waktu putaran.
# TYPE monitor_last_run_timestamp_seconds gauge
monitor_last_run_timestamp_seconds 1.7606844005e+09
`
	got, err := ParseLastRun(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Unix(1760684400, 500_000_000).UTC(); got.Sub(want).Abs() > time.Millisecond {
		t.Fatalf("waktu %v, mau %v", got, want)
	}
	if _, err := ParseLastRun(strings.NewReader("monitor_last_run_timestamp_seconds 0\n")); !errors.Is(err, ErrNoRunYet) {
		t.Fatalf("0 = belum berputar: %v", err)
	}
	if _, err := ParseLastRun(strings.NewReader("go_goroutines 7\n")); !errors.Is(err, ErrMetricMissing) {
		t.Fatalf("tanpa metrik: %v", err)
	}
	if _, err := ParseLastRun(strings.NewReader(`monitor_last_run_timestamp_seconds{x="y"} 1.5e+09` + "\n")); err != nil {
		t.Fatalf("berlabel tetap terbaca: %v", err)
	}
}

func TestFetchLastRunFromPromHandler(t *testing.T) {
	reg := prometheus.NewRegistry()
	g := prometheus.NewGauge(prometheus.GaugeOpts{Name: LastRunMetric, Help: "uji"})
	reg.MustRegister(g)
	now := time.Now().UTC().Truncate(time.Millisecond)
	g.Set(float64(now.UnixNano()) / 1e9)
	srv := httptest.NewServer(promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	defer srv.Close()
	got, err := FetchLastRun(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got.Sub(now).Abs() > time.Millisecond {
		t.Fatalf("waktu %v, mau %v", got, now)
	}

	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }))
	defer down.Close()
	if _, err := FetchLastRun(context.Background(), down.Client(), down.URL); err == nil {
		t.Fatal("status 404 harus galat")
	}
	if _, err := FetchLastRun(context.Background(), http.DefaultClient, "http://127.0.0.1:1/metrics"); !errors.Is(err, ErrMetricsUnreachable) {
		t.Fatalf("tidak terjangkau: %v", err)
	}
}
