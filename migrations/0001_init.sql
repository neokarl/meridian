-- Initial platform schema — the single source of truth for the Postgres
-- store. Apply it with the migration command: `go run ./cmd/migrate`
-- (or the built `migrate` binary). The application no longer creates tables
-- at boot; the schema must exist before `cmd/api` starts.

CREATE TABLE IF NOT EXISTS tenants (
    id         TEXT        PRIMARY KEY,
    name       TEXT        NOT NULL,
    slug       TEXT        NOT NULL UNIQUE,
    status     TEXT        NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The service registry: one row per installed service per tenant. Manifest
-- (routes, navigation, API + gRPC contract) is stored verbatim as JSONB.
CREATE TABLE IF NOT EXISTS services (
    tenant_id    TEXT        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    service_id   TEXT        NOT NULL,
    manifest     JSONB       NOT NULL,
    stage        TEXT        NOT NULL,
    enabled      BOOLEAN     NOT NULL,
    installed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error   TEXT,
    PRIMARY KEY (tenant_id, service_id)
);
CREATE INDEX IF NOT EXISTS services_enabled_idx ON services (tenant_id, enabled);

-- Users + opaque session tokens. Roles/permissions are JSONB (GORM
-- serializer:json) to avoid the lib/pq array-type dependency. Session
-- tokens are random values looked up server-side per request.
CREATE TABLE IF NOT EXISTS users (
    id            TEXT        PRIMARY KEY,
    username      TEXT        NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    display_name  TEXT        NOT NULL,
    email         TEXT,
    roles         JSONB       NOT NULL DEFAULT '[]'::jsonb,
    permissions   JSONB       NOT NULL DEFAULT '[]'::jsonb,
    tenant_id     TEXT        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS users_tenant_idx ON users (tenant_id);

CREATE TABLE IF NOT EXISTS sessions (
    token      TEXT        PRIMARY KEY,
    user_id    TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS sessions_user_idx ON sessions (user_id);
CREATE INDEX IF NOT EXISTS sessions_expires_idx ON sessions (expires_at);

-- Durable audit log. tenant_id is intentionally not a FK (entries must
-- survive tenant deletion, and may be attributed to no tenant).
CREATE TABLE IF NOT EXISTS audit_logs (
    id         TEXT        PRIMARY KEY,
    timestamp  TIMESTAMPTZ NOT NULL DEFAULT now(),
    actor      TEXT        NOT NULL DEFAULT '',
    tenant_id  TEXT        NOT NULL DEFAULT '',
    action     TEXT        NOT NULL DEFAULT '',
    target     TEXT        NOT NULL DEFAULT '',
    outcome    TEXT        NOT NULL DEFAULT '',
    request_id TEXT        NOT NULL DEFAULT '',
    meta       JSONB
);
CREATE INDEX IF NOT EXISTS audit_logs_ts_idx ON audit_logs (timestamp DESC);
CREATE INDEX IF NOT EXISTS audit_logs_tenant_idx ON audit_logs (tenant_id);
CREATE INDEX IF NOT EXISTS audit_logs_action_idx ON audit_logs (action);
