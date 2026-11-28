package inventory

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

type validOrderItem struct {
	Index int // position in the request, for error messages
	SKU   string
	Qty   int
}

type validOrder struct {
	Customer string
	Items    []validOrderItem
}

// ValidateOrder checks the request shape (rule 1, the parts that need no DB).
// Unknown / inactive SKUs are checked against the DB before any write.
func ValidateOrder(req OrderRequest) (validOrder, *Error) {
	var errs []FieldError
	out := validOrder{Customer: strings.TrimSpace(req.Customer)}

	switch {
	case out.Customer == "":
		errs = append(errs, FieldError{"customer", "is required"})
	case len(out.Customer) > maxCustomerLen:
		errs = append(errs, FieldError{"customer", fmt.Sprintf("must be at most %d characters", maxCustomerLen)})
	}

	switch {
	case len(req.Items) == 0:
		errs = append(errs, FieldError{"items", "must contain at least one item"})
	case len(req.Items) > maxOrderItems:
		errs = append(errs, FieldError{"items", fmt.Sprintf("must contain at most %d items", maxOrderItems)})
	}

	seen := map[string]int{}
	for i, it := range req.Items {
		sku := NormalizeSKU(it.SKU)
		field := fmt.Sprintf("items[%d]", i)
		item := validOrderItem{Index: i, SKU: sku}
		if sku == "" {
			errs = append(errs, FieldError{field + ".sku", "is required"})
		} else if first, dup := seen[sku]; dup {
			errs = append(errs, FieldError{field + ".sku", fmt.Sprintf("duplicate sku %s (already in items[%d])", sku, first)})
		} else {
			seen[sku] = i
		}
		if q, fe := parseInt(it.Qty, field+".qty", 1, maxQty); fe != nil {
			errs = append(errs, *fe)
		} else {
			item.Qty = int(q)
		}
		out.Items = append(out.Items, item)
	}

	if len(errs) > 0 {
		return validOrder{}, validationError(errs)
	}
	return out, nil
}

// fingerprint identifies the semantic content of an order request, so a
// reused Idempotency-Key with a different body can be rejected.
func (o validOrder) fingerprint() string {
	items := make([]string, len(o.Items))
	for i, it := range o.Items {
		items[i] = fmt.Sprintf("%s:%d", it.SKU, it.Qty)
	}
	sort.Strings(items)
	sum := sha256.Sum256([]byte(o.Customer + "|" + strings.Join(items, ",")))
	return hex.EncodeToString(sum[:])
}
