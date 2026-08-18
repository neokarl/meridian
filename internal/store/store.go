// Package store holds helpers shared by the repository layers.
//
// Small on purpose: it exists for logic that must behave identically in every
// store, where two copies could silently diverge. IsUniqueViolation is exactly
// that — it decides whether a failed insert becomes a 409 or a 500, and it was
// written out twice, character for character, in users and tenants.
package store

import "strings"

// IsUniqueViolation reports whether err is a Postgres unique-constraint
// violation, so a caller can turn it into a conflict rather than an internal
// error.
//
// It matches on the message because the stores go through GORM, which wraps the
// driver error and does not expose the SQLSTATE. Both spellings are checked:
// pgx surfaces "SQLSTATE 23505", and some paths surface Postgres's own
// "duplicate key value violates unique constraint" text instead.
func IsUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "SQLSTATE 23505") ||
		(strings.Contains(msg, "duplicate key") && strings.Contains(msg, "unique"))
}
