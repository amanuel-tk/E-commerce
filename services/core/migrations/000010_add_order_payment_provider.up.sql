ALTER TABLE orders
ADD COLUMN payment_provider TEXT NOT NULL DEFAULT 'fake';

ALTER TABLE orders
ADD CONSTRAINT orders_payment_provider_check
CHECK (payment_provider ~ '^[a-z][a-z0-9_-]{0,31}$');

ALTER TABLE orders
ALTER COLUMN payment_provider DROP DEFAULT;