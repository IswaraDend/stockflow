package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow/backend/internal/httpapi"
	"stockflow/backend/internal/inventory"
	"stockflow/backend/internal/testdb"
)

var (
	pool *pgxpool.Pool
	srv  *httptest.Server
)

func TestMain(m *testing.M) {
	p, cleanup, err := testdb.Open(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "integration tests need PostgreSQL:", err)
		os.Exit(1)
	}
	pool = p
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv = httptest.NewServer(httpapi.New(inventory.NewService(p), httpapi.Options{Logger: quiet}))
	code := m.Run()
	srv.Close()
	cleanup()
	os.Exit(code)
}

type resp struct {
	status int
	header http.Header
	body   map[string]any
}

func call(t *testing.T, method, path string, body any, headers ...string) resp {
	t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = bytes.NewBufferString(b)
	default:
		buf, _ := json.Marshal(b)
		rd = bytes.NewReader(buf)
	}
	req, _ := http.NewRequest(method, srv.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := resp{status: res.StatusCode, header: res.Header}
	raw, _ := io.ReadAll(res.Body)
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out.body); err != nil {
			t.Fatalf("%s %s: non-JSON body %q", method, path, raw)
		}
	}
	return out
}

func errObj(t *testing.T, r resp) map[string]any {
	t.Helper()
	e, ok := r.body["error"].(map[string]any)
	if !ok {
		t.Fatalf("missing error envelope: %v", r.body)
	}
	return e
}

func setup(t *testing.T) {
	t.Helper()
	if err := testdb.Reset(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	for _, p := range []map[string]any{
		{"sku": "A", "name": "Alpha", "price": 10000},
		{"sku": "B", "name": "Beta", "price": 2500},
	} {
		if r := call(t, "POST", "/api/products", p); r.status != 201 {
			t.Fatalf("create product: %d %v", r.status, r.body)
		}
	}
	call(t, "POST", "/api/products/1/stock", map[string]any{"type": "in", "qty": 5})
	call(t, "POST", "/api/products/2/stock", map[string]any{"type": "in", "qty": 5})
}

func TestProductsContract(t *testing.T) {
	setup(t)

	r := call(t, "GET", "/api/products?search=alp&page=1&limit=10", nil)
	if r.status != 200 || r.body["total"].(float64) != 1 || r.body["page"].(float64) != 1 || r.body["limit"].(float64) != 10 {
		t.Fatalf("list: %d %v", r.status, r.body)
	}
	first := r.body["data"].([]any)[0].(map[string]any)
	if _, ok := first["last_movement_at"].(string); !ok {
		t.Fatalf("last_movement_at should be an ISO string: %v", first)
	}

	r = call(t, "POST", "/api/products", map[string]any{"sku": "", "name": "", "price": -1})
	if r.status != 400 || len(errObj(t, r)["details"].([]any)) != 3 {
		t.Fatalf("validation: %d %v", r.status, r.body)
	}
	r = call(t, "POST", "/api/products", map[string]any{"sku": "C", "name": "C", "price": 1.5})
	if r.status != 400 {
		t.Fatalf("float price must be rejected: %d", r.status)
	}
	r = call(t, "POST", "/api/products", map[string]any{"sku": "a", "name": "dup", "price": 1})
	if r.status != 409 || errObj(t, r)["code"] != "SKU_TAKEN" {
		t.Fatalf("duplicate sku: %d %v", r.status, r.body)
	}
	r = call(t, "POST", "/api/products", map[string]any{"sku": "NEW", "name": "Never stocked", "price": 0})
	if r.status != 201 || r.body["last_movement_at"] != nil {
		t.Fatalf("create: %d %v", r.status, r.body)
	}
	freshID := int(r.body["id"].(float64))

	if r = call(t, "PUT", "/api/products/999", map[string]any{"sku": "X", "name": "X", "price": 1}); r.status != 404 {
		t.Fatalf("PUT missing: %d", r.status)
	}
	if r = call(t, "DELETE", "/api/products/1", nil); r.status != 409 || errObj(t, r)["code"] != "PRODUCT_HAS_HISTORY" {
		t.Fatalf("DELETE with history: %d %v", r.status, r.body)
	}
	if r = call(t, "DELETE", fmt.Sprintf("/api/products/%d", freshID), nil); r.status != 204 {
		t.Fatalf("DELETE fresh: %d %v", r.status, r.body)
	}
	if r = call(t, "POST", "/api/products", "{not json"); r.status != 400 || errObj(t, r)["code"] != "INVALID_JSON" {
		t.Fatalf("bad json: %d %v", r.status, r.body)
	}
}

func TestStockContract(t *testing.T) {
	setup(t)

	r := call(t, "POST", "/api/products/1/stock", map[string]any{"type": "out", "qty": 6, "note": "too many"})
	e := errObj(t, r)
	if r.status != 409 || e["code"] != "INSUFFICIENT_STOCK" || e["available"].(float64) != 5 {
		t.Fatalf("overdraw: %d %v", r.status, r.body)
	}
	r = call(t, "POST", "/api/products/1/stock", map[string]any{"type": "out", "qty": 5})
	if r.status != 201 || r.body["product"].(map[string]any)["stock"].(float64) != 0 {
		t.Fatalf("take all: %d %v", r.status, r.body)
	}
	// available: 0 must still be present in the envelope.
	r = call(t, "POST", "/api/products/1/stock", map[string]any{"type": "out", "qty": 1})
	if v, ok := errObj(t, r)["available"].(float64); !ok || v != 0 {
		t.Fatalf("available=0 missing: %v", r.body)
	}
	r = call(t, "GET", "/api/products/1/movements", nil)
	if r.status != 200 || len(r.body["data"].([]any)) != 2 {
		t.Fatalf("movements: %d %v", r.status, r.body)
	}
	if r = call(t, "POST", "/api/products/1/stock", map[string]any{"type": "in", "qty": 0}); r.status != 400 {
		t.Fatalf("qty 0: %d", r.status)
	}
	if r = call(t, "GET", "/api/products/77/movements", nil); r.status != 404 {
		t.Fatalf("movements of missing product: %d", r.status)
	}
}

func TestOrdersContract(t *testing.T) {
	setup(t)

	// Client-supplied prices/totals are ignored: the server uses the products table.
	r := call(t, "POST", "/api/orders", map[string]any{
		"customer": "Toko A", "total": 1,
		"items": []any{map[string]any{"sku": "A", "qty": 2, "unit_price": 1}, map[string]any{"sku": "B", "qty": 1}},
	})
	if r.status != 201 || r.body["total"].(float64) != 22500 || r.body["status"] != "CREATED" {
		t.Fatalf("create: %d %v", r.status, r.body)
	}
	items := r.body["items"].([]any)
	if items[0].(map[string]any)["unit_price"].(float64) != 10000 {
		t.Fatalf("unit price must come from DB: %v", items)
	}
	id := int(r.body["id"].(float64))

	r = call(t, "POST", "/api/orders", map[string]any{"customer": "Toko B", "items": []any{
		map[string]any{"sku": "A", "qty": 1}, map[string]any{"sku": "B", "qty": 9},
	}})
	e := errObj(t, r)
	if r.status != 409 || e["code"] != "INSUFFICIENT_STOCK" || e["sku"] != "B" || e["available"].(float64) != 4 {
		t.Fatalf("insufficient: %d %v", r.status, r.body)
	}

	r = call(t, "POST", "/api/orders", map[string]any{"customer": "", "items": []any{
		map[string]any{"sku": "ZZZ", "qty": 1}, map[string]any{"sku": "A", "qty": 0},
	}})
	if r.status != 400 || errObj(t, r)["code"] != "VALIDATION_ERROR" || len(errObj(t, r)["details"].([]any)) != 2 {
		t.Fatalf("validation: %d %v", r.status, r.body)
	}

	if r = call(t, "GET", fmt.Sprintf("/api/orders/%d", id), nil); r.status != 200 || len(r.body["items"].([]any)) != 2 {
		t.Fatalf("get: %d %v", r.status, r.body)
	}
	if r = call(t, "POST", fmt.Sprintf("/api/orders/%d/cancel", id), nil); r.status != 200 || r.body["status"] != "CANCELLED" {
		t.Fatalf("cancel: %d %v", r.status, r.body)
	}
	if r = call(t, "POST", fmt.Sprintf("/api/orders/%d/cancel", id), nil); r.status != 409 || errObj(t, r)["code"] != "ORDER_ALREADY_CANCELLED" {
		t.Fatalf("second cancel: %d %v", r.status, r.body)
	}
	if r = call(t, "GET", "/api/orders/424242", nil); r.status != 404 {
		t.Fatalf("missing order: %d", r.status)
	}

	r = call(t, "GET", "/api/summary", nil)
	if r.status != 200 || r.body["total_stock_value"].(float64) != 5*10000+5*2500 {
		t.Fatalf("summary after cancel: %v", r.body)
	}
}

func TestIdempotencyHeader(t *testing.T) {
	setup(t)
	body := map[string]any{"customer": "X", "items": []any{map[string]any{"sku": "A", "qty": 1}}}
	a := call(t, "POST", "/api/orders", body, "Idempotency-Key", "abc")
	b := call(t, "POST", "/api/orders", body, "Idempotency-Key", "abc")
	if a.status != 201 || b.status != 201 || a.body["id"] != b.body["id"] || b.header.Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay: %v / %v", a.body, b.body)
	}
	body["items"] = []any{map[string]any{"sku": "A", "qty": 2}}
	if r := call(t, "POST", "/api/orders", body, "Idempotency-Key", "abc"); r.status != 422 {
		t.Fatalf("key reuse with different body: %d", r.status)
	}
}

func TestUnknownRouteIsJSON(t *testing.T) {
	r := call(t, "GET", "/api/nope", nil)
	if r.status != 404 || errObj(t, r)["code"] != "NOT_FOUND" {
		t.Fatalf("%d %v", r.status, r.body)
	}
}
