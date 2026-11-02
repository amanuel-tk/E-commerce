BEGIN;

CREATE TABLE categories (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text        NOT NULL,
    slug       text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT categories_name_key    UNIQUE (name),
    CONSTRAINT categories_slug_key    UNIQUE (slug),
    CONSTRAINT categories_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT categories_slug_format CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(slug) <= 100)
);

CREATE TABLE products (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    sku         text        NOT NULL,
    name        text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    price_minor bigint      NOT NULL, 
    currency    text        NOT NULL,
    category_id uuid        NOT NULL,
    status      text        NOT NULL DEFAULT 'draft',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT products_sku_key             UNIQUE (sku),
    CONSTRAINT products_category_fk         FOREIGN KEY (category_id) REFERENCES categories (id) ON DELETE RESTRICT,
    CONSTRAINT products_sku_format          CHECK (sku ~ '^[A-Z0-9][A-Z0-9._-]{1,63}$'),
    CONSTRAINT products_name_length         CHECK (char_length(name) BETWEEN 1 AND 200),
    CONSTRAINT products_description_length  CHECK (char_length(description) <= 5000),
    CONSTRAINT products_price_range         CHECK (price_minor BETWEEN 0 AND 100000000000),
    CONSTRAINT products_currency_format     CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT products_status_valid        CHECK (status IN ('draft', 'active', 'archived'))
);

CREATE INDEX products_category_id_idx ON products (category_id);

CREATE INDEX products_status_created_idx ON products (status, created_at DESC, id DESC);

COMMIT;