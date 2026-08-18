// Package config loads platform configuration from env (production) or
// defaults (dev). Wired in main.go.
//
// In dev, a `.env` file in the working directory is loaded automatically
// (see godotenv.Load below). Real env vars always win over .env values.
package config

import (
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Env           string // "dev" | "staging" | "prod"
	Version       string // platform version, semver
	BindAddr      string // host:port for the HTTP server
	GRPCBindAddr  string // host:port for the gRPC server (built-in services)
	GRPCAdvertise string // host:port peers dial for gRPC (manifest grpcAddress)
	PostgresDSN   string // required; the api exits at boot if empty
	RedisAddr     string // empty = use in-process pubsub
	OIDCIssuer    string // empty = DevVerifier; set = verify JWTs via this issuer's JWKS
	// OIDCAudience is the value that must appear in a token's `aud` claim.
	// Required when OIDCIssuer is set, unless OIDCSkipAudienceCheck is.
	OIDCAudience string
	// OIDCSkipAudienceCheck accepts any audience from the issuer. Signature,
	// issuer and expiry are still verified.
	//
	// The audience claim is what distinguishes a token minted for this service
	// from one minted for something else in the same realm, so skipping it only
	// stays harmless while this is the realm's sole relying party. Keycloak emits
	// `aud: ["account"]` without an audience protocol mapper, which is why the
	// skip exists at all — see .env.example.
	OIDCSkipAudienceCheck bool
	AuthzClient           string   // Keycloak resource-server client id owning the Authorization Services model (PDP)
	AuthzClientSecret     string   // its secret — the platform authenticates to the Keycloak Admin API as this service account
	GRPCTLSCA             string   // CA bundle path; set with cert+key = require mutual TLS on gRPC
	GRPCTLSCert           string   // server certificate path
	GRPCTLSKey            string   // server private key path
	CORSOrigins           []string // empty = allow * (dev only)

	// BFF edge (OIDC Authorization-Code login + GraphQL proxy). Enabled when
	// OIDCIssuer and BFFClientSecret are set.
	BFFClientID     string
	BFFClientSecret string
	BFFRedirectURL  string // this edge's /auth/callback URL
	RouterURL       string // federation router GraphQL endpoint the BFF proxies to
	AppRedirect     string // where to send the browser after login
	DefaultTenant   string
	SeedDevServices bool
}

// Load reads env vars with sensible dev defaults so `go run ./cmd/api`
// boots without any setup. If a `.env` file exists in the working
// directory, it's loaded first — but existing env vars take precedence.
func Load() Config {
	// Silent on absence — .env is a dev convenience, not a requirement.
	_ = godotenv.Load()

	return Config{
		Env:                   getenv("PLATFORM_ENV", "dev"),
		Version:               getenv("PLATFORM_VERSION", "1.0.0"),
		BindAddr:              getenv("PLATFORM_BIND", ":8080"),
		GRPCBindAddr:          getenv("PLATFORM_GRPC_BIND", ":9090"),
		GRPCAdvertise:         getenv("PLATFORM_GRPC_ADVERTISE", "localhost:9090"),
		PostgresDSN:           os.Getenv("POSTGRES_DSN"),
		RedisAddr:             os.Getenv("REDIS_ADDR"),
		OIDCIssuer:            os.Getenv("OIDC_ISSUER"),
		OIDCAudience:          os.Getenv("OIDC_AUDIENCE"),
		OIDCSkipAudienceCheck: getbool("OIDC_SKIP_AUDIENCE_CHECK", false),
		AuthzClient:           getenv("KEYCLOAK_AUTHZ_CLIENT", "platform"),
		AuthzClientSecret:     getenv("KEYCLOAK_AUTHZ_CLIENT_SECRET", "platform-secret"),
		GRPCTLSCA:             os.Getenv("GRPC_TLS_CA"),
		GRPCTLSCert:           os.Getenv("GRPC_TLS_CERT"),
		GRPCTLSKey:            os.Getenv("GRPC_TLS_KEY"),
		BFFClientID:           getenv("BFF_CLIENT_ID", "platform-bff"),
		BFFClientSecret:       os.Getenv("BFF_CLIENT_SECRET"),
		BFFRedirectURL:        getenv("BFF_REDIRECT_URL", "http://localhost:8080/auth/callback"),
		RouterURL:             getenv("ROUTER_URL", "http://localhost:4000/"),
		AppRedirect:           getenv("APP_REDIRECT", "/"),
		CORSOrigins:           splitCSV(getenv("CORS_ORIGINS", "http://localhost:3000")),
		DefaultTenant:         getenv("DEFAULT_TENANT", "default"),
		SeedDevServices:       getbool("SEED_DEV_SERVICES", true),
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getbool(k string, def bool) bool {
	if v := os.Getenv(k); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := parts[:0]
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
