package main

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// localHosts adalah host PUBLIC_BASE_URL yang dianggap stack demo lokal.
var localHosts = map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}

// demoGuard adalah pagar produksi seed (BL-13): seed menulis akun panitia demo
// bersandi bersama dan ledger fiktif yang append-only, jadi hanya boleh berjalan
// di instans demo. Lolos hanya bila DEMO_MODE=true DAN host demo terverifikasi:
// PUBLIC_BASE_URL menunjuk localhost/127.0.0.1/::1, atau DEMO_HOST_VERIFIED=1
// yang disetel scripts/demo/lib.sh setelah memeriksa penanda .demo-host di root
// repo (kontainer seed tidak bisa melihat berkas itu). PUBLIC_BASE_URL kosong
// ditolak (gagal-tertutup).
func demoGuard(get platform.Getenv) error {
	demo, err := strconv.ParseBool(strings.TrimSpace(get("DEMO_MODE")))
	if err != nil || !demo {
		return errors.New("seed ditolak: DEMO_MODE harus true; data demo hanya untuk instans demo, bukan instans dengan peserta nyata")
	}
	host := ""
	if raw := strings.TrimSpace(get("PUBLIC_BASE_URL")); raw != "" {
		b, err := platform.ParseBaseURL(raw)
		if err != nil {
			return fmt.Errorf("seed ditolak: %w", err)
		}
		u, err := url.Parse(b.String())
		if err != nil {
			return errors.New("seed ditolak: PUBLIC_BASE_URL tidak valid")
		}
		host = strings.ToLower(u.Hostname())
	}
	if localHosts[host] || strings.TrimSpace(get("DEMO_HOST_VERIFIED")) == "1" {
		return nil
	}
	if host == "" {
		host = "kosong"
	}
	return fmt.Errorf("seed ditolak: host PUBLIC_BASE_URL (%s) bukan localhost/127.0.0.1 dan penanda .demo-host belum diverifikasi; "+
		"jalankan lewat make seed atau make demo-seed di mesin demo", host)
}
