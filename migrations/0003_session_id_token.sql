-- id_token holds the IdP's ID token, kept so logout can pass it as the OIDC
-- `id_token_hint` to the end_session_endpoint (RP-initiated logout) — that ends
-- the Keycloak SSO session without a confirmation prompt.
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS id_token TEXT;
