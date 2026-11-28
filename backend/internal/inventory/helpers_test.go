package inventory_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow/backend/internal/inventory"
	"stockflow/backend/internal/testdb"
)

var (
	pool *pgxpool.Pool
	svc  *inventory.Service
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	p, cleanup, err := testdb.Open(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "integration tests need PostgreSQL:", err)
		os.Exit(1)
	}
	pool, svc = p, inventory.NewService(p)
	code := m.Run()
	cleanup()
	os.Exit(code)
}

// ---- helpers --------------------------------------------------------------

func reset(t *testing.T) context.Context {
	t.Helper()
	ctx := context.Background()
	if err := testdb.Reset(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return ctx
}

func mkProduct(t *testing.T, sku string, price, stock int) inventory.Product {
	t.Helper()
	ctx := context.Background()
	p, err := svc.CreateProduct(ctx, inventory.ProductRequest{SKU: sku, Name: "Product " + sku, Price: json.Number(fmt.Sprint(price))})
	if err != nil {
		t.Fatal(err)
	}
	if stock > 0 {
		p, _, err = svc.AdjustStock(ctx, p.ID, inventory.StockRequest{Type: "in", Qty: json.Number(fmt.Sprint(stock)), Note: "opening"})
		if err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func stockOf(t *testing.T, sku string) int {
	t.Helper()
	var s int
	if err := pool.QueryRow(context.Background(), "SELECT stock FROM products WHERE sku = $1", sku).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func order(customer string, items ...any) inventory.OrderRequest {
	req := inventory.OrderRequest{Customer: customer}
	for i := 0; i < len(items); i += 2 {
		req.Items = append(req.Items, inventory.OrderItemRequest{SKU: items[i].(string), Qty: json.Number(fmt.Sprint(items[i+1]))})
	}
	return req
}

func wantErr(t *testing.T, err error, kind inventory.Kind, code string) *inventory.Error {
	t.Helper()
	e, ok := inventory.AsError(err)
	if !ok || e.Kind != kind || e.Code != code {
		t.Fatalf("want %s error, got %v", code, err)
	}
	return e
}
