BEGIN;

CREATE SEQUENCE refresh_tokens_code_seq;

CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY,
    code TEXT NOT NULL UNIQUE DEFAULT ('RTK-' || lpad(nextval('refresh_tokens_code_seq')::text, 6, '0')),
    user_code TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    family_code TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX refresh_tokens_user_code_idx ON refresh_tokens (user_code);
CREATE INDEX refresh_tokens_family_code_idx ON refresh_tokens (family_code);

COMMIT;
