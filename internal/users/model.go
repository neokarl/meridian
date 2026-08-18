// Package users owns the User aggregate: identity + password material +
// platform RBAC fields (roles, permissions). Authentication credentials are
// stored as a bcrypt hash; the cleartext password never leaves the request
// pipeline.
package users

import (
	"errors"
	"time"
)

type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	DisplayName  string    `json:"displayName"`
	Email        string    `json:"email,omitempty"`
	Roles        []string  `json:"roles"`
	Permissions  []string  `json:"permissions"`
	TenantID     string    `json:"tenantId"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

var (
	ErrNotFound           = errors.New("user not found")
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrUsernameTaken      = errors.New("username already in use")
)
