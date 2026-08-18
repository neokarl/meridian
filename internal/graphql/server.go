package graphql

import (
	"context"
	"fmt"
	"net/http"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/transport"

	sdkauth "github.com/neokarl/sdk-go/auth"
	"platform/internal/users"
)

// requiresRole enforces the @requiresRole contract directive: the caller's
// verified identity must carry the named role, else the field is denied.
func requiresRole(ctx context.Context, _ any, next graphql.Resolver, role string) (any, error) {
	id, ok := sdkauth.IdentityFrom(ctx)
	if !ok || id.Subject == "" {
		return nil, fmt.Errorf("unauthenticated")
	}
	for _, r := range id.Roles {
		if r == role {
			return next(ctx)
		}
	}
	return nil, fmt.Errorf("forbidden: requires role %q", role)
}

// Handler builds the platform subgraph's HTTP handler (POST/GET GraphQL over
// /graphql). The Apollo Router calls this to fetch the subgraph SDL (_service)
// and resolve User entities.
func Handler(u *users.Service) http.Handler {
	es := NewExecutableSchema(Config{
		Resolvers:  New(u),
		Directives: DirectiveRoot{RequiresRole: requiresRole},
	})
	srv := handler.New(es)
	srv.AddTransport(transport.POST{})
	srv.AddTransport(transport.GET{})
	srv.Use(extension.Introspection{})
	return srv
}
