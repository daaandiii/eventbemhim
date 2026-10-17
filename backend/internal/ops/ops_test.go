package ops

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

func env(m map[string]string) Getenv { return func(k string) string { return m[k] } }

func pass(h http.Handler) http.Handler { return h }

func newRouter(s *Service) chi.Router {
	r := chi.NewRouter()
	reg := httpx.NewRegistrar(r, map[httpx.Policy]httpx.Guard{httpx.Admin: pass, httpx.Participant: pass, httpx.OrgMember: httpx.KetuaGuard(pass), httpx.Internal: pass})
	s.Routes(reg)
	if err := reg.CheckPolicies(); err != nil {
		panic(err)
	}
	return r
}

func TestMaskPayload(t *testing.T) {
	id := uuid.New().String()
	got := MaskPayload(map[string]any{"ticket_id": id, "user_id": "bukan-uuid", "email_enc": "rahasia", "n": 3})
	if got["ticket_id"] != id || got["user_id"] != "***" || got["email_enc"] != "***" || got["n"] != "***" {
		t.Fatalf("got %v", got)
	}
}

func TestOverall(t *testing.T) {
	if Overall([]Check{{Status: StatusOK}, {Status: StatusDisabled}}) != StatusOK {
		t.Fatal("ok+disabled = ok")
	}
	if Overall([]Check{{Status: StatusOK}, {Status: StatusDegraded}}) != StatusDegraded {
		t.Fatal("ada degraded = degraded")
	}
}

func TestUnknownQueue404AndNoBroker(t *testing.T) {
	s := NewService(deps.Deps{}, env(nil))
	r := newRouter(s)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/queues/rahasia/dlq", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("antrean asing: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/queues/ticketing/dlq", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("tanpa AMQP: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/queues", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("tanpa monitor: %d", rec.Code)
	}
}

func TestQueuesViaManagementAPI(t *testing.T) {
	mgmt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "eventbem_monitor" || p != "pw" {
			w.WriteHeader(401)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/queues/eventbem") {
			w.WriteHeader(404)
			return
		}
		_, _ = w.Write([]byte(`[{"name":"ticketing","type":"quorum","messages":2,"consumers":1},
			{"name":"eventbem.ticketing.dlq","type":"quorum","messages":1},
			{"name":"amq.gen-abc","type":"classic","messages":0}]`))
	}))
	defer mgmt.Close()
	s := NewService(deps.Deps{}, env(map[string]string{"RABBITMQ_MGMT_URL": mgmt.URL, "RABBITMQ_MONITOR_PASSWORD": "pw"}))
	rec := httptest.NewRecorder()
	newRouter(s).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/queues", nil))
	if rec.Code != 200 {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var body struct{ Queues []QueueInfo }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Queues) != 2 || !body.Queues[1].IsDLQ || body.Queues[1].OriginalQueue != "ticketing" {
		t.Fatalf("queues = %+v", body.Queues)
	}
	flows := s.Flows(t.Context())
	var dlq int64 = -2
	for _, f := range flows {
		if f.Key == "dlq_messages" {
			dlq = f.Count
		}
	}
	if dlq != 1 {
		t.Fatalf("dlq_messages = %d", dlq)
	}
}

func TestHealthWithoutDeps(t *testing.T) {
	s := NewService(deps.Deps{}, env(map[string]string{"MAIL_DELIVERY": "log"}))
	rep := s.Health(t.Context())
	// >= 7: jalur lain boleh menambah pemeriksaan tanpa mengubah tes ini.
	if rep.Status != StatusDegraded || len(rep.Checks) < 7 || rep.Config.MailDelivery != "log" {
		t.Fatalf("rep = %+v", rep)
	}
	byName := map[string]Check{}
	for _, c := range rep.Checks {
		byName[c.Name] = c
	}
	if byName["database"].Status != StatusDown || byName["smtp"].Status != StatusOK || byName["google"].Status != StatusDisabled {
		t.Fatalf("checks = %+v", byName)
	}
	if byName["privacy_notice"].Status != StatusDown {
		t.Fatalf("privacy_notice tanpa DB harus down: %+v", byName["privacy_notice"])
	}
}

func TestHealthRabbitViaManagement(t *testing.T) {
	alarm := false
	mgmt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/health/checks/alarms":
			if alarm {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/api/overview":
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer mgmt.Close()
	s := NewService(deps.Deps{}, env(map[string]string{"RABBITMQ_MGMT_URL": mgmt.URL, "RABBITMQ_MONITOR_PASSWORD": "pw"}))
	status := func() Check {
		for _, c := range s.Health(t.Context()).Checks {
			if c.Name == "rabbitmq" {
				return c
			}
		}
		t.Fatal("cek rabbitmq hilang")
		return Check{}
	}
	if c := status(); c.Status != StatusOK {
		t.Fatalf("tanpa alarm: %+v", c)
	}
	alarm = true
	if c := status(); c.Status != StatusDegraded || !strings.Contains(c.Detail, "alarm") {
		t.Fatalf("dengan alarm: %+v", c)
	}
}
