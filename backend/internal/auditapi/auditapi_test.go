package auditapi

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
)

func TestBuildQueryParams(t *testing.T) {
	sql, args := BuildQuery(Filter{OrgID: "0190a0b0-0000-7000-8000-000000000001", Action: "attendance.recorded", BeforeSeq: 10, Limit: 20})
	if !strings.Contains(sql, "org_id = $1::uuid") || !strings.Contains(sql, "action = $2") ||
		!strings.Contains(sql, "seq < $3") || !strings.HasSuffix(sql, "ORDER BY seq DESC LIMIT $4") {
		t.Fatalf("sql: %s", sql)
	}
	if len(args) != 4 || args[3] != 21 {
		t.Fatalf("args: %v", args)
	}
	sql, args = BuildQuery(Filter{})
	if strings.Contains(sql, "WHERE") || len(args) != 1 || args[0] != 51 {
		t.Fatalf("tanpa filter: %s %v", sql, args)
	}
}

func TestParseFilter(t *testing.T) {
	r := httptest.NewRequest("GET", "/x?event_id=bukan-uuid", nil)
	if _, ok := ParseFilter(r); ok {
		t.Fatal("UUID tidak valid harus ditolak")
	}
	r = httptest.NewRequest("GET", "/x?limit=9999&before_seq=5&action=a", nil)
	f, ok := ParseFilter(r)
	if !ok || f.Limit != maxLimit || f.BeforeSeq != 5 || f.Action != "a" {
		t.Fatalf("filter: %+v", f)
	}
}

func TestToResponse(t *testing.T) {
	res := audit.Result{ValidUntilSeq: 9, FirstBrokenSeq: 10, Head: audit.Head{Seq: 12, LastMAC: []byte{0xab}}, CheckpointOK: true}
	out := ToResponse(res, time.Unix(0, 0))
	if out.Valid || out.FirstBrokenSeq == nil || *out.FirstBrokenSeq != 10 || out.Head.LastMAC != "ab" {
		t.Fatalf("respons: %+v", out)
	}
	ok := ToResponse(audit.Result{ValidUntilSeq: 3, Head: audit.Head{Seq: 3}, CheckpointOK: true}, time.Unix(0, 0))
	if !ok.Valid || ok.FirstBrokenSeq != nil {
		t.Fatalf("rantai utuh: %+v", ok)
	}
}
