package main

import (
	"bytes"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
)

func TestLogTrustedProxies(t *testing.T) {
	for _, tc := range []struct {
		name    string
		trusted []string
		want    []string
		notWant []string
	}{
		{"kosong", nil, []string{"EDGE_SUBNET kosong"}, []string{"proxy tepercaya X-Forwarded-For"}},
		{"ip gateway", []string{"172.30.18.2/32"}, []string{"edge_subnet=172.30.18.2/32"}, []string{"WARN"}},
		{"subnet", []string{"172.30.18.2/32", "172.30.17.0/24"}, []string{"level=WARN", "prefix=172.30.17.0/24"}, []string{"prefix=172.30.18.2/32"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			var prefixes []netip.Prefix
			for _, s := range tc.trusted {
				prefixes = append(prefixes, netip.MustParsePrefix(s))
			}
			logTrustedProxies(slog.New(slog.NewTextHandler(&buf, nil)), prefixes)
			out := buf.String()
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("log tidak memuat %q:\n%s", w, out)
				}
			}
			for _, w := range tc.notWant {
				if strings.Contains(out, w) {
					t.Errorf("log tidak boleh memuat %q:\n%s", w, out)
				}
			}
		})
	}
}
