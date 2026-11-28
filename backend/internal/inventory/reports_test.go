package inventory_test

import (
	"testing"

	"stockflow/backend/internal/inventory"
)

func TestSummary(t *testing.T) {
	ctx := reset(t)
	mkProduct(t, "A", 1000, 20)
	mkProduct(t, "B", 250, 4)
	s, err := svc.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := inventory.Summary{TotalProducts: 2, ActiveProducts: 2, TotalStockValue: 21000, LowStockCount: 1}
	if s != want {
		t.Fatalf("summary = %+v, want %+v", s, want)
	}
}
