package inventory

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const maxIdempotencyKeyLen = 255

// CreateOrder implements the order rules:
//  1. validate everything (shape, unknown/inactive SKUs) before any stock write;
//  2. unit prices come from the products table, total is computed here;
//  3. all decrements happen in one transaction — all or nothing;
//  4. the first insufficient item aborts with INSUFFICIENT_STOCK and a rollback;
//  5. each decrement is a guarded UPDATE (stock >= qty), executed in SKU order
//     so two multi-item orders always lock rows in the same order (no deadlocks).
//
// With a non-empty idempotencyKey, a retry of the same request returns the
// originally created order (replayed=true) instead of creating a second one.
func (s *Service) CreateOrder(ctx context.Context, req OrderRequest, idempotencyKey string) (order Order, replayed bool, err error) {
	v, verr := ValidateOrder(req)
	if verr != nil {
		return Order{}, false, verr
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if len(idempotencyKey) > maxIdempotencyKeyLen {
		return Order{}, false, validationError([]FieldError{{"Idempotency-Key", fmt.Sprintf("must be at most %d characters", maxIdempotencyKeyLen)}})
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Order{}, false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if idempotencyKey != "" {
		// If another request holding the same key is in flight, this INSERT
		// blocks on the unique index until that transaction commits or rolls back.
		tag, err := tx.Exec(ctx,
			`INSERT INTO idempotency_keys (key, request_hash) VALUES ($1, $2) ON CONFLICT (key) DO NOTHING`,
			idempotencyKey, v.fingerprint())
		if err != nil {
			return Order{}, false, err
		}
		if tag.RowsAffected() == 0 {
			var hash string
			var orderID *int
			if err := tx.QueryRow(ctx, `SELECT request_hash, order_id FROM idempotency_keys WHERE key = $1`,
				idempotencyKey).Scan(&hash, &orderID); err != nil {
				return Order{}, false, err
			}
			if hash != v.fingerprint() || orderID == nil {
				return Order{}, false, &Error{Kind: KindUnprocessable, Code: CodeIdempotencyReuse,
					Message: "Idempotency-Key was already used with a different request body"}
			}
			_ = tx.Rollback(ctx)
			o, err := s.GetOrder(ctx, *orderID)
			return o, true, err
		}
	}

	// Rule 1 (DB part): every SKU must exist and be active — checked before writing stock.
	skus := make([]string, len(v.Items))
	for i, it := range v.Items {
		skus[i] = it.SKU
	}
	rows, err := tx.Query(ctx, `SELECT sku, is_active FROM products WHERE sku = ANY($1)`, skus)
	if err != nil {
		return Order{}, false, err
	}
	active := map[string]bool{}
	for rows.Next() {
		var sku string
		var isActive bool
		if err := rows.Scan(&sku, &isActive); err != nil {
			rows.Close()
			return Order{}, false, err
		}
		active[sku] = isActive
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Order{}, false, err
	}
	var fieldErrs []FieldError
	for _, it := range v.Items {
		isActive, ok := active[it.SKU]
		field := fmt.Sprintf("items[%d].sku", it.Index)
		switch {
		case !ok:
			fieldErrs = append(fieldErrs, FieldError{field, fmt.Sprintf("unknown sku %s", it.SKU)})
		case !isActive:
			fieldErrs = append(fieldErrs, FieldError{field, fmt.Sprintf("product %s is inactive", it.SKU)})
		}
	}
	if len(fieldErrs) > 0 {
		return Order{}, false, validationError(fieldErrs)
	}

	// Rules 3-5: guarded decrements in deterministic order.
	ordered := append([]validOrderItem(nil), v.Items...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].SKU < ordered[j].SKU })

	type decremented struct {
		productID int
		unitPrice int
	}
	got := make(map[string]decremented, len(ordered))
	var total int64
	for _, it := range ordered {
		var d decremented
		err := tx.QueryRow(ctx,
			`UPDATE products SET stock = stock - $2, last_movement_at = now()
			 WHERE sku = $1 AND stock >= $2 AND is_active
			 RETURNING id, price`, it.SKU, it.Qty).Scan(&d.productID, &d.unitPrice)
		if errors.Is(err, pgx.ErrNoRows) {
			var available int
			var isActive bool
			if err := tx.QueryRow(ctx, `SELECT stock, is_active FROM products WHERE sku = $1`, it.SKU).
				Scan(&available, &isActive); err != nil {
				return Order{}, false, err
			}
			if !isActive { // deactivated between our check and the UPDATE
				return Order{}, false, validationError([]FieldError{{fmt.Sprintf("items[%d].sku", it.Index), fmt.Sprintf("product %s is inactive", it.SKU)}})
			}
			return Order{}, false, insufficientStock(it.SKU, available) // deferred Rollback undoes earlier decrements
		}
		if err != nil {
			return Order{}, false, err
		}
		got[it.SKU] = d
		total += int64(d.unitPrice) * int64(it.Qty)
	}
	if total > math.MaxInt64/2 {
		return Order{}, false, validationError([]FieldError{{"items", "order total is too large"}})
	}

	var orderID int
	var createdAt time.Time
	if err := tx.QueryRow(ctx,
		`INSERT INTO sales_orders (customer, total) VALUES ($1, $2) RETURNING id, created_at`,
		v.Customer, total).Scan(&orderID, &createdAt); err != nil {
		return Order{}, false, err
	}

	batch := &pgx.Batch{}
	note := fmt.Sprintf("Sales order #%d", orderID)
	for _, it := range v.Items { // request order, so item ids follow what the user entered
		d := got[it.SKU]
		batch.Queue(`INSERT INTO sales_order_items (order_id, sku, qty, unit_price) VALUES ($1, $2, $3, $4)`,
			orderID, it.SKU, it.Qty, d.unitPrice)
		batch.Queue(`INSERT INTO stock_movements (product_id, type, qty, note, order_id, created_at)
		             VALUES ($1, 'out', $2, $3, $4, $5)`, d.productID, it.Qty, note, orderID, createdAt)
	}
	if idempotencyKey != "" {
		batch.Queue(`UPDATE idempotency_keys SET order_id = $1 WHERE key = $2`, orderID, idempotencyKey)
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return Order{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, false, err
	}
	o, err := s.GetOrder(ctx, orderID)
	return o, false, err
}

func (s *Service) GetOrder(ctx context.Context, id int) (Order, error) {
	var o Order
	err := s.db.QueryRow(ctx,
		`SELECT id, customer, status, total, created_at, cancelled_at FROM sales_orders WHERE id = $1`, id).
		Scan(&o.ID, &o.Customer, &o.Status, &o.Total, &o.CreatedAt, &o.CancelledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, notFound("order")
	}
	if err != nil {
		return Order{}, err
	}
	rows, err := s.db.Query(ctx,
		`SELECT i.id, i.sku, p.name, i.qty, i.unit_price
		 FROM sales_order_items i JOIN products p ON p.sku = i.sku
		 WHERE i.order_id = $1 ORDER BY i.id`, id)
	if err != nil {
		return Order{}, err
	}
	defer rows.Close()
	o.Items = []OrderItem{}
	for rows.Next() {
		var it OrderItem
		if err := rows.Scan(&it.ID, &it.SKU, &it.ProductName, &it.Qty, &it.UnitPrice); err != nil {
			return Order{}, err
		}
		it.Subtotal = int64(it.Qty) * int64(it.UnitPrice)
		o.Items = append(o.Items, it)
	}
	return o, rows.Err()
}

func (s *Service) ListOrders(ctx context.Context, page, limit int) (OrderPage, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	out := OrderPage{Data: []OrderSummary{}, Page: page, Limit: limit}
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM sales_orders`).Scan(&out.Total); err != nil {
		return OrderPage{}, err
	}
	rows, err := s.db.Query(ctx,
		`SELECT o.id, o.customer, o.status, o.total, o.created_at, o.cancelled_at,
		        (SELECT count(*) FROM sales_order_items i WHERE i.order_id = o.id)
		 FROM sales_orders o ORDER BY o.created_at DESC, o.id DESC LIMIT $1 OFFSET $2`, limit, (page-1)*limit)
	if err != nil {
		return OrderPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var o OrderSummary
		if err := rows.Scan(&o.ID, &o.Customer, &o.Status, &o.Total, &o.CreatedAt, &o.CancelledAt, &o.ItemCount); err != nil {
			return OrderPage{}, err
		}
		out.Data = append(out.Data, o)
	}
	return out, rows.Err()
}

// CancelOrder flips CREATED -> CANCELLED and restores stock, atomically.
// The conditional UPDATE on status makes concurrent cancels safe: the second
// one blocks on the row lock, re-evaluates, matches nothing and gets a 409.
func (s *Service) CancelOrder(ctx context.Context, id int) (Order, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var cancelledAt time.Time
	err = tx.QueryRow(ctx,
		`UPDATE sales_orders SET status = 'CANCELLED', cancelled_at = now()
		 WHERE id = $1 AND status = 'CREATED' RETURNING cancelled_at`, id).Scan(&cancelledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM sales_orders WHERE id = $1`, id).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, notFound("order")
		}
		if err != nil {
			return Order{}, err
		}
		return Order{}, conflict(CodeAlreadyCancelled, fmt.Sprintf("order #%d is already cancelled", id))
	}
	if err != nil {
		return Order{}, err
	}

	rows, err := tx.Query(ctx, `SELECT sku, qty FROM sales_order_items WHERE order_id = $1 ORDER BY sku`, id)
	if err != nil {
		return Order{}, err
	}
	type line struct {
		sku string
		qty int
	}
	var lines []line
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.sku, &l.qty); err != nil {
			rows.Close()
			return Order{}, err
		}
		lines = append(lines, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Order{}, err
	}

	note := fmt.Sprintf("Cancel sales order #%d", id)
	for _, l := range lines { // SKU order, same as CreateOrder
		var productID int
		if err := tx.QueryRow(ctx,
			`UPDATE products SET stock = stock + $2, last_movement_at = now() WHERE sku = $1 RETURNING id`,
			l.sku, l.qty).Scan(&productID); err != nil {
			return Order{}, err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO stock_movements (product_id, type, qty, note, order_id, created_at) VALUES ($1, 'in', $2, $3, $4, $5)`,
			productID, l.qty, note, id, cancelledAt); err != nil {
			return Order{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, err
	}
	return s.GetOrder(ctx, id)
}
