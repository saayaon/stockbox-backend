// Package catalogue manages items (such as "Dye") and their types (such as "A", "B").
// Items and types are deactivated, never deleted, so old entries keep their meaning.
package catalogue

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
)

// Service holds the catalogue rules.
type Service struct {
	repo  Repository
	tx    database.TxRunner
	audit domain.AuditRecorder
}

// NewService builds a Service.
func NewService(repo Repository, tx database.TxRunner, rec domain.AuditRecorder) *Service {
	return &Service{repo: repo, tx: tx, audit: rec}
}

// List returns the catalogue. Only admins may ask for inactive entries.
func (s *Service) List(ctx context.Context, includeInactive bool) ([]domain.Item, error) {
	return s.repo.ListItems(ctx, includeInactive)
}

// CreateItem adds an item.
func (s *Service) CreateItem(ctx context.Context, actor int64, in ItemInput) (*domain.Item, error) {
	it := &domain.Item{Unit: "pcs", Types: []domain.ItemType{}}
	if in.Name == nil {
		return nil, domain.Validation("invalid item", map[string]string{"name": "is required"})
	}
	if err := applyItem(it, in); err != nil {
		return nil, err
	}
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repo.CreateItem(ctx, it); err != nil {
			return mapUnique(err, "an item with this name already exists")
		}
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: actor, Action: "item.create", Entity: "item", EntityID: itoa(it.ID), After: it})
	})
	return it, err
}

// UpdateItem changes an item. Deactivating an item that still holds stock needs force.
func (s *Service) UpdateItem(ctx context.Context, actor, id int64, in ItemInput, force bool) (*domain.Item, error) {
	var out *domain.Item
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		it, err := s.repo.GetItemForUpdate(ctx, id)
		if err != nil {
			return mapNotFound(err)
		}
		before := *it
		if err := applyItem(it, in); err != nil {
			return err
		}
		if before.Active && !it.Active && !force {
			stock, err := s.repo.StockOfItem(ctx, id)
			if err != nil {
				return err
			}
			if stock > 0 {
				return domain.Conflict("item still has stock; pass force=true to deactivate it anyway").
					WithDetails(map[string]any{"stock": stock})
			}
		}
		if err := s.repo.UpdateItem(ctx, it); err != nil {
			return mapUnique(err, "an item with this name already exists")
		}
		out = it
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: actor, Action: "item.update", Entity: "item", EntityID: itoa(id), Before: before, After: it})
	})
	return out, err
}

// CreateType adds a type to an active item.
func (s *Service) CreateType(ctx context.Context, actor, itemID int64, in TypeInput) (*domain.ItemType, error) {
	if in.Name == nil {
		return nil, domain.Validation("invalid item type", map[string]string{"name": "is required"})
	}
	t := &domain.ItemType{ItemID: itemID}
	if err := applyType(t, in); err != nil {
		return nil, err
	}
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		it, err := s.repo.GetItemForUpdate(ctx, itemID)
		if err != nil {
			return mapNotFound(err)
		}
		if !it.Active {
			return domain.InactiveReference("item is inactive")
		}
		if err := s.repo.CreateType(ctx, t); err != nil {
			return mapUnique(err, "this item already has a type with that name")
		}
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: actor, Action: "item_type.create", Entity: "item_type", EntityID: itoa(t.ID), After: t})
	})
	return t, err
}

// UpdateType changes a type. Deactivating a type that holds stock needs force.
func (s *Service) UpdateType(ctx context.Context, actor, id int64, in TypeInput, force bool) (*domain.ItemType, error) {
	var out *domain.ItemType
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		t, err := s.repo.GetTypeForUpdate(ctx, id)
		if err != nil {
			return mapNotFound(err)
		}
		before := *t
		if err := applyType(t, in); err != nil {
			return err
		}
		if before.Active && !t.Active && !force {
			stock, err := s.repo.StockOfType(ctx, id)
			if err != nil {
				return err
			}
			if stock > 0 {
				return domain.Conflict("item type still has stock; pass force=true to deactivate it anyway").
					WithDetails(map[string]any{"stock": stock})
			}
		}
		if err := s.repo.UpdateType(ctx, t); err != nil {
			return mapUnique(err, "this item already has a type with that name")
		}
		out = t
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: actor, Action: "item_type.update", Entity: "item_type", EntityID: itoa(id), Before: before, After: t})
	})
	return out, err
}

func applyItem(it *domain.Item, in ItemInput) error {
	fields := map[string]string{}
	if in.Name != nil {
		if v, msg := cleanText(*in.Name, 80); msg != "" {
			fields["name"] = msg
		} else {
			it.Name = v
		}
	}
	if in.Unit != nil {
		if v, msg := cleanText(*in.Unit, 20); msg != "" {
			fields["unit"] = msg
		} else {
			it.Unit = v
		}
	}
	if in.Active != nil {
		it.Active = *in.Active
	}
	if len(fields) > 0 {
		return domain.Validation("invalid item", fields)
	}
	return nil
}

func applyType(t *domain.ItemType, in TypeInput) error {
	if in.Name != nil {
		v, msg := cleanText(*in.Name, 80)
		if msg != "" {
			return domain.Validation("invalid item type", map[string]string{"name": msg})
		}
		t.Name = v
	}
	if in.Active != nil {
		t.Active = *in.Active
	}
	return nil
}

func cleanText(raw string, max int) (string, string) {
	v := strings.Join(strings.Fields(raw), " ")
	switch n := utf8.RuneCountInString(v); {
	case n == 0:
		return "", "is required"
	case n > max:
		return "", "must be at most " + strconv.Itoa(max) + " characters"
	}
	return v, ""
}

func mapUnique(err error, msg string) error {
	if database.IsUniqueViolation(err) {
		return domain.Conflict(msg)
	}
	return err
}

func mapNotFound(err error) error {
	var nf domain.NotFoundError
	if errors.As(err, &nf) {
		return domain.NotFound(nf.Entity)
	}
	return err
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
