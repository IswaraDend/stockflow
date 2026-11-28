package inventory_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"stockflow/backend/internal/inventory"
)

// run fires n goroutines that start at the same moment and waits for them.
func run(n int, fn func(i int)) {
	var start, done sync.WaitGroup
	start.Add(1)
	done.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer done.Done()
			start.Wait()
			fn(i)
		}(i)
	}
	start.Done()
	done.Wait()
}

func TestConcurrentOrders_NeverOversell(t *testing.T) {
	ctx := reset(t)
	mkProduct(t, "HOT", 1000, 10)

	var ok, insufficient, other atomic.Int32
	run(60, func(i int) {
		_, _, err := svc.CreateOrder(ctx, order(fmt.Sprintf("buyer-%d", i), "HOT", 1), "")
		switch e, isDomain := inventory.AsError(err); {
		case err == nil:
			ok.Add(1)
		case isDomain && e.Code == inventory.CodeInsufficientStock:
			insufficient.Add(1)
		default:
			other.Add(1)
			t.Errorf("unexpected error: %v", err)
		}
	})

	if ok.Load() != 10 || insufficient.Load() != 50 || other.Load() != 0 {
		t.Fatalf("ok=%d insufficient=%d other=%d, want 10/50/0", ok.Load(), insufficient.Load(), other.Load())
	}
	if s := stockOf(t, "HOT"); s != 0 {
		t.Fatalf("final stock %d, want 0", s)
	}
	if n := count(t, "SELECT count(*) FROM sales_orders"); n != 10 {
		t.Fatalf("%d orders persisted, want 10", n)
	}
	if n := count(t, "SELECT count(*) FROM stock_movements WHERE type = 'out'"); n != 10 {
		t.Fatalf("%d out movements, want 10", n)
	}
}

func TestConcurrentMixedQuantities_StockMatchesLedger(t *testing.T) {
	ctx := reset(t)
	mkProduct(t, "HOT", 1000, 37)

	run(40, func(i int) {
		_, _, _ = svc.CreateOrder(ctx, order("x", "HOT", 1+i%4), "")
	})
	stock := stockOf(t, "HOT")
	if stock < 0 {
		t.Fatalf("stock went negative: %d", stock)
	}
	sold := count(t, "SELECT COALESCE(sum(qty), 0) FROM sales_order_items")
	if stock+sold != 37 {
		t.Fatalf("stock %d + sold %d != 37 opening", stock, sold)
	}
	ledger := count(t, `SELECT sum(CASE WHEN type = 'in' THEN qty ELSE -qty END) FROM stock_movements`)
	if ledger != stock {
		t.Fatalf("movement ledger %d disagrees with stock %d", ledger, stock)
	}
}

// Orders listing the same SKUs in opposite order would deadlock if rows were
// locked in request order. Locks are taken in SKU order, so all must succeed.
func TestConcurrentMultiItemOrders_NoDeadlock(t *testing.T) {
	ctx := reset(t)
	mkProduct(t, "A", 100, 1000)
	mkProduct(t, "B", 100, 1000)
	mkProduct(t, "C", 100, 1000)

	var failures atomic.Int32
	run(60, func(i int) {
		var req inventory.OrderRequest
		if i%2 == 0 {
			req = order("x", "A", 1, "B", 1, "C", 1)
		} else {
			req = order("x", "C", 1, "B", 1, "A", 1)
		}
		if _, _, err := svc.CreateOrder(ctx, req, ""); err != nil {
			failures.Add(1)
			t.Errorf("order %d failed: %v", i, err)
		}
	})
	if failures.Load() != 0 {
		t.FailNow()
	}
	for _, sku := range []string{"A", "B", "C"} {
		if s := stockOf(t, sku); s != 940 {
			t.Fatalf("%s stock %d, want 940", sku, s)
		}
	}
}

func TestConcurrentStockOut_NeverNegative(t *testing.T) {
	ctx := reset(t)
	p := mkProduct(t, "A", 100, 5)

	var ok atomic.Int32
	run(30, func(int) {
		if _, _, err := svc.AdjustStock(ctx, p.ID, inventory.StockRequest{Type: "out", Qty: "1"}); err == nil {
			ok.Add(1)
		}
	})
	if ok.Load() != 5 || stockOf(t, "A") != 0 {
		t.Fatalf("ok=%d stock=%d, want 5 and 0", ok.Load(), stockOf(t, "A"))
	}
	if n := count(t, "SELECT count(*) FROM stock_movements WHERE type = 'out'"); n != 5 {
		t.Fatalf("%d out movements, want 5", n)
	}
}

// Orders and manual adjustments racing on the same row.
func TestConcurrentOrdersAndAdjustments(t *testing.T) {
	ctx := reset(t)
	p := mkProduct(t, "A", 100, 20)

	run(80, func(i int) {
		switch i % 3 {
		case 0:
			_, _, _ = svc.CreateOrder(ctx, order("x", "A", 2), "")
		case 1:
			_, _, _ = svc.AdjustStock(ctx, p.ID, inventory.StockRequest{Type: "out", Qty: "3"})
		default:
			_, _, _ = svc.AdjustStock(ctx, p.ID, inventory.StockRequest{Type: "in", Qty: "1"})
		}
	})
	stock := stockOf(t, "A")
	ledger := count(t, `SELECT sum(CASE WHEN type = 'in' THEN qty ELSE -qty END) FROM stock_movements WHERE product_id = $1`, p.ID)
	if stock < 0 || stock != ledger {
		t.Fatalf("stock %d, ledger %d", stock, ledger)
	}
}

func TestConcurrentCancel_RestoresOnce(t *testing.T) {
	ctx := reset(t)
	mkProduct(t, "A", 100, 10)
	o, _, err := svc.CreateOrder(ctx, order("x", "A", 4), "")
	if err != nil {
		t.Fatal(err)
	}

	var ok, already atomic.Int32
	run(20, func(int) {
		_, err := svc.CancelOrder(ctx, o.ID)
		if err == nil {
			ok.Add(1)
		} else if e, _ := inventory.AsError(err); e != nil && e.Code == inventory.CodeAlreadyCancelled {
			already.Add(1)
		}
	})
	if ok.Load() != 1 || already.Load() != 19 {
		t.Fatalf("ok=%d already=%d, want 1/19", ok.Load(), already.Load())
	}
	if s := stockOf(t, "A"); s != 10 {
		t.Fatalf("stock %d after cancel, want 10 (restored exactly once)", s)
	}
}

func TestConcurrentIdempotentRetries_CreateOneOrder(t *testing.T) {
	ctx := reset(t)
	mkProduct(t, "A", 100, 10)

	ids := make([]int, 15)
	run(len(ids), func(i int) {
		o, _, err := svc.CreateOrder(context.Background(), order("x", "A", 2), "retry-key")
		if err != nil {
			t.Errorf("retry %d: %v", i, err)
			return
		}
		ids[i] = o.ID
	})
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("retries returned different orders: %v", ids)
		}
	}
	if n := count(t, "SELECT count(*) FROM sales_orders"); n != 1 {
		t.Fatalf("%d orders created, want 1", n)
	}
	if s := stockOf(t, "A"); s != 8 {
		t.Fatalf("stock %d, want 8", s)
	}
	_ = ctx
}
