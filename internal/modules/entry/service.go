// Package entry records stock movements. Entries form an append-only ledger (edits and
// deletes are kept for audit); stock_balances holds the current quantity per item type and
// box, maintained in the same transaction. Stock may never go below zero on any day.
package entry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
	"github.com/saayaon/stockbox-backend/pkg/civil"
	"github.com/saayaon/stockbox-backend/pkg/paging"
)

// Limits on entries.
const (
	MaxQuantity   = 1_000_000
	MaxNoteLength = 500
)

// Rules are the configurable entry rules.
type Rules struct {
	// UserBackdateDays is how many days before today a USER may date an entry.
	UserBackdateDays int
	MaxBatch         int
}

// Service holds the entry rules.
type Service struct {
	repo  Repository
	tx    database.TxRunner
	audit domain.AuditRecorder
	clock civil.Clock
	rules Rules
}

// NewService builds a Service.
func NewService(repo Repository, tx database.TxRunner, rec domain.AuditRecorder, clock civil.Clock, rules Rules) *Service {
	return &Service{repo: repo, tx: tx, audit: rec, clock: clock, rules: rules}
}

// Create records one entry. Repeating a request with the same client_request_id returns
// the entry from the first time instead of adding another.
func (s *Service) Create(ctx context.Context, p domain.Principal, in CreateInput) (*CreateResult, error) {
	res, err := s.CreateBatch(ctx, p, []CreateInput{in})
	if err != nil {
		return nil, err
	}
	return &res[0], nil
}

// CreateBatch records up to MaxBatch entries together: either all are saved or none.
func (s *Service) CreateBatch(ctx context.Context, p domain.Principal, ins []CreateInput) ([]CreateResult, error) {
	res, err := s.createBatch(ctx, p, ins)
	if errors.Is(err, errReplayRace) {
		// The same request arrived twice at once and the other copy won. Trying again
		// finds its entries and returns them.
		res, err = s.createBatch(ctx, p, ins)
	}
	if errors.Is(err, errReplayRace) {
		return nil, domain.Conflict("the same entries are being saved by another request; try again")
	}
	return res, err
}

func (s *Service) createBatch(ctx context.Context, p domain.Principal, ins []CreateInput) ([]CreateResult, error) {
	if len(ins) == 0 || len(ins) > s.rules.MaxBatch {
		return nil, domain.Validation(fmt.Sprintf("send between 1 and %d entries", s.rules.MaxBatch), nil)
	}
	today := s.clock.Today()
	var problems []map[string]any
	seen := map[uuid.UUID]bool{}
	for i := range ins {
		if ins[i].EntryDate.IsZero() {
			ins[i].EntryDate = today
		}
		if ins[i].Note != nil {
			n := strings.TrimSpace(*ins[i].Note)
			ins[i].Note = &n
			if n == "" {
				ins[i].Note = nil
			}
		}
		fields := s.validateNew(p, ins[i], today)
		if ins[i].ClientRequestID != uuid.Nil && seen[ins[i].ClientRequestID] {
			fields["client_request_id"] = "is repeated in this batch"
		}
		seen[ins[i].ClientRequestID] = true
		if len(fields) > 0 {
			problems = append(problems, map[string]any{"index": i, "fields": fields})
		}
	}
	if len(problems) > 0 {
		return nil, domain.Validation("some entries are invalid", nil).WithDetails(map[string]any{"entries": problems})
	}

	results := make([]CreateResult, len(ins))
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		ids := make([]uuid.UUID, len(ins))
		for i, in := range ins {
			ids[i] = in.ClientRequestID
		}
		existing, err := s.repo.FindByClientIDs(ctx, ids)
		if err != nil {
			return err
		}
		var fresh []int
		for i, in := range ins {
			if e, ok := existing[in.ClientRequestID]; ok {
				if e.CreatedBy != p.UserID {
					return domain.Conflict("client_request_id is already used by another entry").
						WithDetails(map[string]any{"index": i})
				}
				results[i].Entry = &domain.EntryView{Entry: *e}
				continue
			}
			fresh = append(fresh, i)
		}
		if len(fresh) == 0 {
			return nil
		}
		if err := s.checkRefs(ctx, ins, fresh); err != nil {
			return err
		}

		pairs := make([]domain.BalancePair, 0, len(fresh))
		earliest := map[domain.BalancePair]civil.Date{}
		for _, i := range fresh {
			pr := domain.BalancePair{ItemTypeID: ins[i].ItemTypeID, BoxID: ins[i].BoxID}
			pairs = append(pairs, pr)
			if d, ok := earliest[pr]; !ok || ins[i].EntryDate.Before(d) {
				earliest[pr] = ins[i].EntryDate
			}
		}
		if err := s.repo.LockBalances(ctx, pairs); err != nil {
			return err
		}
		for _, i := range fresh {
			in := ins[i]
			e := &domain.Entry{ID: uuid.New(), EntryDate: in.EntryDate, ItemTypeID: in.ItemTypeID, BoxID: in.BoxID,
				Direction: in.Direction, Quantity: in.Quantity, Note: in.Note, ClientRequestID: in.ClientRequestID, CreatedBy: p.UserID}
			if err := s.repo.Insert(ctx, e); err != nil {
				if database.IsUniqueViolation(err) {
					return errReplayRace
				}
				return err
			}
			results[i] = CreateResult{Entry: &domain.EntryView{Entry: *e}, Created: true}
		}
		if err := s.settle(ctx, earliest); err != nil {
			return err
		}
		for _, i := range fresh {
			v, err := s.repo.Get(ctx, results[i].Entry.ID)
			if err != nil {
				return err
			}
			results[i].Entry = v
			if err := s.audit.Record(ctx, domain.AuditEvent{ActorID: p.UserID, Action: "entry.create", Entity: "entry",
				EntityID: v.ID.String(), After: v.Entry}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Replayed entries are returned with names too.
	for i := range results {
		if !results[i].Created {
			v, err := s.repo.Get(ctx, results[i].Entry.ID)
			if err != nil {
				return nil, err
			}
			results[i].Entry = v
		}
	}
	return results, nil
}

var errReplayRace = errors.New("concurrent replay")

// Update changes an entry. Users may change only their own entries made today.
func (s *Service) Update(ctx context.Context, p domain.Principal, id uuid.UUID, in UpdateInput) (*domain.EntryView, error) {
	var out *domain.EntryView
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		e, err := s.loadEditable(ctx, p, id)
		if err != nil {
			return err
		}
		before := *e
		if in.EntryDate != nil {
			e.EntryDate = *in.EntryDate
		}
		if in.ItemTypeID != nil {
			e.ItemTypeID = *in.ItemTypeID
		}
		if in.BoxID != nil {
			e.BoxID = *in.BoxID
		}
		if in.Direction != nil {
			e.Direction = *in.Direction
		}
		if in.Quantity != nil {
			e.Quantity = *in.Quantity
		}
		if in.Note != nil {
			n := strings.TrimSpace(*in.Note)
			e.Note = &n
			if n == "" {
				e.Note = nil
			}
		}
		today := s.clock.Today()
		ci := CreateInput{ClientRequestID: e.ClientRequestID, EntryDate: e.EntryDate, ItemTypeID: e.ItemTypeID,
			BoxID: e.BoxID, Direction: e.Direction, Quantity: e.Quantity, Note: e.Note}
		if fields := s.validateNew(p, ci, today); len(fields) > 0 {
			return domain.Validation("invalid entry", fields)
		}
		oldPair, newPair := domain.BalancePair{ItemTypeID: before.ItemTypeID, BoxID: before.BoxID}, domain.BalancePair{ItemTypeID: e.ItemTypeID, BoxID: e.BoxID}
		if newPair != oldPair {
			if err := s.checkRefs(ctx, []CreateInput{ci}, []int{0}); err != nil {
				return err
			}
		}
		if err := s.repo.LockBalances(ctx, []domain.BalancePair{oldPair, newPair}); err != nil {
			return err
		}
		now := s.clock.Now()
		e.UpdatedBy, e.UpdatedAt = &p.UserID, &now
		if err := s.repo.Update(ctx, e); err != nil {
			return err
		}
		from := before.EntryDate
		if e.EntryDate.Before(from) {
			from = e.EntryDate
		}
		if err := s.settle(ctx, map[domain.BalancePair]civil.Date{oldPair: from, newPair: from}); err != nil {
			return err
		}
		if out, err = s.repo.Get(ctx, id); err != nil {
			return err
		}
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: p.UserID, Action: "entry.update", Entity: "entry",
			EntityID: id.String(), Before: before, After: out.Entry})
	})
	return out, err
}

// Delete removes an entry (it stays in the ledger, marked deleted). Users may delete only
// their own entries made today.
func (s *Service) Delete(ctx context.Context, p domain.Principal, id uuid.UUID) error {
	return s.tx.WithinTx(ctx, func(ctx context.Context) error {
		e, err := s.loadEditable(ctx, p, id)
		if err != nil {
			return err
		}
		pair := domain.BalancePair{ItemTypeID: e.ItemTypeID, BoxID: e.BoxID}
		if err := s.repo.LockBalances(ctx, []domain.BalancePair{pair}); err != nil {
			return err
		}
		if err := s.repo.SoftDelete(ctx, id, p.UserID, s.clock.Now()); err != nil {
			return err
		}
		if err := s.settle(ctx, map[domain.BalancePair]civil.Date{pair: e.EntryDate}); err != nil {
			return err
		}
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: p.UserID, Action: "entry.delete", Entity: "entry",
			EntityID: id.String(), Before: e})
	})
}

// Get returns one entry. Deleted entries are visible to admins only.
func (s *Service) Get(ctx context.Context, p domain.Principal, id uuid.UUID) (*domain.EntryView, error) {
	v, err := s.repo.Get(ctx, id)
	if errors.Is(err, domain.ErrEntryNotFound) || (err == nil && v.DeletedAt != nil && !p.IsAdmin()) {
		return nil, domain.NotFound("entry")
	}
	return v, err
}

// List returns entries newest first. Deleted entries are listed for admins only.
func (s *Service) List(ctx context.Context, p domain.Principal, f domain.EntryFilter) (paging.Page[domain.EntryView], error) {
	if f.Direction != "" && !f.Direction.Valid() {
		return paging.Page[domain.EntryView]{}, domain.Validation("invalid direction", map[string]string{"direction": "must be IN or OUT"})
	}
	if !f.From.IsZero() && !f.To.IsZero() && f.To.Before(f.From) {
		return paging.Page[domain.EntryView]{}, domain.Validation("invalid range", map[string]string{"to": "must not be before from"})
	}
	f.IncludeDeleted = f.IncludeDeleted && p.IsAdmin()
	rows, err := s.repo.List(ctx, f)
	if err != nil {
		return paging.Page[domain.EntryView]{}, err
	}
	return paging.Build(rows, f.Page.Limit, func(v domain.EntryView) paging.Cursor {
		return paging.Cursor{At: v.CreatedAt, ID: v.ID.String()}
	}), nil
}

func (s *Service) loadEditable(ctx context.Context, p domain.Principal, id uuid.UUID) (*domain.Entry, error) {
	e, err := s.repo.GetForUpdate(ctx, id)
	if errors.Is(err, domain.ErrEntryNotFound) {
		return nil, domain.NotFound("entry")
	}
	if err != nil {
		return nil, err
	}
	if e.DeletedAt != nil {
		if p.IsAdmin() {
			return nil, domain.Conflict("entry is already deleted")
		}
		return nil, domain.NotFound("entry")
	}
	if !p.IsAdmin() {
		if e.CreatedBy != p.UserID {
			return nil, domain.Forbidden("you can change only your own entries")
		}
		if s.clock.DateOf(e.CreatedAt) != s.clock.Today() {
			return nil, domain.Forbidden("you can change an entry only on the day you made it; ask an admin")
		}
	}
	return e, nil
}

func (s *Service) validateNew(p domain.Principal, in CreateInput, today civil.Date) map[string]string {
	fields := map[string]string{}
	if in.ClientRequestID == uuid.Nil {
		fields["client_request_id"] = "is required (a UUID made by the app)"
	}
	if in.ItemTypeID <= 0 {
		fields["item_type_id"] = "is required"
	}
	if in.BoxID <= 0 {
		fields["box_id"] = "is required"
	}
	if !in.Direction.Valid() {
		fields["direction"] = "must be IN or OUT"
	}
	if in.Quantity < 1 || in.Quantity > MaxQuantity {
		fields["quantity"] = fmt.Sprintf("must be between 1 and %d", MaxQuantity)
	}
	if in.Note != nil && utf8.RuneCountInString(*in.Note) > MaxNoteLength {
		fields["note"] = fmt.Sprintf("must be at most %d characters", MaxNoteLength)
	}
	switch {
	case in.EntryDate.After(today):
		fields["entry_date"] = "cannot be in the future"
	case !p.IsAdmin() && in.EntryDate.Before(today.AddDays(-s.rules.UserBackdateDays)):
		fields["entry_date"] = fmt.Sprintf("can be at most %d day(s) ago; ask an admin for older entries", s.rules.UserBackdateDays)
	}
	return fields
}

func (s *Service) checkRefs(ctx context.Context, ins []CreateInput, idx []int) error {
	var typeIDs, boxIDs []int64
	for _, i := range idx {
		typeIDs = append(typeIDs, ins[i].ItemTypeID)
		boxIDs = append(boxIDs, ins[i].BoxID)
	}
	types, err := s.repo.TypeStates(ctx, typeIDs)
	if err != nil {
		return err
	}
	boxes, err := s.repo.BoxStates(ctx, boxIDs)
	if err != nil {
		return err
	}
	for _, i := range idx {
		in := ins[i]
		detail := map[string]any{"index": i}
		switch t, b := types[in.ItemTypeID], boxes[in.BoxID]; {
		case !t.Exists:
			return domain.Validation("item type does not exist", map[string]string{"item_type_id": "not found"}).WithDetails(detail)
		case !b.Exists:
			return domain.Validation("box does not exist", map[string]string{"box_id": "not found"}).WithDetails(detail)
		case !t.Active:
			return domain.InactiveReference("item type or its item is inactive").WithDetails(detail)
		case !b.Active:
			return domain.InactiveReference("box or its column is inactive").WithDetails(detail)
		}
	}
	return nil
}

// settle checks no balance goes negative from the given dates and updates the balances.
func (s *Service) settle(ctx context.Context, from map[domain.BalancePair]civil.Date) error {
	for pr, d := range from {
		short, err := s.repo.FirstShortfall(ctx, pr, d)
		if err != nil {
			return err
		}
		if short != nil {
			return domain.NewError(http.StatusConflict, domain.CodeInsufficientStock,
				fmt.Sprintf("not enough stock: this would leave %d on %s", short.Balance, short.Date)).
				WithDetails(map[string]any{"item_type_id": pr.ItemTypeID, "box_id": pr.BoxID,
					"date": short.Date, "shortfall": -short.Balance})
		}
		if err := s.repo.RecomputeBalance(ctx, pr); err != nil {
			return err
		}
	}
	return nil
}
