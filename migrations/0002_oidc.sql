-- VibeAtrium M1: OIDC thin IdP state (authorization requests, codes, tokens, signing keys)

CREATE TABLE oidc_auth_requests (
    request_id            uuid PRIMARY KEY,
    client_id             text NOT NULL,
    redirect_uri          text NOT NULL,
    scope                 text NOT NULL DEFAULT '',
    response_type         text NOT NULL DEFAULT 'code',
    response_mode         text NOT NULL DEFAULT '',
    state                 text NOT NULL DEFAULT '',
    nonce                 text NOT NULL DEFAULT '',
    code_challenge        text NOT NULL DEFAULT '',
    code_challenge_method text NOT NULL DEFAULT '',
    prompt                text NOT NULL DEFAULT '',
    login_hint            text NOT NULL DEFAULT '',
    user_id               uuid REFERENCES users(user_id),
    session_id            uuid,
    auth_time             timestamptz,
    done                  boolean NOT NULL DEFAULT false,
    created_at            timestamptz NOT NULL DEFAULT now(),
    expires_at            timestamptz NOT NULL
);
CREATE INDEX idx_oidc_auth_requests_expires ON oidc_auth_requests(expires_at);

CREATE TABLE oidc_auth_codes (
    code_hash             text PRIMARY KEY,
    request_id            uuid NOT NULL REFERENCES oidc_auth_requests(request_id) ON DELETE CASCADE,
    client_id             text NOT NULL,
    redirect_uri          text NOT NULL,
    scope                 text NOT NULL DEFAULT '',
    nonce                 text NOT NULL DEFAULT '',
    code_challenge        text NOT NULL DEFAULT '',
    code_challenge_method text NOT NULL DEFAULT '',
    subject               uuid NOT NULL REFERENCES users(user_id),
    session_id            uuid,
    auth_time             timestamptz NOT NULL DEFAULT now(),
    expires_at            timestamptz NOT NULL,
    consumed_at           timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_oidc_auth_codes_request ON oidc_auth_codes(request_id);

CREATE TABLE oidc_access_tokens (
    token_id   uuid PRIMARY KEY,
    client_id  text NOT NULL,
    subject    uuid NOT NULL REFERENCES users(user_id),
    scope      text NOT NULL DEFAULT '',
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_oidc_access_tokens_subject ON oidc_access_tokens(subject, client_id);

CREATE TABLE oidc_refresh_tokens (
    token_hash text PRIMARY KEY,
    family_id  uuid NOT NULL,
    client_id  text NOT NULL,
    subject    uuid NOT NULL REFERENCES users(user_id),
    session_id uuid,
    scope      text NOT NULL DEFAULT '',
    auth_time  timestamptz NOT NULL,
    amr        jsonb NOT NULL DEFAULT '["pwd"]'::jsonb,
    expires_at timestamptz NOT NULL,
    rotated_at timestamptz,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_oidc_refresh_family ON oidc_refresh_tokens(family_id);
CREATE INDEX idx_oidc_refresh_subject ON oidc_refresh_tokens(subject, client_id);

CREATE TABLE oidc_signing_keys (
    kid         text PRIMARY KEY,
    alg         text NOT NULL DEFAULT 'RS256',
    private_pem text NOT NULL,
    public_pem  text NOT NULL,
    active      boolean NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),
    retired_at  timestamptz
);
