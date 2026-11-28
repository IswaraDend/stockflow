-- StockFlow schema.
-- Applied automatically by the postgres container (docker-entrypoint-initdb.d)
-- and by the Go test harness (internal/testdb) via the embedded copy.

CREATE TABLE products (
    id               SERIAL PRIMARY KEY,
    sku              TEXT        NOT NULL UNIQUE,
    name             TEXT        NOT NULL CHECK (length(btrim(name)) > 0),
    price            INTEGER     NOT NULL CHECK (price >= 0),          -- IDR, integer: no float money
    stock            INTEGER     NOT NULL DEFAULT 0 CHECK (stock >= 0), -- last line of defence against overdraw
    is_active        BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Denormalised: maintained in the same transaction that writes a stock_movements row.
    -- Cheaper than MAX(created_at) per row on every list request.
    last_movement_at TIMESTAMPTZ
);

CREATE INDEX products_name_lower_idx ON products (lower(name));

CREATE TABLE sales_orders (
    id           SERIAL PRIMARY KEY,
    customer     TEXT        NOT NULL CHECK (length(btrim(customer)) > 0),
    status       TEXT        NOT NULL DEFAULT 'CREATED' CHECK (status IN ('CREATED', 'CANCELLED')),
    total        BIGINT      NOT NULL CHECK (total >= 0), -- BIGINT: a large order can exceed INTEGER range in IDR
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    cancelled_at TIMESTAMPTZ,
    CHECK ((status = 'CANCELLED') = (cancelled_at IS NOT NULL))
);

CREATE INDEX sales_orders_created_at_idx ON sales_orders (created_at DESC);

CREATE TABLE sales_order_items (
    id         SERIAL PRIMARY KEY,
    order_id   INTEGER NOT NULL REFERENCES sales_orders (id),
    sku        TEXT    NOT NULL REFERENCES products (sku),
    qty        INTEGER NOT NULL CHECK (qty > 0),
    unit_price INTEGER NOT NULL CHECK (unit_price >= 0),
    UNIQUE (order_id, sku)
);

CREATE TABLE stock_movements (
    id         SERIAL PRIMARY KEY,
    product_id INTEGER     NOT NULL REFERENCES products (id),
    type       TEXT        NOT NULL CHECK (type IN ('in', 'out')),
    qty        INTEGER     NOT NULL CHECK (qty > 0),
    note       TEXT,
    order_id   INTEGER REFERENCES sales_orders (id), -- set when the movement was caused by an order / cancellation
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX stock_movements_product_created_idx ON stock_movements (product_id, created_at DESC, id DESC);
