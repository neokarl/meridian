// Package tenants owns the tenant aggregate: the isolation boundary every
// other service scopes its data to. Phase 1 ran a single implicit "default"
// tenant; this is the real model + persistence + CRUD, exposed over gRPC.
package tenants

import (
	"errors"
	"time"
)

// Tenant is an isolation boundary (an organization / workspace).
type Tenant struct {
	ID        string
	Name      string
	Slug      string // url-safe unique handle
	Status    string // active | suspended
	CreatedAt time.Time
	UpdatedAt time.Time
}

const (
	StatusActive    = "active"
	StatusSuspended = "suspended"
)

var (
	ErrNotFound  = errors.New("tenant not found")
	ErrSlugTaken = errors.New("tenant slug already in use")
	ErrInvalid   = errors.New("invalid tenant input")
)

// CreateInput is the payload for creating a tenant.
type CreateInput struct {
	Name string
	Slug string // optional; derived from Name when empty
}
