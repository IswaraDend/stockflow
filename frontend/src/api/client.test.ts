import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError, buildUrl, parseErrorResponse } from './client';

describe('parseErrorResponse', () => {
  it('parses INSUFFICIENT_STOCK with sku and available (including 0)', () => {
    const e = parseErrorResponse(409, {
      error: { code: 'INSUFFICIENT_STOCK', message: 'insufficient', sku: 'BRS-001', available: 0 },
    });
    expect(e).toBeInstanceOf(ApiError);
    expect(e.status).toBe(409);
    expect(e.code).toBe('INSUFFICIENT_STOCK');
    expect(e.sku).toBe('BRS-001');
    expect(e.available).toBe(0);
  });

  it('accepts the minimal envelope from the spec', () => {
    const e = parseErrorResponse(409, { error: { code: 'PRODUCT_HAS_HISTORY' } });
    expect(e.code).toBe('PRODUCT_HAS_HISTORY');
    expect(e.message).toBe('Request failed (HTTP 409)');
  });

  it('keeps well-formed validation details and drops junk', () => {
    const e = parseErrorResponse(400, {
      error: {
        code: 'VALIDATION_ERROR',
        message: 'bad',
        details: [{ field: 'items[0].qty', message: 'must be greater than 0' }, { nope: true }, 'x'],
      },
    });
    expect(e.details).toEqual([{ field: 'items[0].qty', message: 'must be greater than 0' }]);
    expect(e.fieldMessage('items[0].qty')).toBe('must be greater than 0');
  });

  it('survives non-JSON / unexpected bodies', () => {
    expect(parseErrorResponse(502, undefined).code).toBe('UNKNOWN');
    expect(parseErrorResponse(500, '<html>').message).toMatch(/server had a problem/);
    expect(parseErrorResponse(418, { error: { code: 'TEAPOT' } }).code).toBe('UNKNOWN');
  });
});

describe('buildUrl', () => {
  it('drops empty params and encodes values', () => {
    expect(buildUrl('/products', { search: 'gula & teh', page: 2, filter: undefined, x: '' })).toBe(
      '/api/products?search=gula+%26+teh&page=2',
    );
    expect(buildUrl('/summary')).toBe('/api/summary');
  });
});

describe('request', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('throws a typed ApiError for an error envelope', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(JSON.stringify({ error: { code: 'INSUFFICIENT_STOCK', sku: 'A', available: 3 } }), { status: 409 }),
      ),
    );
    await expect(api.createOrder({ customer: 'x', items: [{ sku: 'A', qty: 9 }] }, 'k')).rejects.toMatchObject({
      code: 'INSUFFICIENT_STOCK',
      sku: 'A',
      available: 3,
    });
  });

  it('sends the Idempotency-Key header and never a price', async () => {
    const fetchMock = vi.fn(async (_url: string, _init: RequestInit) => new Response('{"id":1}', { status: 201 }));
    vi.stubGlobal('fetch', fetchMock);
    await api.createOrder({ customer: 'x', items: [{ sku: 'A', qty: 1 }] }, 'key-123');
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe('/api/orders');
    expect((init.headers as Record<string, string>)['Idempotency-Key']).toBe('key-123');
    expect(init.body).toBe('{"customer":"x","items":[{"sku":"A","qty":1}]}');
  });

  it('maps a network failure to NETWORK_ERROR', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Promise.reject(new TypeError('Failed to fetch'))));
    await expect(api.summary()).rejects.toMatchObject({ code: 'NETWORK_ERROR', status: 0 });
  });

  it('maps a proxy 502 without JSON to NETWORK_ERROR', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('', { status: 502 })));
    await expect(api.summary()).rejects.toMatchObject({ code: 'NETWORK_ERROR', status: 502 });
  });

  it('handles 204 No Content', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 204 })));
    await expect(api.deleteProduct(1)).resolves.toBeUndefined();
  });

  it('omits filter=all from the query string', async () => {
    const fetchMock = vi.fn(async (_url: string) => new Response('{"data":[],"page":1,"limit":10,"total":0}'));
    vi.stubGlobal('fetch', fetchMock);
    await api.listProducts({ search: '  kopi ', filter: 'all', page: 1, limit: 10 });
    expect(fetchMock.mock.calls[0]![0]).toBe('/api/products?search=kopi&page=1&limit=10');
  });
});
