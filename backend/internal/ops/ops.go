// Package ops adalah panel Integrasi admin (plan §4h, §8.6): kesehatan per
// dependensi (degraded, tidak memengaruhi readyz), antrean lewat management
// API (user monitor), intip DLQ bermasking, requeue DLQ (diaudit), dan
// ringkasan alur macet.
package ops

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/absensiclient"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/mailer"
	"github.com/daaandiii/eventbemhim/backend/internal/payment"
	"github.com/daaandiii/eventbemhim/backend/internal/platform"
)

// Status pemeriksaan.
const (
	StatusOK       = "ok"
	StatusDegraded = "degraded"
	StatusDown     = "down"
	StatusDisabled = "disabled"
)

// Getenv sumber env (diganti di tes).
type Getenv = platform.Getenv

// Service menyajikan rute ops.
type Service struct {
	DB      *db.DB
	Absensi *absensiclient.Client
	HTTP    *http.Client
	Log     *slog.Logger
	Env     Getenv
	AMQPURL string
	Mgmt    *MgmtClient // nil bila RABBITMQ_MONITOR_PASSWORD kosong

	mu        sync.Mutex
	cached    *HealthReport
	cachedAt  time.Time
	healthTTL time.Duration
}

// NewService membuat Service dari deps dan env.
func NewService(d deps.Deps, get Getenv) *Service {
	if get == nil {
		get = os.Getenv
	}
	s := &Service{DB: d.DB, Absensi: d.Absensi, Log: d.Log, Env: get, AMQPURL: d.Cfg.AMQPURL.Reveal(), healthTTL: 15 * time.Second}
	s.HTTP = &http.Client{Timeout: 5 * time.Second}
	if s.Log == nil {
		s.Log = slog.Default()
	}
	if pass := get("RABBITMQ_MONITOR_PASSWORD"); pass != "" {
		base := strings.TrimRight(strings.TrimSpace(get("RABBITMQ_MGMT_URL")), "/")
		if base == "" {
			base = "http://rabbitmq:15672"
		}
		user := strings.TrimSpace(get("RABBITMQ_MONITOR_USER"))
		if user == "" {
			user = "eventbem_monitor"
		}
		s.Mgmt = &MgmtClient{Base: base, User: user, Pass: platform.Secret(pass), VHost: "eventbem", HTTP: s.HTTP}
	}
	return s
}

// Register mendaftarkan rute admin ops.
func Register(r *httpx.Registrar, d deps.Deps) {
	NewService(d, os.Getenv).Routes(r)
}

// Routes mendaftarkan rute (Admin).
func (s *Service) Routes(r *httpx.Registrar) {
	r.Handle(http.MethodGet, "/admin/system/health", httpx.Admin, s.handleHealth)
	r.Handle(http.MethodGet, "/admin/queues", httpx.Admin, s.handleQueues)
	r.Handle(http.MethodGet, "/admin/queues/{q}/dlq", httpx.Admin, s.handleDLQPeek)
	r.Handle(http.MethodPost, "/admin/queues/{q}/requeue", httpx.Admin, s.handleRequeue)
	r.Handle(http.MethodGet, "/admin/integrations/flows", httpx.Admin, s.handleFlows)
}

// MgmtClient memanggil management API RabbitMQ dengan user monitor.
type MgmtClient struct {
	Base, User, VHost string
	Pass              platform.Secret
	HTTP              *http.Client
}

func (m *MgmtClient) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.Base+path, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(m.User, m.Pass.Reveal())
	resp, err := m.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("management API: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return fmt.Errorf("management API: status %d", resp.StatusCode)
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
}

// QueueInfo adalah ringkasan satu antrean.
type QueueInfo struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	State         string `json:"state"`
	Messages      int64  `json:"messages"`
	Ready         int64  `json:"messages_ready"`
	Unacked       int64  `json:"messages_unacknowledged"`
	Consumers     int64  `json:"consumers"`
	IsDLQ         bool   `json:"is_dlq"`
	OriginalQueue string `json:"original_queue,omitempty"`
}

// Queues mengambil antrean vhost eventbem (tanpa queue server-named SSE).
func (m *MgmtClient) Queues(ctx context.Context) ([]QueueInfo, error) {
	var raw []QueueInfo
	path := "/api/queues/" + url.PathEscape(m.VHost) + "?columns=name,type,state,messages,messages_ready,messages_unacknowledged,consumers"
	if err := m.get(ctx, path, &raw); err != nil {
		return nil, err
	}
	out := raw[:0]
	for _, q := range raw {
		if strings.HasPrefix(q.Name, "amq.") {
			continue
		}
		if strings.HasPrefix(q.Name, "eventbem.") && strings.HasSuffix(q.Name, ".dlq") {
			q.IsDLQ = true
			q.OriginalQueue = strings.TrimSuffix(strings.TrimPrefix(q.Name, "eventbem."), ".dlq")
		}
		out = append(out, q)
	}
	return out, nil
}

// Check adalah hasil satu pemeriksaan dependensi.
type Check struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Detail    string `json:"detail,omitempty"`
	LatencyMS int64  `json:"latency_ms"`
}

// HealthReport adalah respons /admin/system/health.
type HealthReport struct {
	Status    string    `json:"status"` // ok | degraded
	CheckedAt time.Time `json:"checked_at"`
	Checks    []Check   `json:"checks"`
	Config    Flags     `json:"config"`
}

// Flags adalah mode konfigurasi yang ditampilkan di panel (tanpa rahasia).
type Flags struct {
	MailDelivery         string `json:"mail_delivery"`
	TripayCallbackVerify string `json:"tripay_callback_verify"`
	DBLeastPrivilege     *bool  `json:"db_least_privilege"`
}

// Overall: ok bila semua ok/disabled, selain itu degraded.
func Overall(checks []Check) string {
	for _, c := range checks {
		if c.Status != StatusOK && c.Status != StatusDisabled {
			return StatusDegraded
		}
	}
	return StatusOK
}

func (s *Service) env(k, def string) string {
	if v := strings.TrimSpace(s.Env(k)); v != "" {
		return v
	}
	return def
}

func timed(name string, fn func() (string, string)) Check {
	start := time.Now()
	st, detail := fn()
	return Check{Name: name, Status: st, Detail: detail, LatencyMS: time.Since(start).Milliseconds()}
}

func tcpCheck(ctx context.Context, addr string) (string, string) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return StatusDegraded, "tidak bisa tersambung"
	}
	_ = conn.Close()
	return StatusOK, ""
}

func (s *Service) httpReachable(ctx context.Context, rawURL string, want200 bool) (string, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return StatusDegraded, "URL tidak valid"
	}
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return StatusDegraded, "tidak bisa dihubungi"
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	if want200 && resp.StatusCode != http.StatusOK {
		return StatusDegraded, fmt.Sprintf("status %d", resp.StatusCode)
	}
	if resp.StatusCode >= 500 {
		return StatusDegraded, fmt.Sprintf("status %d", resp.StatusCode)
	}
	return StatusOK, ""
}

// Health menjalankan semua pemeriksaan paralel (tiap maks 3 dtk).
func (s *Service) Health(ctx context.Context) HealthReport {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	checks := []func() Check{
		func() Check {
			return timed("database", func() (string, string) {
				if s.DB == nil {
					return StatusDown, "belum dikonfigurasi"
				}
				if err := s.DB.Pool.Ping(ctx); err != nil {
					return StatusDown, "ping gagal"
				}
				return StatusOK, ""
			})
		},
		func() Check {
			// Tanpa pemberitahuan privasi yang berlaku, register email dan
			// pendaftaran event ditolak (BL-01; dibuat migrasi 00080).
			return timed("privacy_notice", func() (string, string) {
				if s.DB == nil {
					return StatusDown, "belum dikonfigurasi"
				}
				var v string
				if err := s.DB.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT version FROM privacy_notices WHERE effective_at <= now()
					ORDER BY effective_at DESC, created_at DESC LIMIT 1), '')`).Scan(&v); err != nil {
					return StatusDown, "tidak bisa dibaca"
				}
				if v == "" {
					return StatusDown, "belum ada versi yang berlaku; pendaftaran akun dan event ditolak"
				}
				return StatusOK, "versi " + v + " berlaku"
			})
		},
		func() Check {
			return timed("rabbitmq", func() (string, string) {
				switch {
				case s.Mgmt != nil:
					if err := s.Mgmt.get(ctx, "/api/health/checks/alarms", nil); err != nil {
						if err2 := s.Mgmt.get(ctx, "/api/overview", nil); err2 != nil {
							return StatusDegraded, "management API tidak menjawab"
						}
						return StatusDegraded, "alarm memori atau disk aktif, publish ditahan"
					}
					return StatusOK, ""
				case s.AMQPURL != "":
					u, err := url.Parse(s.AMQPURL)
					if err != nil {
						return StatusDegraded, "AMQP_URL tidak valid"
					}
					host := u.Host
					if u.Port() == "" {
						host = net.JoinHostPort(u.Hostname(), "5672")
					}
					return tcpCheck(ctx, host)
				}
				return StatusDegraded, "belum dikonfigurasi"
			})
		},
		func() Check {
			return timed("absensi", func() (string, string) {
				if s.Absensi == nil {
					return StatusDegraded, "belum dikonfigurasi"
				}
				st, err := s.Absensi.Status(ctx)
				if err != nil {
					return StatusDegraded, "tidak bisa dihubungi"
				}
				if st.Status != StatusOK {
					return StatusDegraded, "mitra melaporkan " + st.Status
				}
				return StatusOK, ""
			})
		},
		func() Check {
			return timed("smtp", func() (string, string) {
				switch s.env("MAIL_DELIVERY", mailer.DeliveryLog) {
				case mailer.DeliveryLog:
					return StatusOK, "mode log (email tidak dikirim)"
				case mailer.DeliverySink:
					return tcpCheck(ctx, s.env("MAIL_SINK_ADDR", "mailpit:1025"))
				default:
					host := s.env("SMTP_HOST", "")
					if host == "" {
						return StatusDegraded, "SMTP_HOST belum diisi"
					}
					port := s.env("SMTP_PORT", "")
					if port == "" {
						if s.env("SMTP_MODE", "auto") == "starttls" {
							port = "587"
						} else {
							port = "465"
						}
					}
					return tcpCheck(ctx, net.JoinHostPort(host, port))
				}
			})
		},
		func() Check {
			// Mode email efektif: penerima, batas total, kuota (BL-03). Degraded bila
			// mode smtp tidak bisa mengirim ke siapa pun (allowlist kosong/host kosong),
			// atau bila pembayaran sudah produksi tetapi email masih mode log/sink,
			// allowlist terbatas, atau MAIL_SMTP_MAX_SENDS aktif (BL-41).
			return timed("email", func() (string, string) {
				cfg, err := mailer.ConfigFromEnv(s.Env)
				if err != nil {
					return StatusDegraded, "konfigurasi email tidak valid, email tidak dikirim: " + err.Error()
				}
				if ok, detail := cfg.Health(); !ok {
					return StatusDegraded, detail
				}
				return StatusOK, cfg.Mode().Summary()
			})
		},
		func() Check {
			return timed("tripay", func() (string, string) {
				base := s.env("TRIPAY_BASE_URL", "")
				if base == "" || s.env("TRIPAY_API_KEY", "") == "" {
					return StatusDegraded, "belum dikonfigurasi"
				}
				return s.httpReachable(ctx, base, false)
			})
		},
		func() Check {
			// Mode pembayaran sandbox/produksi dari TRIPAY_BASE_URL dan keamanan callback (BL-11, BL-04).
			return timed("payment_mode", func() (string, string) {
				ok, detail := payment.ModeHealth(s.Env)
				if !ok {
					return StatusDegraded, detail
				}
				return StatusOK, detail
			})
		},
		func() Check {
			// Antrean pembayaran perlu ditinjau dan rekonsiliasi harian Tripay (BL-58).
			return timed("payment_review", func() (string, string) {
				if s.DB == nil {
					return StatusDegraded, "belum dikonfigurasi"
				}
				ok, detail := payment.ReviewHealth(ctx, s.DB.Pool, s.Env, time.Now())
				if !ok {
					return StatusDegraded, detail
				}
				return StatusOK, detail
			})
		},
		func() Check {
			return timed("google", func() (string, string) {
				if s.env("GOOGLE_CLIENT_ID", "") == "" {
					return StatusDisabled, "login Google belum dikonfigurasi"
				}
				return s.httpReachable(ctx, "https://accounts.google.com/.well-known/openid-configuration", true)
			})
		},
	}
	out := make([]Check, len(checks))
	var wg sync.WaitGroup
	for i, fn := range checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = fn()
		}()
	}
	wg.Wait()
	rep := HealthReport{Status: Overall(out), CheckedAt: time.Now().UTC(), Checks: out}
	rep.Config.MailDelivery = s.env("MAIL_DELIVERY", mailer.DeliveryLog)
	rep.Config.TripayCallbackVerify = s.env("TRIPAY_CALLBACK_VERIFY", "off")
	if s.DB != nil {
		var lp bool
		if err := s.DB.Pool.QueryRow(ctx, `SELECT NOT r.rolsuper AND NOT r.rolbypassrls
				AND NOT has_table_privilege('audit_log', 'UPDATE') AND NOT has_table_privilege('audit_log', 'DELETE')
			FROM pg_roles r WHERE r.rolname = current_user`).Scan(&lp); err == nil {
			rep.Config.DBLeastPrivilege = &lp
		}
	}
	return rep
}

func (s *Service) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if s.cached != nil && time.Since(s.cachedAt) < s.healthTTL {
		rep := *s.cached
		s.mu.Unlock()
		httpx.JSON(w, http.StatusOK, rep)
		return
	}
	s.mu.Unlock()
	rep := s.Health(r.Context())
	s.mu.Lock()
	s.cached, s.cachedAt = &rep, time.Now()
	s.mu.Unlock()
	httpx.JSON(w, http.StatusOK, rep)
}

func (s *Service) handleQueues(w http.ResponseWriter, r *http.Request) {
	if s.Mgmt == nil {
		httpx.Problem(w, r, http.StatusServiceUnavailable, "queues_unavailable", "Data antrean belum bisa dibaca karena akses pemantauan RabbitMQ belum dikonfigurasi.")
		return
	}
	qs, err := s.Mgmt.Queues(r.Context())
	if err != nil {
		s.Log.Warn("ops: baca antrean gagal", slog.String("error", err.Error()))
		httpx.Problem(w, r, http.StatusBadGateway, "queues_unavailable", "Data antrean tidak bisa dibaca dari RabbitMQ. Coba lagi sebentar.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"queues": qs, "checked_at": time.Now().UTC()})
}
