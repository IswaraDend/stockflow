-- Seed data: 15 products, opening stock receipts, 3 sample orders (one cancelled).
-- Final product.stock values are consistent with the movement history:
--   stock = SUM(in) - SUM(out)

INSERT INTO products (sku, name, price, stock, is_active, created_at) VALUES
    ('BRS-001', 'Beras Premium 5 kg',          78000,  40, TRUE,  now() - interval '30 days'),
    ('MNY-002', 'Minyak Goreng 2 L',           36500,  50, TRUE,  now() - interval '30 days'),
    ('GLA-003', 'Gula Pasir 1 kg',             17500,  80, TRUE,  now() - interval '30 days'),
    ('TLR-004', 'Telur Ayam 1 kg',             29000,   8, TRUE,  now() - interval '30 days'),
    ('KPI-005', 'Kopi Bubuk 200 g',            24000,  30, TRUE,  now() - interval '28 days'),
    ('TEH-006', 'Teh Celup isi 25',             9500, 120, TRUE,  now() - interval '28 days'),
    ('SUS-007', 'Susu UHT Full Cream 1 L',     19800,   9, TRUE,  now() - interval '25 days'),
    ('MIE-008', 'Mie Instan Goreng (dus 40)', 115000,  22, TRUE,  now() - interval '25 days'),
    ('SBN-009', 'Sabun Mandi Batang 85 g',      4500, 200, TRUE,  now() - interval '20 days'),
    ('DTG-010', 'Deterjen Bubuk 800 g',        22500,   6, TRUE,  now() - interval '20 days'),
    ('AIR-011', 'Air Mineral 600 ml (dus 24)', 48000,  35, TRUE,  now() - interval '15 days'),
    ('TPG-012', 'Tepung Terigu 1 kg',          13500,  70, TRUE,  now() - interval '15 days'),
    ('KCP-013', 'Kecap Manis 520 ml',          21000,   3, TRUE,  now() - interval '12 days'),
    ('SMB-014', 'Saus Sambal 340 ml',          15500,  15, FALSE, now() - interval '12 days'),
    ('TSU-015', 'Tisu Wajah 250 lembar',       18000,   0, TRUE,  now() - interval '2 days');

-- Opening stock receipts (TSU-015 intentionally has no history, so it can be deleted).
INSERT INTO stock_movements (product_id, type, qty, note, created_at)
SELECT p.id, 'in', v.qty, 'Opening stock', v.at
FROM (VALUES
    ('BRS-001',  45, now() - interval '29 days'),
    ('MNY-002',  60, now() - interval '29 days'),
    ('GLA-003',  80, now() - interval '9 days'),
    ('TLR-004',  12, now() - interval '27 days'),
    ('KPI-005',  32, now() - interval '27 days'),
    ('TEH-006', 120, now() - interval '3 days'),
    ('SUS-007',   9, now() - interval '50 minutes'),
    ('MIE-008',  25, now() - interval '24 days'),
    ('SBN-009', 200, now() - interval '19 days'),
    ('DTG-010',   6, now() - interval '19 days'),
    ('AIR-011',  35, now() - interval '14 days'),
    ('TPG-012',  70, now() - interval '6 hours'),
    ('KCP-013',   3, now() - interval '11 days'),
    ('SMB-014',  15, now() - interval '11 days')
) AS v (sku, qty, at)
JOIN products p ON p.sku = v.sku;

-- Sample orders.
INSERT INTO sales_orders (id, customer, status, total, created_at, cancelled_at) VALUES
    (1, 'Toko Sumber Rejeki', 'CREATED',   755000, now() - interval '2 days',  NULL),
    (2, 'Warung Bu Siti',     'CREATED',   509000, now() - interval '5 hours', NULL),
    (3, 'CV Maju Jaya',       'CANCELLED', 288000, now() - interval '1 day',   now() - interval '20 hours');

SELECT setval('sales_orders_id_seq', (SELECT max(id) FROM sales_orders));

INSERT INTO sales_order_items (order_id, sku, qty, unit_price) VALUES
    (1, 'BRS-001',  5,  78000),
    (1, 'MNY-002', 10,  36500),
    (2, 'MIE-008',  3, 115000),
    (2, 'TLR-004',  4,  29000),
    (2, 'KPI-005',  2,  24000),
    (3, 'AIR-011',  6,  48000);

-- Movements caused by the orders (and by the cancellation of order 3).
INSERT INTO stock_movements (product_id, type, qty, note, order_id, created_at)
SELECT p.id, v.type, v.qty, v.note, v.order_id, v.at
FROM (VALUES
    ('BRS-001', 'out',  5, 'Sales order #1',           1, now() - interval '2 days'),
    ('MNY-002', 'out', 10, 'Sales order #1',           1, now() - interval '2 days'),
    ('MIE-008', 'out',  3, 'Sales order #2',           2, now() - interval '5 hours'),
    ('TLR-004', 'out',  4, 'Sales order #2',           2, now() - interval '5 hours'),
    ('KPI-005', 'out',  2, 'Sales order #2',           2, now() - interval '5 hours'),
    ('AIR-011', 'out',  6, 'Sales order #3',           3, now() - interval '1 day'),
    ('AIR-011', 'in',   6, 'Cancel sales order #3',    3, now() - interval '20 hours')
) AS v (sku, type, qty, note, order_id, at)
JOIN products p ON p.sku = v.sku;

UPDATE products p
SET last_movement_at = m.last_at
FROM (SELECT product_id, max(created_at) AS last_at FROM stock_movements GROUP BY product_id) m
WHERE m.product_id = p.id;
