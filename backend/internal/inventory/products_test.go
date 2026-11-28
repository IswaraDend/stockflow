package inventory_test

import (
	"testing"

	"stockflow/backend/internal/inventory"
)

func TestAdjustStock_HappyPathWritesMovementAndUpdatesStock(t *testing.T) {
	ctx := reset(t)
	p := mkProduct(t, "A-1", 1000, 0)

	got, mv, err := svc.AdjustStock(ctx, p.ID, inventory.StockRequest{Type: "in", Qty: "12", Note: "PO-77"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Stock != 12 || stockOf(t, "A-1") != 12 {
		t.Fatalf("stock = %d, want 12", got.Stock)
	}
	if mv.Type != "in" || mv.Qty != 12 || mv.Note == nil || *mv.Note != "PO-77" || mv.ProductID != p.ID {
		t.Fatalf("unexpected movement %+v", mv)
	}
	if got.LastMovementAt == nil || !got.LastMovementAt.Equal(mv.CreatedAt) {
		t.Fatalf("last_movement_at %v should equal movement time %v", got.LastMovementAt, mv.CreatedAt)
	}

	got, _, err = svc.AdjustStock(ctx, p.ID, inventory.StockRequest{Type: "out", Qty: "12"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Stock != 0 {
		t.Fatalf("stock = %d, want 0 (exactly all stock may be taken)", got.Stock)
	}
	ms, err := svc.ListMovements(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 2 || ms[0].Type != "out" || ms[1].Type != "in" {
		t.Fatalf("movements should be newest first: %+v", ms)
	}
}

func TestAdjustStock_InsufficientRejectedWithNothingWritten(t *testing.T) {
	ctx := reset(t)
	p := mkProduct(t, "A-1", 1000, 5)
	before := count(t, "SELECT count(*) FROM stock_movements")

	_, _, err := svc.AdjustStock(ctx, p.ID, inventory.StockRequest{Type: "out", Qty: "6"})
	e := wantErr(t, err, inventory.KindInsufficientStock, inventory.CodeInsufficientStock)
	if e.Available == nil || *e.Available != 5 {
		t.Fatalf("available = %v, want 5", e.Available)
	}
	if stockOf(t, "A-1") != 5 {
		t.Fatal("stock changed on rejected adjustment")
	}
	if count(t, "SELECT count(*) FROM stock_movements") != before {
		t.Fatal("movement written on rejected adjustment")
	}
}

func TestAdjustStock_UnknownProduct(t *testing.T) {
	ctx := reset(t)
	_, _, err := svc.AdjustStock(ctx, 999, inventory.StockRequest{Type: "in", Qty: "1"})
	wantErr(t, err, inventory.KindNotFound, inventory.CodeNotFound)
}

func TestProductCRUDRules(t *testing.T) {
	ctx := reset(t)
	fresh := mkProduct(t, "FRESH", 100, 0)
	used := mkProduct(t, "USED", 100, 3)

	_, err := svc.CreateProduct(ctx, inventory.ProductRequest{SKU: "fresh", Name: "dup", Price: "1"})
	wantErr(t, err, inventory.KindConflict, inventory.CodeSKUTaken)

	_, err = svc.UpdateProduct(ctx, 9999, inventory.ProductRequest{SKU: "X", Name: "X", Price: "1"})
	wantErr(t, err, inventory.KindNotFound, inventory.CodeNotFound)

	_, err = svc.UpdateProduct(ctx, used.ID, inventory.ProductRequest{SKU: "RENAMED", Name: "x", Price: "1"})
	wantErr(t, err, inventory.KindConflict, inventory.CodeProductHasHistory)

	upd, err := svc.UpdateProduct(ctx, fresh.ID, inventory.ProductRequest{SKU: "FRESH-2", Name: "New name", Price: "250"})
	if err != nil || upd.SKU != "FRESH-2" || upd.Price != 250 {
		t.Fatalf("update failed: %+v %v", upd, err)
	}

	err = svc.DeleteProduct(ctx, used.ID)
	wantErr(t, err, inventory.KindConflict, inventory.CodeProductHasHistory)
	if count(t, "SELECT count(*) FROM stock_movements WHERE product_id = $1", used.ID) != 1 {
		t.Fatal("history must never be deleted")
	}
	if err := svc.DeleteProduct(ctx, fresh.ID); err != nil {
		t.Fatal(err)
	}
	err = svc.DeleteProduct(ctx, fresh.ID)
	wantErr(t, err, inventory.KindNotFound, inventory.CodeNotFound)
}

func TestListProductsSearchFilterPaging(t *testing.T) {
	ctx := reset(t)
	mkProduct(t, "KOPI-1", 100, 50)
	mkProduct(t, "TEH-1", 100, 3)
	p := mkProduct(t, "GULA-1", 100, 20)
	if _, err := svc.UpdateProduct(ctx, p.ID, inventory.ProductRequest{SKU: "GULA-1", Name: "Gula 100%", Price: "100", IsActive: new(bool)}); err != nil {
		t.Fatal(err)
	}

	page, err := svc.ListProducts(ctx, inventory.ListProductsParams{Search: "kopi"})
	if err != nil || page.Total != 1 || page.Data[0].SKU != "KOPI-1" {
		t.Fatalf("case-insensitive sku search: %+v %v", page, err)
	}
	page, _ = svc.ListProducts(ctx, inventory.ListProductsParams{Search: "product teh"})
	if page.Total != 1 {
		t.Fatalf("name search: total=%d", page.Total)
	}
	page, _ = svc.ListProducts(ctx, inventory.ListProductsParams{Search: "%"})
	if page.Total != 1 || page.Data[0].SKU != "GULA-1" {
		t.Fatalf("%% must be matched literally: %+v", page)
	}
	page, _ = svc.ListProducts(ctx, inventory.ListProductsParams{Filter: "low_stock"})
	if page.Total != 1 || page.Data[0].SKU != "TEH-1" {
		t.Fatalf("low stock filter: %+v", page)
	}
	page, _ = svc.ListProducts(ctx, inventory.ListProductsParams{Filter: "inactive"})
	if page.Total != 1 {
		t.Fatalf("inactive filter: %+v", page)
	}
	page, _ = svc.ListProducts(ctx, inventory.ListProductsParams{Page: 2, Limit: 2})
	if page.Total != 3 || len(page.Data) != 1 || page.Page != 2 || page.Limit != 2 {
		t.Fatalf("paging: %+v", page)
	}
	_, err = svc.ListProducts(ctx, inventory.ListProductsParams{Filter: "bogus"})
	wantErr(t, err, inventory.KindValidation, inventory.CodeValidation)
}
