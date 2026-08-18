package registry

import (
	"context"
	"errors"

	"github.com/neokarl/sdk-go/contracts"
)

// Store is the persistence surface for service records. Implemented by
// PostgresStore in store_postgres.go — the only supported backend.
type Store interface {
	List(ctx context.Context, tenantID string) ([]contracts.ServiceRecord, error)
	Get(ctx context.Context, tenantID, serviceID string) (*contracts.ServiceRecord, error)
	Upsert(ctx context.Context, record contracts.ServiceRecord) error
	Delete(ctx context.Context, tenantID, serviceID string) error
}

var ErrNotFound = errors.New("service not found")
