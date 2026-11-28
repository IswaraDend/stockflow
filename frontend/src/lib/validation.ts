// Pure client-side validation. Mirrors the server rules for fast feedback;
// the server remains the authority (unknown SKUs, stock, prices).

export const LOW_STOCK_THRESHOLD = 10;

export function isLowStock(stock: number): boolean {
  return stock <= LOW_STOCK_THRESHOLD;
}

/** Validates a quantity typed by the user. Returns an error message or null. */
export function validateQty(raw: string): string | null {
  const s = raw.trim();
  if (s === '') return 'Quantity is required';
  if (!/^[+]?\d+$/.test(s)) return 'Quantity must be a whole number';
  const n = Number(s);
  if (n <= 0) return 'Quantity must be greater than 0';
  if (n > 1_000_000) return 'Quantity must be at most 1,000,000';
  return null;
}

export function normalizeSku(s: string): string {
  return s.trim().toUpperCase();
}

export interface OrderDraftLine {
  key: string;
  sku: string;
  qty: string;
}

export interface OrderDraft {
  customer: string;
  lines: OrderDraftLine[];
}

export interface OrderDraftErrors {
  customer?: string;
  items?: string;
  lines: Record<string, { sku?: string; qty?: string }>;
}

export function validateOrderDraft(d: OrderDraft): OrderDraftErrors {
  const errors: OrderDraftErrors = { lines: {} };
  if (!d.customer.trim()) errors.customer = 'Customer name is required';
  if (d.lines.length === 0) errors.items = 'Add at least one item';

  const seen = new Map<string, number>();
  d.lines.forEach((line, i) => {
    const e: { sku?: string; qty?: string } = {};
    const sku = normalizeSku(line.sku);
    if (!sku) e.sku = 'SKU is required';
    else if (seen.has(sku)) e.sku = `Duplicate of line ${(seen.get(sku) ?? 0) + 1}`;
    else seen.set(sku, i);
    const q = validateQty(line.qty);
    if (q) e.qty = q;
    if (e.sku || e.qty) errors.lines[line.key] = e;
  });
  return errors;
}

export function hasErrors(e: OrderDraftErrors): boolean {
  return Boolean(e.customer || e.items || Object.keys(e.lines).length > 0);
}

/** Maps a server field path like "items[2].qty" to { index: 2, field: "qty" }. */
export function parseItemField(field: string): { index: number; field: 'sku' | 'qty' } | null {
  const m = /^items\[(\d+)\]\.(sku|qty)$/.exec(field);
  if (!m || m[1] === undefined) return null;
  return { index: Number(m[1]), field: m[2] as 'sku' | 'qty' };
}

export interface ProductFormValues {
  sku: string;
  name: string;
  price: string;
  is_active: boolean;
}

export type ProductFormErrors = Partial<Record<'sku' | 'name' | 'price', string>>;

export function validateProductForm(v: ProductFormValues): ProductFormErrors {
  const e: ProductFormErrors = {};
  const sku = normalizeSku(v.sku);
  if (!sku) e.sku = 'SKU is required';
  else if (!/^[A-Z0-9][A-Z0-9._-]*$/.test(sku)) e.sku = "Letters, digits, '.', '_' and '-' only";
  if (!v.name.trim()) e.name = 'Name is required';
  const p = v.price.trim().replace(/\./g, ''); // allow "15.000" typed Indonesian-style
  if (p === '') e.price = 'Price is required';
  else if (!/^\d+$/.test(p)) e.price = 'Price must be a whole number of rupiah, 0 or more';
  else if (Number(p) > 2_147_483_647) e.price = 'Price is too large';
  return e;
}

export function parsePrice(raw: string): number {
  return Number(raw.trim().replace(/\./g, ''));
}
