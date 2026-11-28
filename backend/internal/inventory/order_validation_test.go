package inventory

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateOrder(t *testing.T) {
	item := func(sku string, qty string) OrderItemRequest {
		return OrderItemRequest{SKU: sku, Qty: json.Number(qty)}
	}
	cases := []struct {
		name string
		req  OrderRequest
		want []string // substrings expected in the details, in order; nil = valid
	}{
		{"valid", OrderRequest{Customer: "Toko A", Items: []OrderItemRequest{item("abc-1", "2")}}, nil},
		{"empty items", OrderRequest{Customer: "Toko A"}, []string{"items: must contain at least one item"}},
		{"missing customer", OrderRequest{Items: []OrderItemRequest{item("A", "1")}}, []string{"customer: is required"}},
		{"zero qty", OrderRequest{Customer: "X", Items: []OrderItemRequest{item("A", "0")}}, []string{"items[0].qty: must be greater than 0"}},
		{"negative qty", OrderRequest{Customer: "X", Items: []OrderItemRequest{item("A", "-3")}}, []string{"items[0].qty: must be greater than 0"}},
		{"fractional qty", OrderRequest{Customer: "X", Items: []OrderItemRequest{item("A", "1.5")}}, []string{"items[0].qty: must be an integer"}},
		{"missing qty", OrderRequest{Customer: "X", Items: []OrderItemRequest{{SKU: "A"}}}, []string{"items[0].qty: is required"}},
		{"missing sku", OrderRequest{Customer: "X", Items: []OrderItemRequest{item(" ", "1")}}, []string{"items[0].sku: is required"}},
		{"duplicate sku (case-insensitive)", OrderRequest{Customer: "X", Items: []OrderItemRequest{item("a-1", "1"), item("A-1", "2")}},
			[]string{"items[1].sku: duplicate sku A-1 (already in items[0])"}},
		{"collects every error", OrderRequest{Items: []OrderItemRequest{item("A", "0"), item("A", "x")}},
			[]string{"customer", "items[0].qty", "items[1].sku: duplicate", "items[1].qty: must be an integer"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v, err := ValidateOrder(tc.req)
			got := fields(err)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("expected valid, got %v", got)
				}
				if v.Items[0].SKU != "ABC-1" {
					t.Fatalf("sku not normalised: %q", v.Items[0].SKU)
				}
				return
			}
			if err == nil || err.Kind != KindValidation {
				t.Fatalf("expected validation error, got %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("want %d errors %v, got %v", len(tc.want), tc.want, got)
			}
			for i, w := range tc.want {
				if !strings.Contains(got[i], w) {
					t.Errorf("error %d: want %q in %q", i, w, got[i])
				}
			}
		})
	}
}

func TestFingerprintIgnoresItemOrder(t *testing.T) {
	a, _ := ValidateOrder(OrderRequest{Customer: "X", Items: []OrderItemRequest{{SKU: "A", Qty: "1"}, {SKU: "B", Qty: "2"}}})
	b, _ := ValidateOrder(OrderRequest{Customer: "X", Items: []OrderItemRequest{{SKU: "b", Qty: "2"}, {SKU: "a", Qty: "1"}}})
	c, _ := ValidateOrder(OrderRequest{Customer: "X", Items: []OrderItemRequest{{SKU: "A", Qty: "1"}, {SKU: "B", Qty: "3"}}})
	if a.fingerprint() != b.fingerprint() {
		t.Fatal("same order in different item order should have same fingerprint")
	}
	if a.fingerprint() == c.fingerprint() {
		t.Fatal("different qty must change fingerprint")
	}
}
