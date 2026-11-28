package inventory

import (
	"encoding/json"
	"testing"
)

func fields(e *Error) []string {
	if e == nil {
		return nil
	}
	out := make([]string, len(e.Details))
	for i, d := range e.Details {
		out[i] = d.Field + ": " + d.Message
	}
	return out
}

func TestValidateProduct(t *testing.T) {
	cases := []struct {
		name  string
		req   ProductRequest
		field string // "" = valid
	}{
		{"valid", ProductRequest{SKU: "sku-1", Name: "Beras", Price: "1000"}, ""},
		{"price zero ok", ProductRequest{SKU: "A", Name: "B", Price: "0"}, ""},
		{"sku required", ProductRequest{Name: "B", Price: "1"}, "sku"},
		{"sku charset", ProductRequest{SKU: "A B", Name: "B", Price: "1"}, "sku"},
		{"name required", ProductRequest{SKU: "A", Name: "  ", Price: "1"}, "name"},
		{"price required", ProductRequest{SKU: "A", Name: "B"}, "price"},
		{"price negative", ProductRequest{SKU: "A", Name: "B", Price: "-1"}, "price"},
		{"price float", ProductRequest{SKU: "A", Name: "B", Price: "10.5"}, "price"},
		{"price overflow", ProductRequest{SKU: "A", Name: "B", Price: "99999999999"}, "price"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidateProduct(tc.req)
			if tc.field == "" {
				if err != nil {
					t.Fatalf("expected valid, got %v", fields(err))
				}
				return
			}
			if err == nil || len(err.Details) != 1 || err.Details[0].Field != tc.field {
				t.Fatalf("expected single error on %q, got %v", tc.field, fields(err))
			}
		})
	}
}

func TestValidateStock(t *testing.T) {
	if _, err := ValidateStock(StockRequest{Type: "in", Qty: "5"}); err != nil {
		t.Fatalf("valid request rejected: %v", fields(err))
	}
	if _, err := ValidateStock(StockRequest{Type: "sideways", Qty: "5"}); err == nil || err.Details[0].Field != "type" {
		t.Fatalf("bad type accepted: %v", fields(err))
	}
	for _, q := range []string{"0", "-1", "2.5", ""} {
		if _, err := ValidateStock(StockRequest{Type: "out", Qty: json.Number(q)}); err == nil || err.Details[0].Field != "qty" {
			t.Fatalf("qty %q accepted: %v", q, fields(err))
		}
	}
}
