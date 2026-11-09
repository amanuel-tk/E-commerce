BEGIN;

ALTER TABLE products
ADD COLUMN owner_id uuid;

ALTER TABLE products
ADD CONSTRAINT products_owner_fk
FOREIGN KEY (owner_id)
REFERENCES users (id)
ON DELETE RESTRICT;

CREATE INDEX products_owner_created_idx
ON products (owner_id, created_at DESC, id DESC);

COMMIT;