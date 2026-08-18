// Package navigation aggregates service-declared navigation into the
// platform's flattened nav tree. Today it derives the tree from manifests
// at call time; a production implementation might cache + invalidate on
// service events.
package navigation

import (
	"context"
	"sort"

	"github.com/neokarl/sdk-go/contracts"
	"platform/internal/registry"
)

type Service struct{ registry *registry.Service }

func NewService(svc *registry.Service) *Service { return &Service{registry: svc} }

// Tree returns the ordered navigation contributions of all enabled services
// for the given tenant. Used by /api/v1/navigation.
func (s *Service) Tree(ctx context.Context, tenantID string) ([]contracts.NavItem, error) {
	catalog, err := s.registry.ListEnabled(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	var items []contracts.NavItem
	for _, m := range catalog.Services {
		items = append(items, m.Navigation...)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Order < items[j].Order })
	return items, nil
}
