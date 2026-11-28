package inventory

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

const (
	maxSKULen      = 64
	maxNameLen     = 200
	maxNoteLen     = 500
	maxCustomerLen = 200
	maxOrderItems  = 100
	maxQty         = 1_000_000
)

var skuPattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]*$`)

// NormalizeSKU trims and upper-cases a SKU so "brs-001" and "BRS-001" are one product.
func NormalizeSKU(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

// parseInt validates a JSON number as an integer in [min, max].
func parseInt(n json.Number, field string, min, max int64) (int64, *FieldError) {
	raw := strings.TrimSpace(n.String())
	if raw == "" {
		return 0, &FieldError{field, "is required"}
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		// Accept 5.0 but reject 5.5.
		f, ferr := strconv.ParseFloat(raw, 64)
		if ferr != nil || f != math.Trunc(f) || math.IsInf(f, 0) {
			return 0, &FieldError{field, "must be an integer"}
		}
		if f < float64(math.MinInt64) || f > float64(math.MaxInt64) {
			return 0, &FieldError{field, fmt.Sprintf("must be between %d and %d", min, max)}
		}
		v = int64(f)
	}
	if v < min || v > max {
		if min == 1 && v < 1 {
			return 0, &FieldError{field, "must be greater than 0"}
		}
		if min == 0 && v < 0 {
			return 0, &FieldError{field, "must be 0 or greater"}
		}
		return 0, &FieldError{field, fmt.Sprintf("must be at most %d", max)}
	}
	return v, nil
}

type validProduct struct {
	SKU      string
	Name     string
	Price    int
	IsActive bool
}

func ValidateProduct(req ProductRequest) (validProduct, *Error) {
	var errs []FieldError
	out := validProduct{SKU: NormalizeSKU(req.SKU), Name: strings.TrimSpace(req.Name), IsActive: true}
	if req.IsActive != nil {
		out.IsActive = *req.IsActive
	}

	switch {
	case out.SKU == "":
		errs = append(errs, FieldError{"sku", "is required"})
	case len(out.SKU) > maxSKULen:
		errs = append(errs, FieldError{"sku", fmt.Sprintf("must be at most %d characters", maxSKULen)})
	case !skuPattern.MatchString(out.SKU):
		errs = append(errs, FieldError{"sku", "may only contain letters, digits, '.', '_' and '-'"})
	}

	switch {
	case out.Name == "":
		errs = append(errs, FieldError{"name", "is required"})
	case len(out.Name) > maxNameLen:
		errs = append(errs, FieldError{"name", fmt.Sprintf("must be at most %d characters", maxNameLen)})
	}

	if p, fe := parseInt(req.Price, "price", 0, math.MaxInt32); fe != nil {
		errs = append(errs, *fe)
	} else {
		out.Price = int(p)
	}

	if len(errs) > 0 {
		return validProduct{}, validationError(errs)
	}
	return out, nil
}

type validStock struct {
	Type string
	Qty  int
	Note *string
}

func ValidateStock(req StockRequest) (validStock, *Error) {
	var errs []FieldError
	out := validStock{Type: strings.ToLower(strings.TrimSpace(req.Type))}
	if out.Type != "in" && out.Type != "out" {
		errs = append(errs, FieldError{"type", `must be "in" or "out"`})
	}
	if q, fe := parseInt(req.Qty, "qty", 1, maxQty); fe != nil {
		errs = append(errs, *fe)
	} else {
		out.Qty = int(q)
	}
	if note := strings.TrimSpace(req.Note); note != "" {
		if len(note) > maxNoteLen {
			errs = append(errs, FieldError{"note", fmt.Sprintf("must be at most %d characters", maxNoteLen)})
		}
		out.Note = &note
	}
	if len(errs) > 0 {
		return validStock{}, validationError(errs)
	}
	return out, nil
}
