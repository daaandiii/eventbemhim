//go:build integration

package ops

import (
	"testing"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

func TestFlowsAndHealthSQL(t *testing.T) {
	pool, _ := testutil.StartPostgres(t)
	s := NewService(deps.Deps{DB: db.New(pool, nil, nil)}, env(map[string]string{"MAIL_DELIVERY": "log"}))
	for _, f := range s.Flows(t.Context()) {
		if f.Key == "dlq_messages" || f.Key == "partner_webhook_failed" {
			continue
		}
		if f.Count != 0 {
			t.Errorf("%s = %d (mau 0 di DB kosong; -1 berarti SQL salah)", f.Key, f.Count)
		}
	}
	rep := s.Health(t.Context())
	if rep.Config.DBLeastPrivilege == nil || !*rep.Config.DBLeastPrivilege {
		t.Fatalf("least privilege = %v", rep.Config.DBLeastPrivilege)
	}
	for _, c := range rep.Checks {
		if c.Name == "database" && c.Status != StatusOK {
			t.Fatalf("database = %+v", c)
		}
	}
}
