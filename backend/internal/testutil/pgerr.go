package testutil

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// Kode SQLSTATE yang sering diperiksa tes.
const (
	CodeInsufficientPrivilege = "42501"
	CodeUniqueViolation       = "23505"
	CodeCheckViolation        = "23514"
	CodeForeignKeyViolation   = "23503"
	CodeRaiseException        = "P0001"
)

// PgCode mengembalikan SQLSTATE dari galat Postgres, atau "" bila err bukan *pgconn.PgError.
func PgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}
