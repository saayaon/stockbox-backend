// Package summary answers read-only questions about stock: daily movement and closing
// stock over a range, stock on a given day, current stock, and what each box holds.
package summary

import (
	"context"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/pkg/civil"
)

// MaxRangeDays caps the daily summary range.
const MaxRangeDays = 366

// DefaultRangeDays is the range when none is given.
const DefaultRangeDays = 30

// Service validates summary requests and shapes the results.
type Service struct {
	repo  Repository
	clock civil.Clock
}

// NewService builds a Service.
func NewService(repo Repository, clock civil.Clock) *Service {
	return &Service{repo: repo, clock: clock}
}

// Daily returns in, out and closing stock for every day from..to (both included). Missing
// dates default to the last 30 days.
func (s *Service) Daily(ctx context.Context, sc domain.SummaryScope, from, to civil.Date) (*domain.Daily, error) {
	if to.IsZero() {
		to = s.clock.Today()
	}
	if from.IsZero() {
		from = to.AddDays(-(DefaultRangeDays - 1))
	}
	switch {
	case to.Before(from):
		return nil, domain.Validation("invalid range", map[string]string{"to": "must not be before from"})
	case from.DaysUntil(to)+1 > MaxRangeDays:
		return nil, domain.Validation("range too long", map[string]string{"from": "range can be at most 366 days"})
	}
	opening, err := s.repo.StockBefore(ctx, sc, from)
	if err != nil {
		return nil, err
	}
	moves, err := s.repo.Movements(ctx, sc, from, to)
	if err != nil {
		return nil, err
	}
	byDay := make(map[civil.Date]domain.DayMovement, len(moves))
	for _, m := range moves {
		byDay[m.Date] = m
	}
	out := &domain.Daily{From: from, To: to, Opening: opening, Days: make([]domain.DayTotals, 0, from.DaysUntil(to)+1)}
	bal := opening
	for d := from; !d.After(to); d = d.AddDays(1) {
		m := byDay[d]
		bal += m.In - m.Out
		out.Days = append(out.Days, domain.DayTotals{Date: d, In: m.In, Out: m.Out, Closing: bal})
	}
	out.Closing = bal
	return out, nil
}

// OnDay returns stock at the end of day, with that day's movement, grouped.
func (s *Service) OnDay(ctx context.Context, sc domain.SummaryScope, day civil.Date, g domain.GroupBy) ([]domain.SummaryRow, error) {
	if day.After(s.clock.Today()) {
		return nil, domain.Validation("invalid date", map[string]string{"date": "cannot be in the future"})
	}
	if g == domain.ByColumn {
		return nil, domain.Validation("invalid group_by", map[string]string{"group_by": "must be item, type or box"})
	}
	g, err := checkGroup(g)
	if err != nil {
		return nil, err
	}
	return s.repo.OnDay(ctx, sc, day, g)
}

// Current returns current stock grouped.
func (s *Service) Current(ctx context.Context, sc domain.SummaryScope, g domain.GroupBy) ([]domain.SummaryRow, error) {
	g, err := checkGroup(g)
	if err != nil {
		return nil, err
	}
	return s.repo.Current(ctx, sc, g)
}

// Storage returns what each box holds.
func (s *Service) Storage(ctx context.Context) ([]domain.ColumnStock, error) {
	return s.repo.Storage(ctx)
}

func checkGroup(g domain.GroupBy) (domain.GroupBy, error) {
	switch g {
	case "":
		return domain.ByType, nil
	case domain.ByItem, domain.ByType, domain.ByBox, domain.ByColumn:
		return g, nil
	}
	return "", domain.Validation("invalid group_by", map[string]string{"group_by": "must be item, type, box or column"})
}
