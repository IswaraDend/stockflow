import { describe, expect, it } from 'vitest';
import { formatRupiah, jakartaToday, timeAgo } from './format';

describe('formatRupiah', () => {
  it.each([
    [0, 'Rp 0'],
    [999, 'Rp 999'],
    [1000, 'Rp 1.000'],
    [1234567, 'Rp 1.234.567'],
    [1000000000, 'Rp 1.000.000.000'],
    [-15000, '-Rp 15.000'],
  ])('%d -> %s', (n, out) => expect(formatRupiah(n)).toBe(out));
});

describe('timeAgo', () => {
  const now = new Date('2026-01-10T12:00:00Z');
  const ago = (ms: number) => new Date(now.getTime() - ms).toISOString();

  it('handles null / invalid', () => {
    expect(timeAgo(null, now)).toBe('—');
    expect(timeAgo('not a date', now)).toBe('—');
  });
  it.each([
    [10_000, 'just now'],
    [5 * 60_000, '5m ago'],
    [2 * 3600_000, '2h ago'],
    [2 * 3600_000 + 59 * 60_000, '2h ago'],
    [3 * 86400_000, '3d ago'],
    [65 * 86400_000, '2mo ago'],
    [800 * 86400_000, '2y ago'],
  ])('%d ms -> %s', (ms, out) => expect(timeAgo(ago(ms), now)).toBe(out));
  it('clamps future timestamps (clock skew) to just now', () => {
    expect(timeAgo(ago(-60_000), now)).toBe('just now');
  });
});

describe('jakartaToday', () => {
  it('uses GMT+7, not the browser timezone', () => {
    expect(jakartaToday(new Date('2026-03-01T16:59:00Z'))).toBe('2026-03-01');
    expect(jakartaToday(new Date('2026-03-01T17:00:00Z'))).toBe('2026-03-02');
  });
});
