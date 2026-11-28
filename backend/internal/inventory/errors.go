package inventory

import (
	"errors"
	"fmt"
)

// Kind classifies a domain error; the HTTP layer maps it to a status code.
type Kind int

const (
	KindValidation        Kind = iota + 1 // 400
	KindNotFound                          // 404
	KindConflict                          // 409
	KindInsufficientStock                 // 409
	KindUnprocessable                     // 422
)

// Error codes that are part of the API contract.
const (
	CodeValidation        = "VALIDATION_ERROR"
	CodeNotFound          = "NOT_FOUND"
	CodeInsufficientStock = "INSUFFICIENT_STOCK"
	CodeProductHasHistory = "PRODUCT_HAS_HISTORY"
	CodeSKUTaken          = "SKU_TAKEN"
	CodeAlreadyCancelled  = "ORDER_ALREADY_CANCELLED"
	CodeIdempotencyReuse  = "IDEMPOTENCY_KEY_REUSED"
)

// FieldError points at one invalid input field, e.g. "items[1].qty".
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Error is the single domain error type. Everything a client needs to render
// the failure travels in it; the HTTP layer only picks the status code.
type Error struct {
	Kind      Kind
	Code      string
	Message   string
	Details   []FieldError
	SKU       string
	Available *int
}

func (e *Error) Error() string {
	if e.SKU != "" {
		return fmt.Sprintf("%s: %s (sku=%s)", e.Code, e.Message, e.SKU)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// AsError unwraps err into *Error when possible.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

func validationError(details []FieldError) *Error {
	msg := "request is invalid"
	if len(details) > 0 {
		msg = details[0].Field + ": " + details[0].Message
		if len(details) > 1 {
			msg += fmt.Sprintf(" (and %d more)", len(details)-1)
		}
	}
	return &Error{Kind: KindValidation, Code: CodeValidation, Message: msg, Details: details}
}

func notFound(what string) *Error {
	return &Error{Kind: KindNotFound, Code: CodeNotFound, Message: what + " not found"}
}

func insufficientStock(sku string, available int) *Error {
	a := available
	return &Error{
		Kind:      KindInsufficientStock,
		Code:      CodeInsufficientStock,
		Message:   fmt.Sprintf("insufficient stock for %s: %d available", sku, available),
		SKU:       sku,
		Available: &a,
	}
}

func conflict(code, msg string) *Error {
	return &Error{Kind: KindConflict, Code: code, Message: msg}
}
