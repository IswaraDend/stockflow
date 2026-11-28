package inventory_test

import (
	"testing"

	"stockflow/backend/internal/inventory"
	"stockflow/backend/internal/testdb"
)

func TestCreateOrder_HappyPath(t *testing.T) {
	ctx := reset(t)
	mkProduct(t, "A", 15000, 10)
	mkProduct(t, "B", 2500, 4)

	o, replayed, err := svc.CreateOrder(ctx, order("Toko Maju", "b", 4, "A", 3), "")
	if err != nil {
		t.Fatal(err)
	}
	if replayed || o.Status != "CREATED" || o.Customer != "Toko Maju" {
		t.Fatalf("unexpected order %+v", o)
	}
	if want := int64(3*15000 + 4*2500); o.Total != want {
		t.Fatalf("total = %d, want %d", o.Total, want)
	}
	if len(o.Items) != 2 || o.Items[0].SKU != "B" || o.Items[0].UnitPrice != 2500 || o.Items[1].UnitPrice != 15000 {
		t.Fatalf("items should keep request order with DB prices: %+v", o.Items)
	}
	if stockOf(t, "A") != 7 || stockOf(t, "B") != 0 {
		t.Fatalf("stock A=%d B=%d, want 7 and 0", stockOf(t, "A"), stockOf(t, "B"))
	}
	if n := count(t, "SELECT count(*) FROM stock_movements WHERE order_id = $1 AND type = 'out'", o.ID); n != 2 {
		t.Fatalf("want 2 out movements linked to order, got %d", n)
	}
}

func TestCreateOrder_InsufficientStockChangesNothing(t *testing.T) {
	ctx := reset(t)
	mkProduct(t, "A", 1000, 10) // sorted first: its decrement succeeds before B fails
	mkProduct(t, "B", 1000, 2)
	movementsBefore := count(t, "SELECT count(*) FROM stock_movements")

	_, _, err := svc.CreateOrder(ctx, order("X", "A", 5, "B", 3), "")
	e := wantErr(t, err, inventory.KindInsufficientStock, inventory.CodeInsufficientStock)
	if e.SKU != "B" || e.Available == nil || *e.Available != 2 {
		t.Fatalf("want sku=B available=2, got sku=%s available=%v", e.SKU, e.Available)
	}
	if stockOf(t, "A") != 10 || stockOf(t, "B") != 2 {
		t.Fatalf("stock changed: A=%d B=%d", stockOf(t, "A"), stockOf(t, "B"))
	}
	if count(t, "SELECT count(*) FROM sales_orders") != 0 || count(t, "SELECT count(*) FROM sales_order_items") != 0 {
		t.Fatal("order rows written for rejected order")
	}
	if count(t, "SELECT count(*) FROM stock_movements") != movementsBefore {
		t.Fatal("movements written for rejected order")
	}
}

func TestCreateOrder_ValidationRejectsBeforeWriting(t *testing.T) {
	ctx := reset(t)
	mkProduct(t, "A", 1000, 10)
	inactive := mkProduct(t, "OFF", 1000, 10)
	if _, err := svc.UpdateProduct(ctx, inactive.ID, inventory.ProductRequest{SKU: "OFF", Name: "Off", Price: "1000", IsActive: new(bool)}); err != nil {
		t.Fatal(err)
	}

	cases := map[string]inventory.OrderRequest{
		"unknown sku":   order("X", "A", 1, "NOPE", 1),
		"inactive sku":  order("X", "A", 1, "OFF", 1),
		"zero qty":      order("X", "A", 0),
		"duplicate sku": order("X", "A", 1, "a", 1),
		"empty items":   {Customer: "X"},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := svc.CreateOrder(ctx, req, "")
			e := wantErr(t, err, inventory.KindValidation, inventory.CodeValidation)
			if len(e.Details) == 0 {
				t.Fatal("validation error without details")
			}
			if stockOf(t, "A") != 10 || count(t, "SELECT count(*) FROM sales_orders") != 0 {
				t.Fatal("something was written")
			}
		})
	}
}

func TestCreateOrder_UsesPriceAtOrderTime(t *testing.T) {
	ctx := reset(t)
	p := mkProduct(t, "A", 1000, 10)
	first, _, err := svc.CreateOrder(ctx, order("X", "A", 1), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateProduct(ctx, p.ID, inventory.ProductRequest{SKU: "A", Name: "A", Price: "5000"}); err != nil {
		t.Fatal(err)
	}
	again, err := svc.GetOrder(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Items[0].UnitPrice != 1000 || again.Total != 1000 {
		t.Fatal("historic order must keep its unit price after a price change")
	}
}

func TestCancelOrder_RestoresStockOnce(t *testing.T) {
	ctx := reset(t)
	mkProduct(t, "A", 1000, 10)
	mkProduct(t, "B", 500, 10)
	o, _, err := svc.CreateOrder(ctx, order("X", "A", 4, "B", 6), "")
	if err != nil {
		t.Fatal(err)
	}

	c, err := svc.CancelOrder(ctx, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c.Status != "CANCELLED" || c.CancelledAt == nil {
		t.Fatalf("unexpected order after cancel: %+v", c)
	}
	if stockOf(t, "A") != 10 || stockOf(t, "B") != 10 {
		t.Fatal("stock not restored")
	}
	if n := count(t, "SELECT count(*) FROM stock_movements WHERE order_id = $1 AND type = 'in'", o.ID); n != 2 {
		t.Fatalf("want 2 restoring movements, got %d", n)
	}

	_, err = svc.CancelOrder(ctx, o.ID)
	wantErr(t, err, inventory.KindConflict, inventory.CodeAlreadyCancelled)
	if stockOf(t, "A") != 10 {
		t.Fatal("second cancel restored stock again")
	}

	_, err = svc.CancelOrder(ctx, 9999)
	wantErr(t, err, inventory.KindNotFound, inventory.CodeNotFound)
}

func TestIdempotencyKey(t *testing.T) {
	ctx := reset(t)
	pa := mkProduct(t, "A", 1000, 10)

	a, replayed, err := svc.CreateOrder(ctx, order("X", "A", 2), "key-1")
	if err != nil || replayed {
		t.Fatalf("first call: replayed=%v err=%v", replayed, err)
	}
	b, replayed, err := svc.CreateOrder(ctx, order("X", "A", 2), "key-1")
	if err != nil || !replayed || b.ID != a.ID {
		t.Fatalf("retry should replay order %d, got %d replayed=%v err=%v", a.ID, b.ID, replayed, err)
	}
	if stockOf(t, "A") != 8 || count(t, "SELECT count(*) FROM sales_orders") != 1 {
		t.Fatal("retry double-ordered")
	}
	_, _, err = svc.CreateOrder(ctx, order("X", "A", 3), "key-1")
	wantErr(t, err, inventory.KindUnprocessable, inventory.CodeIdempotencyReuse)

	// A failed attempt does not burn the key: the retry after restocking succeeds.
	_, _, err = svc.CreateOrder(ctx, order("Y", "A", 50), "key-2")
	wantErr(t, err, inventory.KindInsufficientStock, inventory.CodeInsufficientStock)
	if _, _, err := svc.AdjustStock(ctx, pa.ID, inventory.StockRequest{Type: "in", Qty: "100"}); err != nil {
		t.Fatal(err)
	}
	if _, replayed, err := svc.CreateOrder(ctx, order("Y", "A", 50), "key-2"); err != nil || replayed {
		t.Fatalf("retry after failure should create: replayed=%v err=%v", replayed, err)
	}
}

func TestSeedIsConsistent(t *testing.T) {
	ctx := reset(t)
	if err := testdb.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if n := count(t, `SELECT count(*) FROM products p WHERE p.stock <> COALESCE((
		SELECT sum(CASE WHEN type = 'in' THEN qty ELSE -qty END) FROM stock_movements m WHERE m.product_id = p.id), 0)`); n != 0 {
		t.Fatalf("%d seeded products have stock that disagrees with their movements", n)
	}
	if n := count(t, `SELECT count(*) FROM sales_orders o WHERE o.total <> (
		SELECT sum(qty * unit_price) FROM sales_order_items i WHERE i.order_id = o.id)`); n != 0 {
		t.Fatalf("%d seeded orders have a wrong total", n)
	}
	if n := count(t, "SELECT count(*) FROM products"); n < 12 {
		t.Fatalf("want 12+ products, got %d", n)
	}
	// The sequence must continue after the explicit seed ids.
	mkProduct(t, "AFTER-SEED", 1, 5)
	if _, _, err := svc.CreateOrder(ctx, order("X", "AFTER-SEED", 1), ""); err != nil {
		t.Fatal(err)
	}
}
