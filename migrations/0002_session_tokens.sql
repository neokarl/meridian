-- BFF: sessions carry the IdP tokens so the gateway can forward them while the
-- browser holds only the opaque session cookie.
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS access_token  TEXT;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS refresh_token TEXT;
