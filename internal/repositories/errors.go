package repositories

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// var ErrNotFound = errors.New("not found")
// why ErrNotFound ; cause we dont want to leak gorm specific repositry level error
// to our service layer
// “This was not a normal not-found case. Something else actually went wrong with the DB/query.”
// So repo just passes the error upward.
// Problem: if we returned error
//
// service now knows about GORM
// service is coupled to DB library details
// if you later switch from GORM to raw SQL / sqlx / pgx, service code may need changes

// ErrNotFound is returned when a queried record does not exist.
// Services check for this sentinel instead of importing gorm directly.
var ErrNotFound = errors.New("record not found")

// ErrDuplicate is returned when an insert breaks a unique constraint.
var ErrDuplicate = errors.New("record already exists")

// uniqueViolation is Postgres' SQLSTATE for a broken unique constraint.
const uniqueViolation = "23505"

// translate turns a unique-constraint error from Postgres into ErrDuplicate,
// so services never need to know Postgres error codes.
func translate(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return errors.Join(ErrDuplicate, err)
	}
	return err
}
