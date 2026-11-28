package inventory

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (s *Service) Summary(ctx context.Context) (Summary, error) {
	var sum Summary
	err := s.db.QueryRow(ctx, fmt.Sprintf(`
		SELECT count(*),
		       count(*) FILTER (WHERE is_active),
		       COALESCE(sum(price::bigint * stock), 0)::bigint,
		       count(*) FILTER (WHERE stock <= %d)
		FROM products`, LowStockThreshold),
	).Scan(&sum.TotalProducts, &sum.ActiveProducts, &sum.TotalStockValue, &sum.LowStockCount)
	return sum, err
}

// WIB is the business timezone (GMT+7) used for daily reports.
var WIB = time.FixedZone("Asia/Jakarta", 7*3600)

// DailySales reports non-cancelled orders created on the given local (WIB) date.
func (s *Service) DailySales(ctx context.Context, date string) (DailySales, error) {
	var day time.Time
	if strings.TrimSpace(date) == "" {
		now := time.Now().In(WIB)
		day = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, WIB)
	} else {
		d, err := time.ParseInLocation("2006-01-02", date, WIB)
		if err != nil {
			return DailySales{}, validationError([]FieldError{{"date", "must be in YYYY-MM-DD format"}})
		}
		day = d
	}
	out := DailySales{Date: day.Format("2006-01-02"), Timezone: "Asia/Jakarta"}
	err := s.db.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE o.status = 'CREATED'),
		       count(*) FILTER (WHERE o.status = 'CANCELLED'),
		       COALESCE(sum(o.total) FILTER (WHERE o.status = 'CREATED'), 0)::bigint,
		       COALESCE(sum((SELECT sum(qty) FROM sales_order_items i WHERE i.order_id = o.id))
		                FILTER (WHERE o.status = 'CREATED'), 0)::bigint
		FROM sales_orders o
		WHERE o.created_at >= $1 AND o.created_at < $2`,
		day, day.AddDate(0, 0, 1)).Scan(&out.OrderCount, &out.CancelledCount, &out.Revenue, &out.ItemsSold)
	return out, err
}
