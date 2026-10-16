//go:build integration

package stream

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/testutil"
)

func TestResolveSQLMatchesSchema(t *testing.T) {
	pool, _ := testutil.StartPostgres(t)
	s := NewService(deps.Deps{DB: db.New(pool, nil, nil)})
	for _, typ := range Whitelist {
		if _, err := s.resolve(context.Background(), typ, uuid.New().String()); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("%s: mau ErrNoRows, got %v", typ, err)
		}
	}
}
