import { useDailySales, useSummary } from '../api/queries';
import { formatRupiah, jakartaToday } from '../lib/format';

function Card({ label, value, hint, tone }: { label: string; value: string; hint?: string; tone?: 'warn' }) {
  return (
    <div className={`card stat ${tone === 'warn' ? 'stat-warn' : ''}`}>
      <span className="stat-label">{label}</span>
      <span className="stat-value">{value}</span>
      {hint && <span className="stat-hint">{hint}</span>}
    </div>
  );
}

export function SummaryCards() {
  const summary = useSummary();
  const today = jakartaToday();
  const sales = useDailySales(today);

  if (summary.isError) {
    return (
      <div className="stats">
        <div className="card stat">
          <span className="stat-label">Summary unavailable</span>
          <button className="btn btn-small" onClick={() => void summary.refetch()}>
            Retry
          </button>
        </div>
      </div>
    );
  }

  const s = summary.data;
  const dash = '…';
  return (
    <div className="stats" aria-busy={summary.isPending}>
      <Card label="Total products" value={s ? String(s.total_products) : dash} />
      <Card label="Active products" value={s ? String(s.active_products) : dash} />
      <Card label="Total stock value" value={s ? formatRupiah(s.total_stock_value) : dash} hint="Σ price × stock" />
      <Card
        label="Low stock (≤ 10)"
        value={s ? String(s.low_stock_count) : dash}
        tone={s && s.low_stock_count > 0 ? 'warn' : undefined}
      />
      <Card
        label="Sales today"
        value={sales.data ? formatRupiah(sales.data.revenue) : sales.isError ? '—' : dash}
        hint={sales.data ? `${sales.data.order_count} orders · ${sales.data.items_sold} items (WIB)` : undefined}
      />
    </div>
  );
}
