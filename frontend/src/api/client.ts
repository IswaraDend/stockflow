// The only module that calls fetch, builds URLs or parses the error envelope.
import type {
  CreateOrderInput,
  DailySales,
  ErrorCode,
  FieldError,
  ListProductsParams,
  Movement,
  Order,
  OrderSummary,
  Page,
  Product,
  ProductInput,
  StockAdjustmentInput,
  StockAdjustmentResult,
  Summary,
} from './types';

const BASE = '/api';

const KNOWN_CODES: ReadonlySet<string> = new Set<ErrorCode>([
  'VALIDATION_ERROR',
  'INVALID_JSON',
  'NOT_FOUND',
  'INSUFFICIENT_STOCK',
  'PRODUCT_HAS_HISTORY',
  'SKU_TAKEN',
  'ORDER_ALREADY_CANCELLED',
  'IDEMPOTENCY_KEY_REUSED',
  'INTERNAL',
  'NETWORK_ERROR',
]);

export class ApiError extends Error {
  readonly status: number;
  readonly code: ErrorCode;
  readonly details: FieldError[];
  readonly sku: string | undefined;
  readonly available: number | undefined;

  constructor(init: {
    status: number;
    code: ErrorCode;
    message: string;
    details?: FieldError[];
    sku?: string | undefined;
    available?: number | undefined;
  }) {
    super(init.message);
    this.name = 'ApiError';
    this.status = init.status;
    this.code = init.code;
    this.details = init.details ?? [];
    this.sku = init.sku;
    this.available = init.available;
  }

  /** Message for a given field, e.g. "items[1].sku". */
  fieldMessage(field: string): string | undefined {
    return this.details.find((d) => d.field === field)?.message;
  }
}

export function isApiError(e: unknown): e is ApiError {
  return e instanceof ApiError;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function parseDetails(v: unknown): FieldError[] {
  if (!Array.isArray(v)) return [];
  return v.flatMap((d) =>
    isRecord(d) && typeof d.field === 'string' && typeof d.message === 'string'
      ? [{ field: d.field, message: d.message }]
      : [],
  );
}

/** Turns any failed response (status + parsed body, maybe not JSON at all) into an ApiError. */
export function parseErrorResponse(status: number, body: unknown): ApiError {
  const err = isRecord(body) && isRecord(body.error) ? body.error : undefined;
  const rawCode = err && typeof err.code === 'string' ? err.code : '';
  const code: ErrorCode = KNOWN_CODES.has(rawCode) ? (rawCode as ErrorCode) : 'UNKNOWN';
  const message =
    err && typeof err.message === 'string' && err.message
      ? err.message
      : status >= 500
        ? 'The server had a problem. Please try again.'
        : `Request failed (HTTP ${status})`;
  return new ApiError({
    status,
    code,
    message,
    details: parseDetails(err?.details),
    sku: err && typeof err.sku === 'string' ? err.sku : undefined,
    available: err && typeof err.available === 'number' ? err.available : undefined,
  });
}

type Query = Record<string, string | number | undefined>;

export function buildUrl(path: string, query?: Query): string {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(query ?? {})) {
    if (v !== undefined && v !== '') qs.set(k, String(v));
  }
  const s = qs.toString();
  return `${BASE}${path}${s ? `?${s}` : ''}`;
}

async function request<T>(
  method: 'GET' | 'POST' | 'PUT' | 'DELETE',
  path: string,
  opts: { query?: Query; body?: unknown; headers?: Record<string, string> } = {},
): Promise<T> {
  let res: Response;
  try {
    res = await fetch(buildUrl(path, opts.query), {
      method,
      headers: {
        Accept: 'application/json',
        ...(opts.body !== undefined ? { 'Content-Type': 'application/json' } : {}),
        ...opts.headers,
      },
      body: opts.body !== undefined ? JSON.stringify(opts.body) : null,
    });
  } catch {
    throw new ApiError({
      status: 0,
      code: 'NETWORK_ERROR',
      message: 'Cannot reach the StockFlow API. Is the backend running?',
    });
  }

  const text = await res.text();
  let body: unknown = undefined;
  if (text) {
    try {
      body = JSON.parse(text);
    } catch {
      body = undefined; // e.g. an HTML error page from a proxy
    }
  }
  if (!res.ok) {
    // Vite's proxy answers 500/502/504 with an empty or text body when the backend is down.
    if (body === undefined && res.status >= 500) {
      throw new ApiError({
        status: res.status,
        code: 'NETWORK_ERROR',
        message: 'Cannot reach the StockFlow API. Is the backend running?',
      });
    }
    throw parseErrorResponse(res.status, body);
  }
  return body as T;
}

export const api = {
  listProducts: (p: ListProductsParams) =>
    request<Page<Product>>('GET', '/products', {
      query: { search: p.search?.trim(), filter: p.filter === 'all' ? undefined : p.filter, page: p.page, limit: p.limit },
    }),
  createProduct: (input: ProductInput) => request<Product>('POST', '/products', { body: input }),
  updateProduct: (id: number, input: ProductInput) => request<Product>('PUT', `/products/${id}`, { body: input }),
  deleteProduct: (id: number) => request<void>('DELETE', `/products/${id}`),
  adjustStock: (id: number, input: StockAdjustmentInput) =>
    request<StockAdjustmentResult>('POST', `/products/${id}/stock`, { body: input }),
  listMovements: (id: number) => request<{ data: Movement[] }>('GET', `/products/${id}/movements`),

  listOrders: (page = 1, limit = 20) => request<Page<OrderSummary>>('GET', '/orders', { query: { page, limit } }),
  getOrder: (id: number) => request<Order>('GET', `/orders/${id}`),
  createOrder: (input: CreateOrderInput, idempotencyKey: string) =>
    request<Order>('POST', '/orders', { body: input, headers: { 'Idempotency-Key': idempotencyKey } }),
  cancelOrder: (id: number) => request<Order>('POST', `/orders/${id}/cancel`),

  summary: () => request<Summary>('GET', '/summary'),
  dailySales: (date?: string) => request<DailySales>('GET', '/reports/daily-sales', { query: { date } }),
};
