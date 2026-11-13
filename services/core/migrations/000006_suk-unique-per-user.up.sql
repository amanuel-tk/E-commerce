BEGIN;

ALTER TABLE products
    DROP CONSTRAINT products_sku_key;

ALTER TABLE products
    ADD CONSTRAINT products_owner_sku_key
    UNIQUE (owner_id, sku);

COMMIT;