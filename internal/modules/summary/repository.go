package summary

import (
	"context"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/pkg/civil"
)

// Repository runs the summary queries. internal/repository/postgres implements it.
type Repository interface {
	StockBefore(ctx context.Context, s domain.SummaryScope, day civil.Date) (int64, error)
	Movements(ctx context.Context, s domain.SummaryScope, from, to civil.Date) ([]domain.DayMovement, error)
	OnDay(ctx context.Context, s domain.SummaryScope, day civil.Date, g domain.GroupBy) ([]domain.SummaryRow, error)
	Current(ctx context.Context, s domain.SummaryScope, g domain.GroupBy) ([]domain.SummaryRow, error)
	Storage(ctx context.Context) ([]domain.ColumnStock, error)
}
