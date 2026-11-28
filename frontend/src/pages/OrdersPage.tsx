import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useOrders } from '../api/queries';
import { ErrorState, SkeletonRows, StatusBadge } from '../components/ui';
import { formatDateTime, formatRupiah } from '../lib/format';

export function OrdersPage() {
  const [page, setPage] = useState(1);
  const q = useOrders(page);
  const navigate = useNavigate();
  const totalPages = q.data ? Math.max(1, Math.ceil(q.data.total / q.data.limit)) : 1;

  return (
    <section>
      <div className="page-head">
        <h1>Sales orders</h1>
        <Link to="/orders/new" className="btn btn-primary">
          + New order
        </Link>
      </div>
      <div className="card table-card">
        {q.isError ? (
          <ErrorState error={q.error} onRetry={() => void q.refetch()} />
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th>#</th>
                <th>Customer</th>
                <th>Created</th>
                <th className="num">Items</th>
                <th className="num">Total</th>
                <th>Status</th>
              </tr>
            </thead>
            <tbody>
              {q.isPending && <SkeletonRows rows={4} cols={6} />}
              {q.data?.data.length === 0 && (
                <tr>
                  <td colSpan={6}>
                    <div className="state">
                      <strong>No orders yet</strong>
                      <Link to="/orders/new">Create the first one</Link>
                    </div>
                  </td>
                </tr>
              )}
              {q.data?.data.map((o) => (
                <tr key={o.id} className="clickable" onClick={() => navigate(`/orders/${o.id}`)}>
                  <td>
                    <Link to={`/orders/${o.id}`} onClick={(e) => e.stopPropagation()}>
                      #{o.id}
                    </Link>
                  </td>
                  <td>{o.customer}</td>
                  <td>{formatDateTime(o.created_at)}</td>
                  <td className="num">{o.item_count}</td>
                  <td className="num">{formatRupiah(o.total)}</td>
                  <td>
                    {o.status === 'CREATED' ? <StatusBadge tone="green">Created</StatusBadge> : <StatusBadge tone="red">Cancelled</StatusBadge>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
      {q.data && q.data.total > q.data.limit && (
        <div className="pager">
          <button className="btn btn-small" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
            ‹ Prev
          </button>
          <span className="small">
            Page {page} / {totalPages}
          </span>
          <button className="btn btn-small" disabled={page >= totalPages} onClick={() => setPage((p) => p + 1)}>
            Next ›
          </button>
        </div>
      )}
    </section>
  );
}
