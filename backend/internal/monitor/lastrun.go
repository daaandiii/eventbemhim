package monitor

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// DefaultMetricsURL adalah /metrics internal worker di jaringan compose (HEALTH_ADDR :8081).
const DefaultMetricsURL = "http://worker:8081/metrics"

// Galat FetchLastRun (tanpa URL agar aman dicatat).
var (
	ErrMetricsUnreachable = errors.New("metrics worker tidak bisa dihubungi")
	ErrNoRunYet           = errors.New("monitor belum pernah menyelesaikan putaran")
	ErrMetricMissing      = errors.New("metrik waktu putaran monitor tidak ditemukan")
)

// FetchLastRun membaca gauge LastRunMetric dari endpoint /metrics worker (format
// teks Prometheus) dan mengembalikan waktu putaran monitor terakhir (UTC).
// Dipakai /api/readyz: proses api tidak menjalankan monitor sendiri.
func FetchLastRun(ctx context.Context, hc *http.Client, metricsURL string) (time.Time, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metricsURL, nil)
	if err != nil {
		return time.Time{}, errors.New("MONITOR_METRICS_URL tidak valid")
	}
	resp, err := hc.Do(req)
	if err != nil {
		return time.Time{}, ErrMetricsUnreachable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return time.Time{}, fmt.Errorf("metrics worker membalas status %d", resp.StatusCode)
	}
	return ParseLastRun(io.LimitReader(resp.Body, 4<<20))
}

// ParseLastRun mencari sampel LastRunMetric di teks eksposisi Prometheus.
func ParseLastRun(r io.Reader) (time.Time, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		rest, ok := strings.CutPrefix(line, LastRunMetric)
		if !ok || rest == "" {
			continue
		}
		switch rest[0] {
		case ' ', '\t':
		case '{':
			i := strings.IndexByte(rest, '}')
			if i < 0 {
				continue
			}
			rest = rest[i+1:]
		default:
			continue // metrik lain yang namanya berawalan sama
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		v, err := strconv.ParseFloat(fields[0], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return time.Time{}, ErrMetricMissing
		}
		if v <= 0 {
			return time.Time{}, ErrNoRunYet
		}
		sec, frac := math.Modf(v)
		return time.Unix(int64(sec), int64(frac*1e9)).UTC(), nil
	}
	if err := sc.Err(); err != nil {
		return time.Time{}, ErrMetricsUnreachable
	}
	return time.Time{}, ErrMetricMissing
}
