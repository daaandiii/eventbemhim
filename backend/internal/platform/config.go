package platform

import (
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
)

// Service menandai biner yang memuat konfigurasi.
type Service string

const (
	ServiceAPI     Service = "api"
	ServiceWorker  Service = "worker"
	ServiceMigrate Service = "migrate"
)

// Daftar variabel per service. "required" wajib untuk start (M0); "later"
// dibutuhkan milestone berikutnya dan hanya dilaporkan oleh "config check".
var (
	requiredVars = map[Service][]string{
		ServiceAPI:     {"PUBLIC_BASE_URL", "DATABASE_URL"},
		ServiceWorker:  {"DATABASE_URL"},
		ServiceMigrate: {"DATABASE_URL_OWNER"},
	}
	laterVars = map[Service][]string{
		ServiceAPI: {
			"APP_NAME", "ADMIN_EMAILS", "PDP_CONTROLLER_NAME", "PDP_CONTACT_EMAIL",
			"JWT_SIGNING_KEYS", "AUDIT_HMAC_KEY", "AUTH_CODE_KEY", "OAUTH_COOKIE_KEY",
			"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET",
			"TRIPAY_BASE_URL", "TRIPAY_MERCHANT_CODE", "TRIPAY_API_KEY", "TRIPAY_PRIVATE_KEY",
			"ABSENSI_API_KEY", "ABSENSI_WEBHOOK_SECRET", "ABSENSI_BASE_URL",
		},
		ServiceWorker: {
			"AMQP_URL", "PUBLIC_BASE_URL", "AUDIT_HMAC_KEY", "ABSENSI_API_KEY", "ABSENSI_BASE_URL",
			"MAIL_DELIVERY", "MAIL_FROM_NAME", "MAIL_FROM_ADDRESS", "SMTP_HOST", "SMTP_MODE",
			"TRIPAY_BASE_URL", "TRIPAY_MERCHANT_CODE", "TRIPAY_API_KEY", "TRIPAY_PRIVATE_KEY",
		},
	}
)

// Config adalah konfigurasi yang sudah divalidasi. Nilai rahasia bertipe Secret.
type Config struct {
	Service          Service
	AppName          string
	PublicBaseURL    BaseURL
	HTTPAddr         string
	HealthAddr       string
	DemoMode         bool
	EdgeSubnets      []netip.Prefix
	AdminEmails      []string
	DatabaseURL      Secret
	DatabaseURLOwner Secret
	AMQPURL          Secret
}

// ConfigReport berisi NAMA variabel bermasalah saja, tidak pernah nilainya.
type ConfigReport struct {
	Missing []string // wajib tetapi kosong
	Invalid []string // terisi tetapi formatnya salah
	Later   []string // belum diisi, dibutuhkan milestone berikutnya
}

// OK bernilai true bila tidak ada variabel wajib yang hilang atau salah format.
func (r ConfigReport) OK() bool { return len(r.Missing) == 0 && len(r.Invalid) == 0 }

// ConfigError dikembalikan Load; pesannya hanya memuat nama variabel.
type ConfigError struct{ Report ConfigReport }

func (e *ConfigError) Error() string {
	var parts []string
	if len(e.Report.Missing) > 0 {
		parts = append(parts, "variabel wajib hilang: "+strings.Join(e.Report.Missing, ", "))
	}
	if len(e.Report.Invalid) > 0 {
		parts = append(parts, "format tidak valid: "+strings.Join(e.Report.Invalid, ", "))
	}
	return "konfigurasi tidak valid (" + strings.Join(parts, "; ") + ")"
}

// Getenv adalah sumber variabel lingkungan (os.Getenv di produksi, map di tes).
type Getenv func(string) string

func envOr(get Getenv, key, def string) string {
	if v := strings.TrimSpace(get(key)); v != "" {
		return v
	}
	return def
}

// Load membaca dan memvalidasi konfigurasi untuk service tertentu.
func Load(svc Service, get Getenv) (*Config, error) {
	if get == nil {
		get = os.Getenv
	}
	cfg, rep := parse(svc, get)
	if !rep.OK() {
		return nil, &ConfigError{Report: rep}
	}
	return cfg, nil
}

// Check membuat laporan konfigurasi tanpa menghentikan proses.
func Check(svc Service, get Getenv) ConfigReport {
	if get == nil {
		get = os.Getenv
	}
	_, rep := parse(svc, get)
	return rep
}

func parse(svc Service, get Getenv) (*Config, ConfigReport) {
	var rep ConfigReport
	invalid := func(name string) {
		if !slices.Contains(rep.Invalid, name) {
			rep.Invalid = append(rep.Invalid, name)
		}
	}
	for _, name := range requiredVars[svc] {
		if strings.TrimSpace(get(name)) == "" {
			rep.Missing = append(rep.Missing, name)
		}
	}
	for _, name := range laterVars[svc] {
		if strings.TrimSpace(get(name)) == "" {
			rep.Later = append(rep.Later, name)
		}
	}

	cfg := &Config{
		Service:          svc,
		AppName:          envOr(get, "APP_NAME", "Eventbemhim"),
		HTTPAddr:         envOr(get, "HTTP_ADDR", ":8080"),
		HealthAddr:       envOr(get, "HEALTH_ADDR", ":8081"),
		DatabaseURL:      Secret(strings.TrimSpace(get("DATABASE_URL"))),
		DatabaseURLOwner: Secret(strings.TrimSpace(get("DATABASE_URL_OWNER"))),
		AMQPURL:          Secret(strings.TrimSpace(get("AMQP_URL"))),
	}

	if v := strings.TrimSpace(get("PUBLIC_BASE_URL")); v != "" {
		b, err := ParseBaseURL(v)
		if err != nil {
			invalid("PUBLIC_BASE_URL")
		} else {
			cfg.PublicBaseURL = b
		}
	}
	for name, v := range map[string]Secret{"DATABASE_URL": cfg.DatabaseURL, "DATABASE_URL_OWNER": cfg.DatabaseURLOwner} {
		if !v.IsZero() && !validPostgresDSN(v.Reveal()) {
			invalid(name)
		}
	}
	if !cfg.AMQPURL.IsZero() {
		if u, err := url.Parse(cfg.AMQPURL.Reveal()); err != nil || (u.Scheme != "amqp" && u.Scheme != "amqps") || u.Host == "" {
			invalid("AMQP_URL")
		}
	}
	if v := strings.TrimSpace(get("DEMO_MODE")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			invalid("DEMO_MODE")
		}
		cfg.DemoMode = b
	}
	if v := strings.TrimSpace(get("EDGE_SUBNET")); v != "" {
		for _, part := range strings.Split(v, ",") {
			p, err := netip.ParsePrefix(strings.TrimSpace(part))
			if err != nil {
				invalid("EDGE_SUBNET")
				break
			}
			cfg.EdgeSubnets = append(cfg.EdgeSubnets, p.Masked())
		}
	}
	if v := strings.TrimSpace(get("ADMIN_EMAILS")); v != "" {
		for _, part := range strings.Split(v, ",") {
			e := strings.ToLower(strings.TrimSpace(part))
			if e == "" {
				continue
			}
			if !strings.Contains(e, "@") {
				invalid("ADMIN_EMAILS")
				break
			}
			cfg.AdminEmails = append(cfg.AdminEmails, e)
		}
	}
	for _, name := range []string{"HTTP_ADDR", "HEALTH_ADDR"} {
		if v := strings.TrimSpace(get(name)); v != "" && PortFromAddr(v, "") == "" {
			invalid(name)
		}
	}
	return cfg, rep
}

func validPostgresDSN(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return (u.Scheme == "postgres" || u.Scheme == "postgresql") && u.Host != ""
}

// WriteReport mencetak laporan "config check": hanya NAMA variabel.
func WriteReport(w io.Writer, svc Service, rep ConfigReport) {
	section := func(title string, names []string) {
		if len(names) == 0 {
			return
		}
		fmt.Fprintln(w, title)
		for _, n := range names {
			fmt.Fprintln(w, "  "+n)
		}
	}
	section("Variabel wajib yang hilang:", rep.Missing)
	section("Variabel dengan format tidak valid:", rep.Invalid)
	section("Variabel untuk milestone berikutnya yang belum diisi:", rep.Later)
	if rep.OK() {
		fmt.Fprintf(w, "Konfigurasi %s siap dipakai.\n", svc)
	}
}
