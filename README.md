# StockFlow — Inventory & Sales (mini ERP module)

A full vertical slice: **PostgreSQL → Go API → React + TypeScript UI**. A warehouse supervisor manages products, adjusts stock, and records sales orders that consume stock, with no overselling under concurrency.

```
stockflow/
├── backend/            Go 1.25 service (net/http + pgx)
│   ├── cmd/server/         entrypoint
│   ├── internal/inventory/ business logic + all SQL (transactions live here)
│   ├── internal/httpapi/   routes, JSON envelope, error → status mapping
│   ├── internal/testdb/    throw-away Postgres DB per test package
│   └── migrations/         001_schema.sql, 002_seed.sql (used by compose AND tests)
├── frontend/           React 19 + TypeScript (strict) + Vite
│   └── src/api/            types.ts (shared contract types) · client.ts (the only fetch caller)
├── docker-compose.yml  db + backend + frontend
└── README.md
```

---

## 1. Run it

### Option A: everything in Docker (one command)

```bash
docker compose up --build
```

| Service  | URL                     | Notes |
|----------|-------------------------|-------|
| UI       | http://localhost:5173   | nginx serves the built app and proxies `/api` → backend |
| API      | http://localhost:8080   | Go service |
| Postgres | localhost:5432          | `stockflow` / `stockflow`, db `stockflow` |

The schema and seed run automatically the first time the `db` volume is created (`backend/migrations` is mounted into `docker-entrypoint-initdb.d`). To reset to a clean seed:

```bash
docker compose down -v && docker compose up --build
```

### Option B: database in Docker, apps on the host (for development)

Requires Go ≥ 1.25 and Node ≥ 20.19.

```bash
docker compose up -d db                       # Postgres with migrations + seed
cd backend && go run ./cmd/server             # API on :8080
cd frontend && npm install && npm run dev     # UI on :5173 (proxies /api → :8080)
```

Environment variables (all optional):

| Var | Default | Used by |
|-----|---------|---------|
| `DATABASE_URL` | `postgres://stockflow:stockflow@localhost:5432/stockflow?sslmode=disable` | backend |
| `PORT` | `8080` | backend |
| `CORS_ORIGINS` | *(empty: CORS off)* | backend. Comma-separated origins, only needed if the UI is served from another origin without a proxy |
| `VITE_API_TARGET` | `http://localhost:8080` | Vite dev proxy target |
| `TEST_DATABASE_URL` | `postgres://stockflow:stockflow@localhost:5432/postgres?sslmode=disable` | backend tests (admin connection, must be allowed to `CREATE DATABASE`) |

**CORS vs proxy:** I chose a **proxy** in both setups. In dev, Vite proxies `/api`; in Docker, nginx does. The browser only ever talks to one origin, so there are no preflights and no CORS config to get wrong. CORS middleware exists but is off unless `CORS_ORIGINS` is set.

### Tests

```bash
# Backend: needs Postgres reachable (e.g. `docker compose up -d db`)
cd backend && go test -race ./...

# Frontend: pure logic, no backend needed
cd frontend && npm test
```

Backend tests run against **real PostgreSQL**. Each test package creates its own `stockflow_test_<random>` database, applies `001_schema.sql` and drops the database afterwards. The guarantees under test (guarded `UPDATE`s, row locks, rollbacks) are database behaviour that a mock cannot prove.

---

## 2. API

All errors use one envelope:

```json
{ "error": { "code": "INSUFFICIENT_STOCK", "message": "…", "sku": "KCP-013", "available": 3,
             "details": [ { "field": "items[1].sku", "message": "unknown sku NOPE" } ] } }
```

`code` and `message` are always present. `details`, `sku` and `available` appear when relevant. `available: 0` is always sent, never dropped.

| Method | Path | Success | Errors |
|---|---|---|---|
| GET | `/api/products?search=&filter=&page=&limit=` | 200 `{data,page,limit,total}` | 400 bad `filter` |
| POST | `/api/products` | 201 product | 400 `VALIDATION_ERROR`, 409 `SKU_TAKEN` |
| GET | `/api/products/{id}` | 200 product | 404 |
| PUT | `/api/products/{id}` | 200 product | 400, 404, 409 `SKU_TAKEN`, 409 `PRODUCT_HAS_HISTORY` (SKU change) |
| DELETE | `/api/products/{id}` | 204 | 404, 409 `PRODUCT_HAS_HISTORY` |
| POST | `/api/products/{id}/stock` | 201 `{product, movement}` | 400, 404, 409 `INSUFFICIENT_STOCK` + `available` |
| GET | `/api/products/{id}/movements` | 200 `{data:[…]}` newest first | 404 |
| GET | `/api/orders?page=&limit=` | 200 `{data,page,limit,total}` | n/a |
| POST | `/api/orders` (optional `Idempotency-Key` header) | 201 order | 400 `VALIDATION_ERROR`, 409 `INSUFFICIENT_STOCK` + `sku` + `available`, 422 `IDEMPOTENCY_KEY_REUSED` |
| GET | `/api/orders/{id}` | 200 order | 404 |
| POST | `/api/orders/{id}/cancel` | 200 order | 404, 409 `ORDER_ALREADY_CANCELLED` |
| GET | `/api/summary` | 200 `{total_products, active_products, total_stock_value, low_stock_count}` | n/a |
| GET | `/api/reports/daily-sales?date=YYYY-MM-DD` | 200 `{date, timezone, order_count, cancelled_count, items_sold, revenue}` | 400 bad date |

Additions beyond the given contract are additive only: `filter` on the product list, `GET /api/products/{id}`, `GET /api/orders`, `/api/summary`, the daily report, and extra fields (`order_id` on movements, `product_name`/`subtotal` on order items).

### curl examples

```bash
# List / search / filter (filter: all | active | inactive | low_stock)
curl "localhost:8080/api/products?search=beras&page=1&limit=10"
curl "localhost:8080/api/products?filter=low_stock"

# Create, update, delete
curl -X POST localhost:8080/api/products -H 'Content-Type: application/json' \
  -d '{"sku":"SKU-NEW","name":"Garam Dapur 500 g","price":6500}'
curl -X PUT localhost:8080/api/products/16 -H 'Content-Type: application/json' \
  -d '{"sku":"SKU-NEW","name":"Garam Dapur 500 g","price":7000,"is_active":true}'
curl -i -X DELETE localhost:8080/api/products/15        # TSU-015 has no history → 204
curl -i -X DELETE localhost:8080/api/products/1         # 409 PRODUCT_HAS_HISTORY

# Stock in / out (out beyond stock → 409 INSUFFICIENT_STOCK with "available")
curl -X POST localhost:8080/api/products/13/stock -H 'Content-Type: application/json' \
  -d '{"type":"in","qty":20,"note":"PO-2026-114"}'
curl -X POST localhost:8080/api/products/13/stock -H 'Content-Type: application/json' \
  -d '{"type":"out","qty":999}'
curl localhost:8080/api/products/13/movements

# Orders: prices come from the DB; any client-sent price/total is ignored
curl -X POST localhost:8080/api/orders -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: 3f1c2b9e-retry-safe' \
  -d '{"customer":"Toko Sumber Rejeki","items":[{"sku":"BRS-001","qty":2},{"sku":"MNY-002","qty":3}]}'
curl -X POST localhost:8080/api/orders -H 'Content-Type: application/json' \
  -d '{"customer":"X","items":[{"sku":"KCP-013","qty":9999}]}'          # 409, sku + available
curl -X POST localhost:8080/api/orders -H 'Content-Type: application/json' \
  -d '{"customer":"","items":[{"sku":"BRS-001","qty":0},{"sku":"brs-001","qty":1}]}'  # 400 + details
curl localhost:8080/api/orders/1
curl -X POST localhost:8080/api/orders/2/cancel       # 200; again → 409 ORDER_ALREADY_CANCELLED

curl localhost:8080/api/summary
curl "localhost:8080/api/reports/daily-sales?date=2026-11-28"
```

---

## 3. Design decisions

### Data safety (the core)

* **Stock changes only through a guarded `UPDATE`.** Order lines run
  `UPDATE products SET stock = stock - $qty … WHERE sku = $sku AND stock >= $qty AND is_active RETURNING id, price`.
  The check and the write are one atomic statement under the row lock. There is never a SELECT-then-UPDATE. If no row comes back, we read `stock` only to fill `available` in the 409. The `CHECK (stock >= 0)` constraint is a second line of defence.
* **One transaction per order.** Validate, decrement every line, insert the order, items and `out` movements, then commit. The first line that fails returns `INSUFFICIENT_STOCK` and the deferred rollback undoes earlier decrements, so nothing changes.
* **No deadlocks between multi-item orders.** Lines are decremented in **SKU order**, so two orders touching {A,B} and {B,A} always lock rows in the same order. Cancellation restores stock in the same order. A test covers this.
* **Unit price is read in the same statement that locks the row** (`RETURNING price`). The price on the order is the price at the moment the stock was taken. The client never sends prices, and the request DTO has no price field.
* **Validate before writing.** Shape checks (empty items, qty ≤ 0 or non-integer, duplicate SKUs (case-insensitive), missing customer) run in pure Go and collect *all* errors. Then one `SELECT … WHERE sku = ANY($1)` rejects unknown or inactive SKUs. Only after that do any stock writes happen.
* **Cancellation is safe under concurrency.** `UPDATE sales_orders SET status='CANCELLED' WHERE id=$1 AND status='CREATED'` acts as a compare-and-set. A second, concurrent cancel blocks, re-checks, matches nothing and gets a 409. Stock is restored exactly once, with `in` movements linked by `order_id`.
* **Idempotency-Key (bonus).** Inside the order transaction we `INSERT INTO idempotency_keys … ON CONFLICT DO NOTHING`. A concurrent duplicate blocks on the unique index until the first request commits, then replays the stored order (`201` + `Idempotent-Replayed: true`). Reusing a key with a different body (compared by a fingerprint of customer + sorted items) gives a 422. A failed attempt rolls the key back with everything else, so a retry can still succeed. The UI makes one key per form draft and a new one when the draft changes.
* **Money is integer IDR** everywhere. `products.price` and `unit_price` are `INTEGER` as specified. I widened `sales_orders.total` to **`BIGINT`**, because 100 lines × qty 1,000,000 × Rp 2.1 bn overflows `INTEGER`. The summary uses `sum(price::bigint * stock)`.

### `last_movement_at`: maintained on the row

I store it on `products` and set it to `now()` in the **same `UPDATE`** that changes stock: adjustments, order lines and cancellations. Every movement also gets the same timestamp. The list endpoint therefore needs no `MAX()` subquery or join per row, and the value can't drift, because stock never changes without a movement. The seed back-fills it from the movements table.

### Other rules I chose

* **SKUs are normalised** (trimmed, upper-cased, `[A-Z0-9._-]`) so `brs-001` and `BRS-001` can't become two products.
* **Stock is not editable through `PUT`**, only through movements, so the ledger stays complete. Seed data and tests check `stock == Σin − Σout`.
* **A SKU can't change once the product has history** (`409 PRODUCT_HAS_HISTORY`), because order items reference `products(sku)`. **Delete** is refused for the same reason. The UI suggests deactivating instead.
* **Inactive products can't be ordered** (400) but can still receive or issue stock manually.
* **Low stock** means `stock ≤ 10`, counted over all products (the same rule as the list filter).
* **Daily sales** uses the business timezone **Asia/Jakarta (GMT+7)**. Revenue counts non-cancelled orders only.
* **Malformed JSON** gives `400 INVALID_JSON`. Numbers are decoded as `json.Number`, so `1.5`, `-3` and `"abc"` each produce a precise field message instead of a generic decode error.

### Frontend

* `src/api/types.ts` holds every contract type. `src/api/client.ts` is the **only** module that calls `fetch`, builds URLs or parses the error envelope into a typed `ApiError` (`code`, `details`, `sku`, `available`). It also turns "backend down" (network failure or proxy 502) into `NETWORK_ERROR`. There is no `any` on domain data.
* TanStack Query handles caching. After **every** mutation (and after 409s, since they mean our view was stale), one `invalidateInventory()` refreshes products, summary, movements, orders and the daily report. This is how "stock is visibly restored after cancel" and "summary refreshed after mutations" work.
* **How errors reach the screen:** the adjust-stock 409 shows *"Only N units available"* inside the modal. An order 409 highlights **the exact line** whose SKU failed, with its available quantity. An order 400 maps `items[i].field` details onto line *i*, and the full list is shown too. Product 409s (`SKU_TAKEN`, `PRODUCT_HAS_HISTORY`) show inline.
* The three list states can all be reached. **Loading:** skeleton rows on first load. **Empty:** search for `zzz`. **Error:** stop the backend, then *Retry* recovers.
* Search is debounced at 300 ms (`useDebounce`). Filtering and pagination happen on the server.

---

## 4. Tests

**Backend** (`go test -race ./...`), against real Postgres:

| Area | Tests |
|---|---|
| Required (a) | `TestAdjustStock_InsufficientRejectedWithNothingWritten`, `TestCreateOrder_InsufficientStockChangesNothing`: the first line is decremented, the second fails, and we assert stock, orders, items and movements are all unchanged |
| Required (b) | `TestAdjustStock_HappyPathWritesMovementAndUpdatesStock`, `TestCreateOrder_HappyPath`: stock, movement rows, DB prices, server total |
| Concurrency | 60 buyers racing for 10 units (exactly 10 succeed, stock 0, 10 movements). Mixed quantities (stock + sold == opening, ledger == stock). Opposite-order multi-item orders (no deadlock). Concurrent stock-outs. Orders + adjustments mixed. 20 concurrent cancels (restored once). 15 concurrent retries with one Idempotency-Key (one order) |
| Rules | validation before writes, price-at-order-time, cancel/404/409, product CRUD + history rules, search escaping (`%`), filters, paging, summary, seed consistency |
| HTTP contract | status codes and envelope shapes (`sku`, `available` incl. 0, `details`), client-sent prices ignored, idempotency header, JSON 404 |
| Pure | order/product/stock validation tables, idempotency fingerprint |

As a sanity check, I removed `AND stock >= $2` from the order `UPDATE`. The oversell and no-partial-write tests failed as expected, so they do guard the behaviour.

**Frontend** (`npm test`, Vitest): Rupiah formatting, `timeAgo`, Jakarta date, qty / order-draft / product-form validation, server field-path mapping, error-envelope parsing (including junk bodies), and the API client with a mocked `fetch` (Idempotency-Key header sent, no prices in the body, network failure mapping, 204 handling).

---

## 5. What I would improve next

* **Migrations tool** (goose or golang-migrate) instead of initdb scripts. Initdb only runs on an empty volume, which is fine for a test but not for evolving a schema.
* **Component and E2E tests** (React Testing Library for the order form's 409 highlighting, Playwright for the full flow against compose), plus CI running both suites.
* **Idempotency key expiry** (TTL cleanup job), and scoping keys per client once there is auth.
* **Auth and audit:** who adjusted stock or cancelled an order (`created_by` on movements).
* **Optimistic concurrency on `PUT`** (`If-Match` / version column), so two supervisors editing a product don't silently overwrite each other.
* Keyset pagination for movements and orders. `pg_trgm` index if the product search gets large.
* Partial cancellation / returns, and a reservation step if orders ever get a "draft → confirmed" lifecycle.
* Structured request IDs in logs, and Prometheus metrics for 409 rates (oversell attempts are a useful business signal).

---

## 6. Time spent

_TODO: fill in honestly before submitting (hours, and which tools/assistants were used)._
