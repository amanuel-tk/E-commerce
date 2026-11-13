BEGIN;

ALTER TABLE products
    DROP CONSTRAINT products_owner_sku_key;

ALTER TABLE products
    ADD CONSTRAINT products_sku_key
    UNIQUE (sku);

COMMIT;