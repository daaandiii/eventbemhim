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

// isDeadlock melaporkan tx yang diputus Postgres karena deadlock (SQLSTATE
// 40P01); tx aman diulang dari awal.
func isDeadlock(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "40P01"
}
