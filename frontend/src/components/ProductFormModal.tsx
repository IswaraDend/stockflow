import { useState, type FormEvent } from 'react';
import { useMutation } from '@tanstack/react-query';
import { api, isApiError } from '../api/client';
import { useInvalidateInventory } from '../api/queries';
import type { Product } from '../api/types';
import { normalizeSku, parsePrice, validateProductForm, type ProductFormValues } from '../lib/validation';
import { Alert, Modal } from './ui';

export function ProductFormModal({ product, onClose }: { product?: Product; onClose: () => void }) {
  const [v, setV] = useState<ProductFormValues>({
    sku: product?.sku ?? '',
    name: product?.name ?? '',
    price: product ? String(product.price) : '',
    is_active: product?.is_active ?? true,
  });
  const [submitted, setSubmitted] = useState(false);
  const invalidate = useInvalidateInventory();

  const mutation = useMutation({
    mutationFn: () => {
      const input = { sku: normalizeSku(v.sku), name: v.name.trim(), price: parsePrice(v.price), is_active: v.is_active };
      return product ? api.updateProduct(product.id, input) : api.createProduct(input);
    },
    onSuccess: async () => {
      await invalidate();
      onClose();
    },
  });

  const local = validateProductForm(v);
  const server = isApiError(mutation.error) ? mutation.error : null;
  const fieldErr = (f: 'sku' | 'name' | 'price') => (submitted ? local[f] : undefined) ?? server?.fieldMessage(f);

  function submit(e: FormEvent) {
    e.preventDefault();
    setSubmitted(true);
    if (Object.keys(local).length > 0 || mutation.isPending) return;
    mutation.mutate();
  }

  const set = <K extends keyof ProductFormValues>(k: K, val: ProductFormValues[K]) => setV((p) => ({ ...p, [k]: val }));

  return (
    <Modal
      title={product ? `Edit ${product.sku}` : 'New product'}
      onClose={onClose}
      busy={mutation.isPending}
      footer={
        <>
          <button type="button" className="btn btn-ghost" onClick={onClose} disabled={mutation.isPending}>
            Cancel
          </button>
          <button type="submit" form="product-form" className="btn btn-primary" disabled={mutation.isPending}>
            {mutation.isPending ? 'Saving…' : 'Save'}
          </button>
        </>
      }
    >
      <form id="product-form" onSubmit={submit} noValidate>
        <label className="field">
          <span className="label">SKU</span>
          <input value={v.sku} onChange={(e) => set('sku', e.target.value)} aria-invalid={!!fieldErr('sku')} placeholder="BRS-001" />
          {fieldErr('sku') && <span className="field-error">{fieldErr('sku')}</span>}
        </label>
        <label className="field">
          <span className="label">Name</span>
          <input value={v.name} onChange={(e) => set('name', e.target.value)} aria-invalid={!!fieldErr('name')} />
          {fieldErr('name') && <span className="field-error">{fieldErr('name')}</span>}
        </label>
        <label className="field">
          <span className="label">Price (Rp)</span>
          <input
            inputMode="numeric"
            value={v.price}
            onChange={(e) => set('price', e.target.value)}
            aria-invalid={!!fieldErr('price')}
            placeholder="15000"
          />
          {fieldErr('price') && <span className="field-error">{fieldErr('price')}</span>}
        </label>
        <label className="checkbox">
          <input type="checkbox" checked={v.is_active} onChange={(e) => set('is_active', e.target.checked)} />
          Active (can be sold)
        </label>
        {!product && <p className="muted small">New products start with 0 stock — use “Adjust stock” to receive goods.</p>}
      </form>
      {server && !server.details.length && <Alert>{server.message}</Alert>}
    </Modal>
  );
}
