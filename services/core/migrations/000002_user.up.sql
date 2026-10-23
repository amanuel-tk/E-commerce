BEGIN;
CREATE TABLE users (
    id                uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    email             text        NOT NULL,
    username          text        NOT NULL,
    password_hash     text        NOT NULL,
    display_name      text        NOT NULL DEFAULT '',
    email_verified_at timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT users_email_key          UNIQUE (email),
    CONSTRAINT users_username_key       UNIQUE (username),
    CONSTRAINT users_email_lowercase    CHECK (email = lower(email)),
    CONSTRAINT users_email_length       CHECK (char_length(email) BETWEEN 3 AND 254),
    CONSTRAINT users_username_format    CHECK (username ~ '^[a-z0-9_]{3,30}$'),
    CONSTRAINT users_display_name_len   CHECK (char_length(display_name) <= 100)
);
CREATE TABLE user_roles (
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role       text        NOT NULL,
    granted_at timestamptz NOT NULL DEFAULT now(),
    granted_by uuid        REFERENCES users (id) ON DELETE SET NULL,

    PRIMARY KEY (user_id, role),
    CONSTRAINT user_roles_role_valid CHECK (role IN ('customer', 'admin'))
);

CREATE TABLE refresh_tokens (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    family_id  uuid        NOT NULL,
    token_hash bytea       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    revoked_at timestamptz,

    CONSTRAINT refresh_tokens_token_hash_key UNIQUE (token_hash),
    CONSTRAINT refresh_tokens_hash_len       CHECK (octet_length(token_hash) = 32)
);

CREATE INDEX refresh_tokens_family_id_idx  ON refresh_tokens (family_id);  
CREATE INDEX refresh_tokens_user_id_idx    ON refresh_tokens (user_id);
CREATE INDEX refresh_tokens_expires_at_idx ON refresh_tokens (expires_at);

CREATE TABLE user_tokens (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose    text        NOT NULL,
    token_hash bytea       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,

    CONSTRAINT user_tokens_token_hash_key UNIQUE (token_hash),
    CONSTRAINT user_tokens_hash_len       CHECK (octet_length(token_hash) = 32),
    CONSTRAINT user_tokens_purpose_valid  CHECK (purpose IN ('verify_email', 'reset_password'))
);

CREATE INDEX user_tokens_user_purpose_idx ON user_tokens (user_id, purpose) WHERE used_at IS NULL;
CREATE INDEX user_tokens_expires_at_idx   ON user_tokens (expires_at);

COMMIT;