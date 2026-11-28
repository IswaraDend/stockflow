import { useState } from 'react';
import { Link, useLocation, useParams } from 'react-router-dom';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { api, isApiError } from '../api/client';
import { invalidateInventory, qk, useOrder } from '../api/queries';
import { Alert, ErrorState, Modal, StatusBadge } from '../components/ui';
import { formatDateTime, formatRupiah } from '../lib/format';

export function OrderDetailPage() {
  const id = Number(useParams().id);
  const location = useLocation();
  const justCreated = (location.state as { justCreated?: boolean } | null)?.justCreated === true;
  const qc = useQueryClient();
  const q = useOrder(id);
  const [confirming, setConfirming] = useState(false);

  const cancel = useMutation({
    mutationFn: () => api.cancelOrder(id),
    onSuccess: async (order) => {
      qc.setQueryData(qk.order(id), order);
      setConfirming(false);
      await invalidateInventory(qc); // products list + summary show restored stock
    },
    onError: () => void invalidateInventory(qc),
  });

  if (!Number.isInteger(id) || id <= 0) return <Alert>Invalid order id.</Alert>;
  if (q.isPending) return <div className="card state">Loading order…</div>;
  if (q.isError) {
    if (isApiError(q.error) && q.error.code === 'NOT_FOUND') {
      return (
        <div className="card state">
          <strong>Order #{id} not found</strong>
          <Link to="/orders">Back to orders</Link>
        </div>
      );
    }
    return <ErrorState error={q.error} onRetry={() => void q.refetch()} />;
  }

  const o = q.data;
  const cancelErr = isApiError(cancel.error) ? cancel.error : null;

  return (
    <section>
      <div className="page-head">
        <div>
          <Link to="/orders" className="muted small">
            ← Orders
          </Link>
          <h1>
            Order #{o.id}{' '}
            {o.status === 'CREATED' ? <StatusBadge tone="green">Created</StatusBadge> : <StatusBadge tone="red">Cancelled</StatusBadge>}
          </h1>
        </div>
        {o.status === 'CREATED' && (
          <button className="btn btn-danger" onClick={() => setConfirming(true)}>
            Cancel order
          </button>
        )}
      </div>

      {justCreated && o.status === 'CREATED' && !cancel.isSuccess && (
        <Alert kind="success">
          Order created. Server-computed total: <strong>{formatRupiah(o.total)}</strong>.
        </Alert>
      )}
      {cancel.isSuccess && (
        <Alert kind="success">
          Order cancelled and stock restored for {o.items.map((i) => `${i.sku} (+${i.qty})`).join(', ')}.{' '}
          <Link to="/">View products</Link>
        </Alert>
      )}
      {cancelErr && <Alert>{cancelErr.message}</Alert>}

      <div className="card detail-grid">
        <div>
          <span className="label">Customer</span>
          <div>{o.customer}</div>
        </div>
        <div>
          <span className="label">Created</span>
          <div>{formatDateTime(o.created_at)}</div>
        </div>
        <div>
          <span className="label">Cancelled</span>
          <div>{o.cancelled_at ? formatDateTime(o.cancelled_at) : '—'}</div>
        </div>
        <div>
          <span className="label">Total</span>
          <div className="total">{formatRupiah(o.total)}</div>
        </div>
      </div>

      <div className="card table-card">
        <table className="table">
          <thead>
            <tr>
              <th>SKU</th>
              <th>Product</th>
              <th className="num">Qty</th>
              <th className="num">Unit price</th>
              <th className="num">Subtotal</th>
            </tr>
          </thead>
          <tbody>
            {o.items.map((it) => (
              <tr key={it.id}>
                <td className="mono">{it.sku}</td>
                <td>{it.product_name}</td>
                <td className="num">{it.qty}</td>
                <td className="num">{formatRupiah(it.unit_price)}</td>
                <td className="num">{formatRupiah(it.subtotal)}</td>
              </tr>
            ))}
          </tbody>
          <tfoot>
            <tr>
              <td colSpan={4} className="num">
                <strong>Total</strong>
              </td>
              <td className="num">
                <strong>{formatRupiah(o.total)}</strong>
              </td>
            </tr>
          </tfoot>
        </table>
      </div>

      {confirming && (
        <Modal
          title={`Cancel order #${o.id}?`}
          onClose={() => setConfirming(false)}
          busy={cancel.isPending}
          footer={
            <>
              <button className="btn btn-ghost" onClick={() => setConfirming(false)} disabled={cancel.isPending}>
                Keep order
              </button>
              <button className="btn btn-danger" onClick={() => cancel.mutate()} disabled={cancel.isPending}>
                {cancel.isPending ? 'Cancelling…' : 'Yes, cancel order'}
              </button>
            </>
          }
        >
          <p>
            This returns {o.items.reduce((n, i) => n + i.qty, 0)} units to stock and cannot be undone.
          </p>
        </Modal>
      )}
    </section>
  );
}
