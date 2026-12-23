package entry

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/pkg/civil"
)

// Repository persists entries and balances. internal/repository/postgres implements it.
type Repository interface {
	FindByClientIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*domain.Entry, error)
	TypeStates(ctx context.Context, ids []int64) (map[int64]domain.RefState, error)
	BoxStates(ctx context.Context, ids []int64) (map[int64]domain.RefState, error)
	// LockBalances creates missing balance rows and locks all of them, in sorted order.
	LockBalances(ctx context.Context, pairs []domain.BalancePair) error
	Insert(ctx context.Context, e *domain.Entry) error
	GetForUpdate(ctx context.Context, id uuid.UUID) (*domain.Entry, error)
	Update(ctx context.Context, e *domain.Entry) error
	SoftDelete(ctx context.Context, id uuid.UUID, by int64, at time.Time) error
	// FirstShortfall returns the first day on or after from where the running balance of
	// pair is negative, or nil.
	FirstShortfall(ctx context.Context, p domain.BalancePair, from civil.Date) (*domain.Shortfall, error)
	RecomputeBalance(ctx context.Context, p domain.BalancePair) error
	Get(ctx context.Context, id uuid.UUID) (*domain.EntryView, error)
	List(ctx context.Context, f domain.EntryFilter) ([]domain.EntryView, error)
}
