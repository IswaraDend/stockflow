import { useMemo, useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { useMutation } from '@tanstack/react-query';
import { api, isApiError, type ApiError } from '../api/client';
import { useInvalidateInventory, useProductOptions } from '../api/queries';
import { Alert } from '../components/ui';
import { formatRupiah } from '../lib/format';
import {
  hasErrors,
  normalizeSku,
  parseItemField,
  validateOrderDraft,
  type OrderDraft,
  type OrderDraftLine,
} from '../lib/validation';

let lineSeq = 0;
const newLine = (): OrderDraftLine => ({ key: `l${++lineSeq}`, sku: '', qty: '1' });

function newIdempotencyKey(): string {
  return typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? crypto.randomUUID()
    : `${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

/** Server errors mapped onto the draft lines they belong to. */
function serverLineErrors(err: ApiError | null, draft: OrderDraft) {
  const out: Record<string, { sku?: string; qty?: string; insufficient?: number }> = {};
  if (!err) return { lines: out, customer: undefined as string | undefined, other: [] as string[] };
  const other: string[] = [];
  let customer: string | undefined;
  if (err.code === 'INSUFFICIENT_STOCK' && err.sku) {
    const line = draft.lines.find((l) => normalizeSku(l.sku) === err.sku);
    if (line) out[line.key] = { insufficient: err.available ?? 0 };
  }
  for (const d of err.details) {
    const f = parseItemField(d.field);
    const line = f ? draft.lines[f.index] : undefined;
    if (f && line) out[line.key] = { ...out[line.key], [f.field]: d.message };
    else if (d.field === 'customer') customer = d.message;
    else other.push(`${d.field}: ${d.message}`);
  }
  return { lines: out, customer, other };
}

export function NewOrderPage() {
  const navigate = useNavigate();
  const invalidate = useInvalidateInventory();
  const options = useProductOptions();
  const [draft, setDraft] = useState<OrderDraft>({ customer: '', lines: [newLine()] });
  const [submitted, setSubmitted] = useState(false);
  // One key per draft: a retry of the same draft (e.g. after a timeout) can't double-order.
  const idemKey = useRef(newIdempotencyKey());
  // The draft as it was submitted, so server errors map onto the right lines.
  const [sentDraft, setSentDraft] = useState<OrderDraft | null>(null);

  const bySku = useMemo(() => new Map((options.data?.data ?? []).map((p) => [p.sku, p])), [options.data]);

  const mutation = useMutation({
    mutationFn: (d: OrderDraft) =>
      api.createOrder(
        { customer: d.customer.trim(), items: d.lines.map((l) => ({ sku: normalizeSku(l.sku), qty: Number(l.qty.trim()) })) },
        idemKey.current,
      ),
    onSuccess: async (order) => {
      await invalidate();
      navigate(`/orders/${order.id}`, { state: { justCreated: true } });
    },
    onError: () => void invalidate(), // stock shown next to lines may be stale
  });

  function edit(fn: (d: OrderDraft) => OrderDraft) {
    setDraft(fn);
    idemKey.current = newIdempotencyKey(); // changed content => a new logical request
  }
  const setLine = (key: string, patch: Partial<OrderDraftLine>) =>
    edit((d) => ({ ...d, lines: d.lines.map((l) => (l.key === key ? { ...l, ...patch } : l)) }));

  const local = validateOrderDraft(draft);
  const err = isApiError(mutation.error) ? mutation.error : null;
  const server = serverLineErrors(err, sentDraft ?? draft);

  const estimate = draft.lines.reduce((sum, l) => {
    const p = bySku.get(normalizeSku(l.sku));
    const q = Number(l.qty);
    return p && Number.isInteger(q) && q > 0 ? sum + p.price * q : sum;
  }, 0);

  function submit(e: FormEvent) {
    e.preventDefault();
    setSubmitted(true);
    if (hasErrors(local) || mutation.isPending) return;
    setSentDraft(draft);
    mutation.mutate(draft);
  }

  return (
    <section>
      <div className="page-head">
        <h1>New sales order</h1>
      </div>

      <form className="card form-card" onSubmit={submit} noValidate>
        <label className="field">
          <span className="label">Customer</span>
          <input
            value={draft.customer}
            onChange={(e) => edit((d) => ({ ...d, customer: e.target.value }))}
            placeholder="e.g. Toko Sumber Rejeki"
            aria-invalid={!!((submitted && local.customer) || server.customer)}
            disabled={mutation.isPending}
          />
          {((submitted && local.customer) || server.customer) && (
            <span className="field-error">{(submitted && local.customer) || server.customer}</span>
          )}
        </label>

        <datalist id="sku-options">
          {(options.data?.data ?? []).map((p) => (
            <option key={p.id} value={p.sku}>
              {p.name} — stock {p.stock}
            </option>
          ))}
        </datalist>

        <table className="table items-table">
          <thead>
            <tr>
              <th style={{ width: '32%' }}>SKU</th>
              <th style={{ width: '14%' }}>Qty</th>
              <th>Product</th>
              <th className="num">Est. subtotal</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {draft.lines.map((line, i) => {
              const p = bySku.get(normalizeSku(line.sku));
              const le = submitted ? local.lines[line.key] : undefined;
              const se = server.lines[line.key];
              const skuError = le?.sku ?? se?.sku;
              const qtyError = le?.qty ?? se?.qty;
              const failed = se?.insufficient !== undefined || !!se?.sku || !!se?.qty;
              const q = Number(line.qty);
              return (
                <tr key={line.key} className={failed ? 'row-failed' : ''} data-testid={`line-${i}`}>
                  <td>
                    <input
                      list="sku-options"
                      value={line.sku}
                      onChange={(e) => setLine(line.key, { sku: e.target.value })}
                      placeholder="SKU"
                      aria-label={`SKU line ${i + 1}`}
                      aria-invalid={!!skuError}
                      className="mono"
                      disabled={mutation.isPending}
                    />
                    {skuError && <span className="field-error">{skuError}</span>}
                  </td>
                  <td>
                    <input
                      inputMode="numeric"
                      value={line.qty}
                      onChange={(e) => setLine(line.key, { qty: e.target.value })}
                      aria-label={`Quantity line ${i + 1}`}
                      aria-invalid={!!qtyError || se?.insufficient !== undefined}
                      disabled={mutation.isPending}
                    />
                    {qtyError && <span className="field-error">{qtyError}</span>}
                  </td>
                  <td>
                    {p ? (
                      <>
                        {p.name}
                        <span className="muted small"> · {formatRupiah(p.price)} · stock {p.stock}</span>
                      </>
                    ) : (
                      <span className="muted">—</span>
                    )}
                    {se?.insufficient !== undefined && (
                      <span className="field-error">
                        Insufficient stock: only <strong>{se.insufficient}</strong> available
                      </span>
                    )}
                  </td>
                  <td className="num">{p && Number.isInteger(q) && q > 0 ? formatRupiah(p.price * q) : '—'}</td>
                  <td>
                    <button
                      type="button"
                      className="icon-btn"
                      aria-label={`Remove line ${i + 1}`}
                      onClick={() => edit((d) => ({ ...d, lines: d.lines.filter((l) => l.key !== line.key) }))}
                      disabled={mutation.isPending || draft.lines.length === 1}
                    >
                      ×
                    </button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
        {submitted && local.items && <span className="field-error">{local.items}</span>}

        <div className="form-row">
          <button
            type="button"
            className="btn"
            onClick={() => edit((d) => ({ ...d, lines: [...d.lines, newLine()] }))}
            disabled={mutation.isPending}
          >
            + Add item
          </button>
          <span className="estimate">
            Estimated total <strong>{formatRupiah(estimate)}</strong>
            <span className="muted small"> — final total is computed by the server</span>
          </span>
        </div>

        {err?.code === 'INSUFFICIENT_STOCK' && (
          <Alert>
            <strong>Not enough stock for {err.sku}.</strong> Only {err.available} available. Nothing was saved — adjust the
            highlighted line and submit again.
          </Alert>
        )}
        {err && err.code === 'VALIDATION_ERROR' && (
          <Alert>
            <strong>The order was rejected:</strong>
            <ul>
              {err.details.map((d) => (
                <li key={d.field + d.message}>
                  {d.field}: {d.message}
                </li>
              ))}
            </ul>
          </Alert>
        )}
        {err && err.code !== 'INSUFFICIENT_STOCK' && err.code !== 'VALIDATION_ERROR' && <Alert>{err.message}</Alert>}
        {server.other.length > 0 && err?.code !== 'VALIDATION_ERROR' && <Alert>{server.other.join('; ')}</Alert>}

        <div className="form-actions">
          <button type="submit" className="btn btn-primary" disabled={mutation.isPending}>
            {mutation.isPending ? 'Creating order…' : 'Create order'}
          </button>
        </div>
      </form>
    </section>
  );
}
