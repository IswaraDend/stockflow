import { describe, expect, it } from 'vitest';
import {
  hasErrors,
  isLowStock,
  parseItemField,
  parsePrice,
  validateOrderDraft,
  validateProductForm,
  validateQty,
} from './validation';

describe('validateQty', () => {
  it.each(['1', '12', ' 7 ', '+3', '1000000'])('accepts %j', (v) => expect(validateQty(v)).toBeNull());
  it.each([
    ['', 'Quantity is required'],
    ['   ', 'Quantity is required'],
    ['0', 'Quantity must be greater than 0'],
    ['-2', 'Quantity must be a whole number'],
    ['1.5', 'Quantity must be a whole number'],
    ['1e3', 'Quantity must be a whole number'],
    ['abc', 'Quantity must be a whole number'],
    ['1000001', 'Quantity must be at most 1,000,000'],
  ])('rejects %j', (v, msg) => expect(validateQty(v)).toBe(msg));
});

describe('validateOrderDraft', () => {
  const line = (key: string, sku: string, qty = '1') => ({ key, sku, qty });

  it('accepts a valid draft', () => {
    const e = validateOrderDraft({ customer: 'Toko A', lines: [line('a', 'BRS-001', '2'), line('b', 'MNY-002')] });
    expect(hasErrors(e)).toBe(false);
  });

  it('requires a customer and at least one item', () => {
    const e = validateOrderDraft({ customer: '  ', lines: [] });
    expect(e.customer).toBeDefined();
    expect(e.items).toBeDefined();
    expect(hasErrors(e)).toBe(true);
  });

  it('flags duplicate SKUs case-insensitively on the later line only', () => {
    const e = validateOrderDraft({ customer: 'X', lines: [line('a', 'brs-001'), line('b', ' BRS-001 ')] });
    expect(e.lines.a).toBeUndefined();
    expect(e.lines.b?.sku).toBe('Duplicate of line 1');
  });

  it('reports per-line sku and qty problems', () => {
    const e = validateOrderDraft({ customer: 'X', lines: [line('a', '', '0')] });
    expect(e.lines.a).toEqual({ sku: 'SKU is required', qty: 'Quantity must be greater than 0' });
  });
});

describe('parseItemField', () => {
  it('maps server field paths to line indexes', () => {
    expect(parseItemField('items[0].sku')).toEqual({ index: 0, field: 'sku' });
    expect(parseItemField('items[12].qty')).toEqual({ index: 12, field: 'qty' });
    expect(parseItemField('customer')).toBeNull();
    expect(parseItemField('items')).toBeNull();
  });
});

describe('validateProductForm', () => {
  it('accepts valid values, including Indonesian thousand separators in price', () => {
    expect(validateProductForm({ sku: 'abc-1', name: 'Kopi', price: '15.000', is_active: true })).toEqual({});
    expect(parsePrice('15.000')).toBe(15000);
  });
  it('rejects empty, malformed and negative input', () => {
    const e = validateProductForm({ sku: 'a b', name: '', price: '-5', is_active: true });
    expect(Object.keys(e).sort()).toEqual(['name', 'price', 'sku']);
    expect(validateProductForm({ sku: 'A', name: 'B', price: '12,5', is_active: true }).price).toBeDefined();
  });
});

describe('isLowStock', () => {
  it('uses the ≤ 10 threshold', () => {
    expect(isLowStock(10)).toBe(true);
    expect(isLowStock(0)).toBe(true);
    expect(isLowStock(11)).toBe(false);
  });
});
