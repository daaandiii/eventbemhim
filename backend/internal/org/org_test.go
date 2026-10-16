package org

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/authn"
)

type fakeRow struct {
	member, exists bool
	err            error
}

func (r fakeRow) Scan(dst ...any) error {
	if r.err != nil {
		return r.err
	}
	*(dst[0].(*bool)) = r.member
	*(dst[1].(*bool)) = r.exists
	return nil
}

type fakeQ struct {
	row  fakeRow
	args []any
}

func (q *fakeQ) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	q.args = args
	return q.row
}

func TestIsMember(t *testing.T) {
	ctx := context.Background()
	orgID, userID := uuid.NewV7(), uuid.NewV7()
	var audited []audit.Entry
	auditOK := func(_ context.Context, e audit.Entry) error { audited = append(audited, e); return nil }

	q := &fakeQ{row: fakeRow{member: true, exists: true}}
	ok, err := NewMembershipWith(q, auditOK).IsMember(ctx, orgID, userID)
	if err != nil || !ok || len(audited) != 0 {
		t.Fatalf("anggota: %v %v audit=%d", ok, err, len(audited))
	}
	if q.args[0] != orgID.String() || q.args[1] != userID.String() {
		t.Fatalf("argumen salah urut: %v", q.args)
	}

	// Bukan anggota, bukan admin: ditolak tanpa audit.
	q.row = fakeRow{exists: true}
	userCtx := authn.WithPrincipal(ctx, &authn.Principal{UserID: userID, Verified: true})
	if ok, _ := NewMembershipWith(q, auditOK).IsMember(userCtx, orgID, userID); ok || len(audited) != 0 {
		t.Fatal("non-anggota harus ditolak")
	}

	// Admin efektif non-anggota: boleh, diaudit.
	adminCtx := authn.WithPrincipal(ctx, &authn.Principal{UserID: userID, Verified: true, IsAdmin: true})
	ok, err = NewMembershipWith(q, auditOK).IsMember(adminCtx, orgID, userID)
	if err != nil || !ok || len(audited) != 1 || audited[0].Action != "admin.cross_org_access" || *audited[0].OrgID != orgID {
		t.Fatalf("admin lintas org: %v %v %+v", ok, err, audited)
	}
	// Admin tetapi org tidak ada, atau principal berbeda, atau tanpa auditor: ditolak.
	q.row = fakeRow{exists: false}
	if ok, _ := NewMembershipWith(q, auditOK).IsMember(adminCtx, orgID, userID); ok {
		t.Fatal("org tidak ada harus ditolak")
	}
	q.row = fakeRow{exists: true}
	if ok, _ := NewMembershipWith(q, auditOK).IsMember(adminCtx, orgID, uuid.NewV7()); ok {
		t.Fatal("principal berbeda harus ditolak")
	}
	if ok, _ := NewMembershipWith(q, nil).IsMember(adminCtx, orgID, userID); ok {
		t.Fatal("tanpa auditor admin tidak boleh lintas org")
	}
	// Audit gagal: fail-closed.
	failAudit := func(context.Context, audit.Entry) error { return errors.New("audit mati") }
	if ok, err := NewMembershipWith(q, failAudit).IsMember(adminCtx, orgID, userID); ok || err == nil {
		t.Fatal("audit gagal harus menolak akses")
	}
	// Galat DB diteruskan.
	q.row = fakeRow{err: errors.New("db mati")}
	if ok, err := NewMembershipWith(q, auditOK).IsMember(ctx, orgID, userID); err == nil || ok {
		t.Fatal("galat DB harus diteruskan (fail-closed)")
	}
}
