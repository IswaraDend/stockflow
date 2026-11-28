import { useEffect, useState } from 'react';
import { useMutation } from '@tanstack/react-query';
import { api, isApiError } from '../api/client';
import { useInvalidateInventory, useProducts } from '../api/queries';
import type { Product, ProductFilter } from '../api/types';
import { AdjustStockModal } from '../components/AdjustStockModal';
import { ProductFormModal } from '../components/ProductFormModal';
import { SummaryCards } from '../components/SummaryCards';
import { Alert, ErrorState, Modal, SkeletonRows, StatusBadge } from '../components/ui';
import { formatDateTime, formatRupiah, timeAgo } from '../lib/format';
import { useDebounce } from '../lib/useDebounce';
import { isLowStock } from '../lib/validation';

const FILTERS: { value: ProductFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'active', label: 'Active' },
  { value: 'inactive', label: 'Inactive' },
  { value: 'low_stock', label: 'Low stock (≤ 10)' },
];
const LIMIT = 10;
const COLS = 7;

type Dialog =
  | { kind: 'adjust'; product: Product }
  | { kind: 'edit'; product: Product }
  | { kind: 'create' }
  | { kind: 'delete'; product: Product }
  | null;

export function ProductsPage() {
  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState<ProductFilter>('all');
  const [page, setPage] = useState(1);
  const [dialog, setDialog] = useState<Dialog>(null);
  const debounced = useDebounce(search, 300);
  const invalidate = useInvalidateInventory(); // Retry refreshes the table and the summary cards

  useEffect(() => setPage(1), [debounced, filter]);

  const q = useProducts({ search: debounced, filter, page, limit: LIMIT });
  const totalPages = q.data ? Math.max(1, Math.ceil(q.data.total / q.data.limit)) : 1;

  // Re-render every minute so "2m ago" stays truthful.
  const [, tick] = useState(0);
  useEffect(() => {
    const t = setInterval(() => tick((n) => n + 1), 60_000);
    return () => clearInterval(t);
  }, []);

  return (
    <section>
      <div className="page-head">
        <h1>Products</h1>
        <button className="btn btn-primary" onClick={() => setDialog({ kind: 'create' })}>
          + New product
        </button>
      </div>

      <SummaryCards />

      <div className="toolbar">
        <input
          className="search"
          type="search"
          placeholder="Search SKU or name…"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          aria-label="Search products"
        />
        <div className="segmented" role="group" aria-label="Filter products">
          {FILTERS.map((f) => (
            <button
              key={f.value}
              className={filter === f.value ? 'active' : ''}
              aria-pressed={filter === f.value}
              onClick={() => setFilter(f.value)}
            >
              {f.label}
            </button>
          ))}
        </div>
        {q.isFetching && !q.isPending && <span className="muted small">Refreshing…</span>}
      </div>

      <div className="card table-card">
        {q.isError ? (
          <ErrorState error={q.error} onRetry={() => void invalidate()} />
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th>SKU</th>
                <th>Name</th>
                <th className="num">Price</th>
                <th className="num">Stock</th>
                <th>Status</th>
                <th>Last movement</th>
                <th className="actions-col">Actions</th>
              </tr>
            </thead>
            <tbody>
              {q.isPending && <SkeletonRows rows={6} cols={COLS} />}
              {q.data && q.data.data.length === 0 && (
                <tr>
                  <td colSpan={COLS}>
                    <div className="state">
                      <strong>No products found</strong>
                      <p>
                        {debounced || filter !== 'all'
                          ? 'Nothing matches the current search or filter.'
                          : 'Create your first product to get started.'}
                      </p>
                      {(debounced || filter !== 'all') && (
                        <button
                          className="btn"
                          onClick={() => {
                            setSearch('');
                            setFilter('all');
                          }}
                        >
                          Clear filters
                        </button>
                      )}
                    </div>
                  </td>
                </tr>
              )}
              {q.data?.data.map((p) => (
                <tr key={p.id} className={!p.is_active ? 'row-inactive' : ''}>
                  <td className="mono">{p.sku}</td>
                  <td>{p.name}</td>
                  <td className="num">{formatRupiah(p.price)}</td>
                  <td className="num">
                    <span className={isLowStock(p.stock) ? 'low-stock' : ''} title={isLowStock(p.stock) ? 'Low stock' : undefined}>
                      {p.stock}
                    </span>
                  </td>
                  <td>
                    {p.is_active ? <StatusBadge tone="green">Active</StatusBadge> : <StatusBadge tone="gray">Inactive</StatusBadge>}{' '}
                    {isLowStock(p.stock) && <StatusBadge tone="amber">Low</StatusBadge>}
                  </td>
                  <td title={p.last_movement_at ? formatDateTime(p.last_movement_at) : 'No movements yet'}>
                    {timeAgo(p.last_movement_at)}
                  </td>
                  <td className="actions-col">
                    <button className="btn btn-small" onClick={() => setDialog({ kind: 'adjust', product: p })}>
                      Adjust stock
                    </button>
                    <button className="btn btn-small btn-ghost" onClick={() => setDialog({ kind: 'edit', product: p })}>
                      Edit
                    </button>
                    <button className="btn btn-small btn-ghost danger" onClick={() => setDialog({ kind: 'delete', product: p })}>
                      Delete
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      {q.data && q.data.total > 0 && (
        <div className="pager">
          <span className="muted small">
            {(q.data.page - 1) * q.data.limit + 1}–{Math.min(q.data.page * q.data.limit, q.data.total)} of {q.data.total}
          </span>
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

      {dialog?.kind === 'adjust' && <AdjustStockModal product={dialog.product} onClose={() => setDialog(null)} />}
      {dialog?.kind === 'edit' && <ProductFormModal product={dialog.product} onClose={() => setDialog(null)} />}
      {dialog?.kind === 'create' && <ProductFormModal onClose={() => setDialog(null)} />}
      {dialog?.kind === 'delete' && <DeleteProductDialog product={dialog.product} onClose={() => setDialog(null)} />}
    </section>
  );
}

function DeleteProductDialog({ product, onClose }: { product: Product; onClose: () => void }) {
  const invalidate = useInvalidateInventory();
  const m = useMutation({
    mutationFn: () => api.deleteProduct(product.id),
    onSuccess: async () => {
      await invalidate();
      onClose();
    },
  });
  const err = isApiError(m.error) ? m.error : null;
  return (
    <Modal
      title={`Delete ${product.sku}?`}
      onClose={onClose}
      busy={m.isPending}
      footer={
        <>
          <button className="btn btn-ghost" onClick={onClose} disabled={m.isPending}>
            {err ? 'Close' : 'Cancel'}
          </button>
          {!err && (
            <button className="btn btn-danger" onClick={() => m.mutate()} disabled={m.isPending}>
              {m.isPending ? 'Deleting…' : 'Delete product'}
            </button>
          )}
        </>
      }
    >
      <p>
        Permanently delete <strong>{product.name}</strong>? Products with stock or order history cannot be deleted.
      </p>
      {err?.code === 'PRODUCT_HAS_HISTORY' && (
        <Alert>
          <strong>Can’t delete:</strong> {product.sku} has movement history, which is never deleted. Mark it inactive
          instead (Edit → uncheck Active).
        </Alert>
      )}
      {err && err.code !== 'PRODUCT_HAS_HISTORY' && <Alert>{err.message}</Alert>}
    </Modal>
  );
}
