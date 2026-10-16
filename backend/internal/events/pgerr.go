package events

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// isUnique melaporkan pelanggaran UNIQUE (SQLSTATE 23505).
func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}
