package inventory

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Service holds all inventory/sales business logic. Every multi-statement
// mutation runs in a single transaction; stock is only ever changed by a
// guarded UPDATE (never SELECT-then-UPDATE).
type Service struct {
	db *pgxpool.Pool
}

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

const productColumns = `id, sku, name, price, stock, is_active, created_at, last_movement_at`

func scanProduct(row pgx.Row) (Product, error) {
	var p Product
	err := row.Scan(&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt, &p.LastMovementAt)
	return p, err
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func (s *Service) ListProducts(ctx context.Context, p ListProductsParams) (ProductPage, error) {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.Limit < 1 {
		p.Limit = 20
	}
	if p.Limit > 100 {
		p.Limit = 100
	}

	var where []string
	var args []any
	if q := strings.TrimSpace(p.Search); q != "" {
		args = append(args, "%"+escapeLike(q)+"%")
		where = append(where, fmt.Sprintf("(sku ILIKE $%d OR name ILIKE $%d)", len(args), len(args)))
	}
	switch p.Filter {
	case "", "all":
	case "active":
		where = append(where, "is_active")
	case "inactive":
		where = append(where, "NOT is_active")
	case "low_stock":
		where = append(where, fmt.Sprintf("stock <= %d", LowStockThreshold))
	default:
		return ProductPage{}, validationError([]FieldError{{"filter", "must be one of all, active, inactive, low_stock"}})
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = "WHERE " + strings.Join(where, " AND ")
	}

	page := ProductPage{Data: []Product{}, Page: p.Page, Limit: p.Limit}
	if err := s.db.QueryRow(ctx, "SELECT count(*) FROM products "+whereSQL, args...).Scan(&page.Total); err != nil {
		return ProductPage{}, err
	}

	args = append(args, p.Limit, (p.Page-1)*p.Limit)
	rows, err := s.db.Query(ctx, fmt.Sprintf(
		"SELECT %s FROM products %s ORDER BY id LIMIT $%d OFFSET $%d",
		productColumns, whereSQL, len(args)-1, len(args)), args...)
	if err != nil {
		return ProductPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		prod, err := scanProduct(rows)
		if err != nil {
			return ProductPage{}, err
		}
		page.Data = append(page.Data, prod)
	}
	return page, rows.Err()
}

func (s *Service) GetProduct(ctx context.Context, id int) (Product, error) {
	p, err := scanProduct(s.db.QueryRow(ctx, "SELECT "+productColumns+" FROM products WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, notFound("product")
	}
	return p, err
}

func skuTaken(sku string) *Error {
	e := conflict(CodeSKUTaken, fmt.Sprintf("sku %s already exists", sku))
	e.Details = []FieldError{{"sku", "already exists"}}
	return e
}

func (s *Service) CreateProduct(ctx context.Context, req ProductRequest) (Product, error) {
	v, verr := ValidateProduct(req)
	if verr != nil {
		return Product{}, verr
	}
	p, err := scanProduct(s.db.QueryRow(ctx,
		`INSERT INTO products (sku, name, price, is_active) VALUES ($1, $2, $3, $4)
		 RETURNING `+productColumns,
		v.SKU, v.Name, v.Price, v.IsActive))
	if isUniqueViolation(err) {
		return Product{}, skuTaken(v.SKU)
	}
	return p, err
}

// hasHistory reports whether a product is referenced by movements or order items.
func hasHistory(ctx context.Context, q pgx.Tx, id int, sku string) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stock_movements WHERE product_id = $1)
	                         OR EXISTS (SELECT 1 FROM sales_order_items WHERE sku = $2)`, id, sku).Scan(&exists)
	return exists, err
}

// UpdateProduct replaces sku/name/price/is_active. Stock is NOT editable here:
// it only changes through movements, so the audit trail stays complete.
func (s *Service) UpdateProduct(ctx context.Context, id int, req ProductRequest) (Product, error) {
	v, verr := ValidateProduct(req)
	if verr != nil {
		return Product{}, verr
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Product{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var currentSKU string
	err = tx.QueryRow(ctx, "SELECT sku FROM products WHERE id = $1 FOR UPDATE", id).Scan(&currentSKU)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, notFound("product")
	}
	if err != nil {
		return Product{}, err
	}
	if v.SKU != currentSKU {
		hist, err := hasHistory(ctx, tx, id, currentSKU)
		if err != nil {
			return Product{}, err
		}
		if hist {
			return Product{}, conflict(CodeProductHasHistory, "sku cannot be changed once the product has stock or order history")
		}
	}

	p, err := scanProduct(tx.QueryRow(ctx,
		`UPDATE products SET sku = $2, name = $3, price = $4, is_active = $5 WHERE id = $1 RETURNING `+productColumns,
		id, v.SKU, v.Name, v.Price, v.IsActive))
	if isUniqueViolation(err) {
		return Product{}, skuTaken(v.SKU)
	}
	if err != nil {
		return Product{}, err
	}
	return p, tx.Commit(ctx)
}

// DeleteProduct hard-deletes a product only if it has no history. History is never deleted.
func (s *Service) DeleteProduct(ctx context.Context, id int) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var sku string
	// FOR UPDATE: a concurrent stock adjustment must lock this row first, so it
	// either completes before us (and we see its movement) or waits and then
	// finds the row gone.
	err = tx.QueryRow(ctx, "SELECT sku FROM products WHERE id = $1 FOR UPDATE", id).Scan(&sku)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound("product")
	}
	if err != nil {
		return err
	}
	hist, err := hasHistory(ctx, tx, id, sku)
	if err != nil {
		return err
	}
	if hist {
		return conflict(CodeProductHasHistory, "product has movement history and cannot be deleted; deactivate it instead")
	}
	if _, err := tx.Exec(ctx, "DELETE FROM products WHERE id = $1", id); err != nil {
		if isFKViolation(err) { // belt and braces: the FKs enforce the same rule
			return conflict(CodeProductHasHistory, "product has movement history and cannot be deleted; deactivate it instead")
		}
		return err
	}
	return tx.Commit(ctx)
}

// AdjustStock applies a manual in/out movement. The overdraw guard lives in
// the UPDATE's WHERE clause, so concurrent adjustments can never drive stock
// negative; the movement row is written in the same transaction.
func (s *Service) AdjustStock(ctx context.Context, id int, req StockRequest) (Product, Movement, error) {
	v, verr := ValidateStock(req)
	if verr != nil {
		return Product{}, Movement{}, verr
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Product{}, Movement{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var q string
	if v.Type == "in" {
		q = `UPDATE products SET stock = stock + $2, last_movement_at = now()
		     WHERE id = $1 RETURNING ` + productColumns
	} else {
		q = `UPDATE products SET stock = stock - $2, last_movement_at = now()
		     WHERE id = $1 AND stock >= $2 RETURNING ` + productColumns
	}
	p, err := scanProduct(tx.QueryRow(ctx, q, id, v.Qty))
	if errors.Is(err, pgx.ErrNoRows) {
		// Either the product does not exist or the guard rejected the overdraw.
		var sku string
		var available int
		err := tx.QueryRow(ctx, "SELECT sku, stock FROM products WHERE id = $1", id).Scan(&sku, &available)
		if errors.Is(err, pgx.ErrNoRows) {
			return Product{}, Movement{}, notFound("product")
		}
		if err != nil {
			return Product{}, Movement{}, err
		}
		return Product{}, Movement{}, insufficientStock(sku, available)
	}
	if err != nil {
		return Product{}, Movement{}, err
	}

	var m Movement
	err = tx.QueryRow(ctx,
		`INSERT INTO stock_movements (product_id, type, qty, note, created_at) VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, product_id, type, qty, note, order_id, created_at`,
		id, v.Type, v.Qty, v.Note, p.LastMovementAt,
	).Scan(&m.ID, &m.ProductID, &m.Type, &m.Qty, &m.Note, &m.OrderID, &m.CreatedAt)
	if err != nil {
		return Product{}, Movement{}, err
	}
	return p, m, tx.Commit(ctx)
}

func (s *Service) ListMovements(ctx context.Context, productID int) ([]Movement, error) {
	if _, err := s.GetProduct(ctx, productID); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx,
		`SELECT id, product_id, type, qty, note, order_id, created_at FROM stock_movements
		 WHERE product_id = $1 ORDER BY created_at DESC, id DESC LIMIT 500`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Movement{}
	for rows.Next() {
		var m Movement
		if err := rows.Scan(&m.ID, &m.ProductID, &m.Type, &m.Qty, &m.Note, &m.OrderID, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
