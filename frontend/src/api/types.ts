// Shared API types — the single source of truth for the backend contract.

export type ProductFilter = 'all' | 'active' | 'inactive' | 'low_stock';
export type MovementType = 'in' | 'out';
export type OrderStatus = 'CREATED' | 'CANCELLED';

export interface Product {
  id: number;
  sku: string;
  name: string;
  /** IDR, integer */
  price: number;
  stock: number;
  is_active: boolean;
  created_at: string;
  last_movement_at: string | null;
}

export interface Page<T> {
  data: T[];
  page: number;
  limit: number;
  total: number;
}

export interface ListProductsParams {
  search?: string;
  filter?: ProductFilter;
  page?: number;
  limit?: number;
}

export interface ProductInput {
  sku: string;
  name: string;
  price: number;
  is_active: boolean;
}

export interface Movement {
  id: number;
  product_id: number;
  type: MovementType;
  qty: number;
  note: string | null;
  order_id: number | null;
  created_at: string;
}

export interface StockAdjustmentInput {
  type: MovementType;
  qty: number;
  note?: string;
}

export interface StockAdjustmentResult {
  product: Product;
  movement: Movement;
}

export interface OrderItem {
  id: number;
  sku: string;
  product_name: string;
  qty: number;
  unit_price: number;
  subtotal: number;
}

export interface Order {
  id: number;
  customer: string;
  status: OrderStatus;
  total: number;
  created_at: string;
  cancelled_at: string | null;
  items: OrderItem[];
}

export interface OrderSummary {
  id: number;
  customer: string;
  status: OrderStatus;
  total: number;
  item_count: number;
  created_at: string;
  cancelled_at: string | null;
}

/** Note: no prices — the server derives unit prices and the total. */
export interface CreateOrderInput {
  customer: string;
  items: { sku: string; qty: number }[];
}

export interface Summary {
  total_products: number;
  active_products: number;
  total_stock_value: number;
  low_stock_count: number;
}

export interface DailySales {
  date: string;
  timezone: string;
  order_count: number;
  cancelled_count: number;
  items_sold: number;
  revenue: number;
}

// ---- Error envelope ---------------------------------------------------------

export interface FieldError {
  field: string;
  message: string;
}

export type ErrorCode =
  | 'VALIDATION_ERROR'
  | 'INVALID_JSON'
  | 'NOT_FOUND'
  | 'INSUFFICIENT_STOCK'
  | 'PRODUCT_HAS_HISTORY'
  | 'SKU_TAKEN'
  | 'ORDER_ALREADY_CANCELLED'
  | 'IDEMPOTENCY_KEY_REUSED'
  | 'INTERNAL'
  | 'NETWORK_ERROR'
  | 'UNKNOWN';

/** Shape of `{"error": {...}}` returned by every failing endpoint. */
export interface ErrorEnvelope {
  error: {
    code: string;
    message?: string;
    details?: FieldError[];
    sku?: string;
    available?: number;
  };
}
