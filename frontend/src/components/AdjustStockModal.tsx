import { useState, type FormEvent } from 'react';
import { useMutation } from '@tanstack/react-query';
import { api, isApiError } from '../api/client';
import { useInvalidateInventory, useMovements } from '../api/queries';
import type { MovementType, Product } from '../api/types';
import { timeAgo } from '../lib/format';
import { validateQty } from '../lib/validation';
import { Alert, Modal } from './ui';

export function AdjustStockModal({ product, onClose }: { product: Product; onClose: () => void }) {
  const [type, setType] = useState<MovementType>('in');
  const [qty, setQty] = useState('');
  const [note, setNote] = useState('');
  const [touched, setTouched] = useState(false);
  const [done, setDone] = useState<string | null>(null);
  const invalidate = useInvalidateInventory();
  const movements = useMovements(product.id);

  const mutation = useMutation({
    mutationFn: () => api.adjustStock(product.id, { type, qty: Number(qty.trim()), note: note.trim() || undefined }),
    onSuccess: (res) => {
      setDone(`Stock updated: ${product.sku} now has ${res.product.stock}.`);
      setQty('');
      setNote('');
      setTouched(false);
    },
    // Refresh in both cases: a 409 means our view of the stock was stale.
    onSettled: () => void invalidate(),
  });

  const qtyError = validateQty(qty);
  const err = mutation.error;
  const currentStock = mutation.data?.product.stock ?? (isApiError(err) && err.available !== undefined ? err.available : product.stock);

  function submit(e: FormEvent) {
    e.preventDefault();
    setTouched(true);
    setDone(null);
    if (qtyError || mutation.isPending) return;
    mutation.mutate();
  }

  return (
    <Modal
      title={`Adjust stock — ${product.sku}`}
      onClose={onClose}
      busy={mutation.isPending}
      footer={
        <>
          <button type="button" className="btn btn-ghost" onClick={onClose} disabled={mutation.isPending}>
            Close
          </button>
          <button
            type="submit"
            form="adjust-form"
            className="btn btn-primary"
            disabled={mutation.isPending || (touched && qtyError !== null)}
          >
            {mutation.isPending ? 'Saving…' : type === 'in' ? 'Add stock' : 'Remove stock'}
          </button>
        </>
      }
    >
      <p className="muted">
        {product.name} · current stock <strong data-testid="current-stock">{currentStock}</strong>
      </p>

      <form id="adjust-form" onSubmit={submit} noValidate>
        <fieldset className="segmented" disabled={mutation.isPending}>
          <legend className="label">Direction</legend>
          {(['in', 'out'] as const).map((t) => (
            <label key={t} className={type === t ? 'active' : ''}>
              <input type="radio" name="type" value={t} checked={type === t} onChange={() => setType(t)} />
              {t === 'in' ? 'Stock in (+)' : 'Stock out (−)'}
            </label>
          ))}
        </fieldset>

        <label className="field">
          <span className="label">Quantity</span>
          <input
            inputMode="numeric"
            value={qty}
            onChange={(e) => setQty(e.target.value)}
            onBlur={() => setTouched(true)}
            aria-invalid={touched && qtyError !== null}
            placeholder="e.g. 12"
            disabled={mutation.isPending}
          />
          {touched && qtyError && <span className="field-error">{qtyError}</span>}
        </label>

        <label className="field">
          <span className="label">Note (optional)</span>
          <input
            value={note}
            onChange={(e) => setNote(e.target.value)}
            maxLength={500}
            placeholder="PO number, reason…"
            disabled={mutation.isPending}
          />
        </label>
      </form>

      {isApiError(err) && err.code === 'INSUFFICIENT_STOCK' && (
        <Alert>
          <strong>Insufficient stock.</strong> Only <strong>{err.available}</strong> unit{err.available === 1 ? '' : 's'} of{' '}
          {product.sku} available — cannot remove {qty || 'that many'}.
        </Alert>
      )}
      {isApiError(err) && err.code !== 'INSUFFICIENT_STOCK' && (
        <Alert>
          {err.message}
          {err.details.length > 0 && (
            <ul>
              {err.details.map((d) => (
                <li key={d.field}>
                  {d.field}: {d.message}
                </li>
              ))}
            </ul>
          )}
        </Alert>
      )}
      {done && <Alert kind="success">{done}</Alert>}

      <h3 className="subhead">Recent movements</h3>
      {movements.isPending && <p className="muted">Loading…</p>}
      {movements.isError && (
        <p className="muted">
          Couldn’t load history.{' '}
          <button className="link-btn" onClick={() => void movements.refetch()}>
            Retry
          </button>
        </p>
      )}
      {movements.data && movements.data.data.length === 0 && <p className="muted">No movements yet.</p>}
      {movements.data && movements.data.data.length > 0 && (
        <ul className="movements">
          {movements.data.data.slice(0, 6).map((m) => (
            <li key={m.id}>
              <span className={`mv mv-${m.type}`}>
                {m.type === 'in' ? '+' : '−'}
                {m.qty}
              </span>
              <span className="mv-note">{m.note ?? '—'}</span>
              <span className="muted">{timeAgo(m.created_at)}</span>
            </li>
          ))}
        </ul>
      )}
    </Modal>
  );
}
