CREATE TABLE stock_items (
    product_id uuid PRIMARY KEY,
    on_hand    integer     NOT NULL DEFAULT 0,
    reserved   integer     NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT stock_on_hand_nonneg   CHECK (on_hand >= 0),
    CONSTRAINT stock_reserved_nonneg  CHECK (reserved >= 0),
    CONSTRAINT stock_reserved_le_hand CHECK (reserved <= on_hand)
);

CREATE TABLE reservations (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id   uuid        NOT NULL UNIQUE,
    status     text        NOT NULL CHECK (status IN ('held','committed','released','expired')),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX reservations_held_expires_idx ON reservations (expires_at) WHERE status = 'held';

CREATE TABLE reservation_items (
    reservation_id uuid    NOT NULL REFERENCES reservations(id) ON DELETE CASCADE,
    product_id     uuid    NOT NULL, 
    quantity       integer NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (reservation_id, product_id)
);