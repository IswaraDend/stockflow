-- Idempotency-Key support for POST /api/orders: a retried request returns the
-- order created by the first attempt instead of creating a second one.
CREATE TABLE idempotency_keys (
    key          TEXT PRIMARY KEY,
    request_hash TEXT        NOT NULL,
    order_id     INTEGER REFERENCES sales_orders (id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
