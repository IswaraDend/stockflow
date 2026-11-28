import { keepPreviousData, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { api } from './client';
import type { ListProductsParams } from './types';

export const qk = {
  products: (p: ListProductsParams) => ['products', p] as const,
  productOptions: ['products', 'options'] as const,
  movements: (id: number) => ['movements', id] as const,
  summary: ['summary'] as const,
  dailySales: (date: string) => ['daily-sales', date] as const,
  orders: (page: number) => ['orders', page] as const,
  order: (id: number) => ['order', id] as const,
};

/** Everything derived from stock or orders goes stale after any mutation. */
export function invalidateInventory(qc: QueryClient) {
  return Promise.all(
    ['products', 'movements', 'summary', 'daily-sales', 'orders', 'order'].map((k) =>
      qc.invalidateQueries({ queryKey: [k] }),
    ),
  );
}

export function useInvalidateInventory() {
  const qc = useQueryClient();
  return () => invalidateInventory(qc);
}

export function useProducts(p: ListProductsParams) {
  return useQuery({ queryKey: qk.products(p), queryFn: () => api.listProducts(p), placeholderData: keepPreviousData });
}

/** Active products for the order form's SKU suggestions. */
export function useProductOptions() {
  return useQuery({
    queryKey: qk.productOptions,
    queryFn: () => api.listProducts({ filter: 'active', limit: 100 }),
  });
}

export function useMovements(id: number) {
  return useQuery({ queryKey: qk.movements(id), queryFn: () => api.listMovements(id) });
}

export function useSummary() {
  return useQuery({ queryKey: qk.summary, queryFn: api.summary });
}

export function useDailySales(date: string) {
  return useQuery({ queryKey: qk.dailySales(date), queryFn: () => api.dailySales(date) });
}

export function useOrders(page: number) {
  return useQuery({ queryKey: qk.orders(page), queryFn: () => api.listOrders(page), placeholderData: keepPreviousData });
}

export function useOrder(id: number) {
  return useQuery({ queryKey: qk.order(id), queryFn: () => api.getOrder(id) });
}
