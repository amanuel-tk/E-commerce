BEGIN;

DROP INDEX products_owner_created_idx;

ALTER TABLE products
DROP CONSTRAINT products_owner_fk;

ALTER TABLE products
DROP COLUMN owner_id;

COMMIT;