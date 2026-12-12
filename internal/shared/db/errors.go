package db

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// UniqueConstraint extracts the violated PostgreSQL unique constraint name for SQLSTATE 23505.
func UniqueConstraint(err error) (string, bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return pgErr.ConstraintName, true
	}
	return "", false
}
