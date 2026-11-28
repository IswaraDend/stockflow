package inventory

import (
	"encoding/json"
	"time"
)

// LowStockThreshold: a product with stock <= this value counts as "low stock".
const LowStockThreshold = 10

type Product struct {
	ID             int        `json:"id"`
	SKU            string     `json:"sku"`
	Name           string     `json:"name"`
	Price          int        `json:"price"`
	Stock          int        `json:"stock"`
	IsActive       bool       `json:"is_active"`
	CreatedAt      time.Time  `json:"created_at"`
	LastMovementAt *time.Time `json:"last_movement_at"`
}

type ProductPage struct {
	Data  []Product `json:"data"`
	Page  int       `json:"page"`
	Limit int       `json:"limit"`
	Total int       `json:"total"`
}

type Movement struct {
	ID        int       `json:"id"`
	ProductID int       `json:"product_id"`
	Type      string    `json:"type"`
	Qty       int       `json:"qty"`
	Note      *string   `json:"note"`
	OrderID   *int      `json:"order_id"`
	CreatedAt time.Time `json:"created_at"`
}

type OrderItem struct {
	ID          int    `json:"id"`
	SKU         string `json:"sku"`
	ProductName string `json:"product_name"`
	Qty         int    `json:"qty"`
	UnitPrice   int    `json:"unit_price"`
	Subtotal    int64  `json:"subtotal"`
}

type Order struct {
	ID          int         `json:"id"`
	Customer    string      `json:"customer"`
	Status      string      `json:"status"`
	Total       int64       `json:"total"`
	CreatedAt   time.Time   `json:"created_at"`
	CancelledAt *time.Time  `json:"cancelled_at"`
	Items       []OrderItem `json:"items"`
}

type OrderSummary struct {
	ID          int        `json:"id"`
	Customer    string     `json:"customer"`
	Status      string     `json:"status"`
	Total       int64      `json:"total"`
	ItemCount   int        `json:"item_count"`
	CreatedAt   time.Time  `json:"created_at"`
	CancelledAt *time.Time `json:"cancelled_at"`
}

type OrderPage struct {
	Data  []OrderSummary `json:"data"`
	Page  int            `json:"page"`
	Limit int            `json:"limit"`
	Total int            `json:"total"`
}

type Summary struct {
	TotalProducts   int   `json:"total_products"`
	ActiveProducts  int   `json:"active_products"`
	TotalStockValue int64 `json:"total_stock_value"`
	LowStockCount   int   `json:"low_stock_count"`
}

type DailySales struct {
	Date           string `json:"date"`
	Timezone       string `json:"timezone"`
	OrderCount     int    `json:"order_count"`
	CancelledCount int    `json:"cancelled_count"`
	ItemsSold      int64  `json:"items_sold"`
	Revenue        int64  `json:"revenue"`
}

// ---- Request DTOs -------------------------------------------------------
// Numeric fields are json.Number so "1.5", "-3" or "abc" produce precise
// field-level validation messages instead of a generic decode error.

type ProductRequest struct {
	SKU      string      `json:"sku"`
	Name     string      `json:"name"`
	Price    json.Number `json:"price"`
	IsActive *bool       `json:"is_active"`
}

type StockRequest struct {
	Type string      `json:"type"`
	Qty  json.Number `json:"qty"`
	Note string      `json:"note"`
}

type OrderItemRequest struct {
	SKU string      `json:"sku"`
	Qty json.Number `json:"qty"`
}

type OrderRequest struct {
	Customer string             `json:"customer"`
	Items    []OrderItemRequest `json:"items"`
}

type ListProductsParams struct {
	Search string
	Filter string // all | active | inactive | low_stock
	Page   int
	Limit  int
}
