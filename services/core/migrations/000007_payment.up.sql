CREATE TABLE payments (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id      uuid        NOT NULL UNIQUE,
    provider      text        NOT NULL,
    provider_ref  text        NOT NULL DEFAULT '',
    checkout_url  text        NOT NULL DEFAULT '',
    amount_minor  bigint      NOT NULL CHECK (amount_minor >= 0),
    currency      text        NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    status        text        NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'succeeded', 'failed', 'cancelled')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX payments_provider_ref_idx ON payments (provider_ref) WHERE provider_ref <> '';