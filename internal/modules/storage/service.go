// Package storage manages the storage layout: columns, each with numbered rows. Each
// (column, row) is a box with a code such as "A-R3". Boxes are deactivated, never deleted.
package storage

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
)

// MaxRowsPerRequest caps how many rows one request may add.
const MaxRowsPerRequest = 100

var codePattern = regexp.MustCompile(`^[A-Z0-9]{1,10}$`)

// Service holds the layout rules.
type Service struct {
	repo  Repository
	tx    database.TxRunner
	audit domain.AuditRecorder
}

// NewService builds a Service.
func NewService(repo Repository, tx database.TxRunner, rec domain.AuditRecorder) *Service {
	return &Service{repo: repo, tx: tx, audit: rec}
}

// List returns the layout.
func (s *Service) List(ctx context.Context, includeInactive bool) ([]domain.Column, error) {
	return s.repo.List(ctx, includeInactive)
}

// CreateColumn adds a column, optionally with rows.
func (s *Service) CreateColumn(ctx context.Context, actor int64, in ColumnInput) (*domain.Column, error) {
	if in.Code == nil {
		return nil, domain.Validation("invalid column", map[string]string{"code": "is required"})
	}
	c := &domain.Column{Boxes: []domain.Box{}}
	if err := applyColumn(c, in); err != nil {
		return nil, err
	}
	if c.Name == "" {
		c.Name = c.Code
	}
	rows := 0
	if in.Rows != nil {
		rows = *in.Rows
		if rows < 0 || rows > MaxRowsPerRequest {
			return nil, domain.Validation("invalid column", map[string]string{"rows": "must be between 0 and 100"})
		}
	}
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if in.Position == nil {
			p, err := s.repo.NextPosition(ctx)
			if err != nil {
				return err
			}
			c.Position = p
		}
		if err := s.repo.CreateColumn(ctx, c); err != nil {
			return mapUnique(err, "a column with this code already exists")
		}
		boxes, err := s.addRows(ctx, c, 0, rows)
		if err != nil {
			return err
		}
		c.Boxes = boxes
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: actor, Action: "storage_column.create", Entity: "storage_column", EntityID: itoa(c.ID), After: c})
	})
	return c, err
}

// UpdateColumn changes a column. A new code renames all its boxes. Deactivating a column
// deactivates its boxes and needs them all to be empty.
func (s *Service) UpdateColumn(ctx context.Context, actor, id int64, in ColumnInput) (*domain.Column, error) {
	if in.Rows != nil {
		return nil, domain.Validation("invalid column", map[string]string{"rows": "use POST /admin/storage/columns/{id}/rows to add rows"})
	}
	var out *domain.Column
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		c, err := s.repo.GetColumnForUpdate(ctx, id)
		if err != nil {
			return mapNotFound(err)
		}
		before := *c
		if err := applyColumn(c, in); err != nil {
			return err
		}
		if before.Active && !c.Active {
			stock, err := s.repo.StockInColumn(ctx, id)
			if err != nil {
				return err
			}
			if stock > 0 {
				return domain.Conflict("column still holds stock; empty its boxes first").WithDetails(map[string]any{"stock": stock})
			}
		}
		if err := s.repo.UpdateColumn(ctx, c); err != nil {
			return mapUnique(err, "a column with this code already exists")
		}
		if c.Code != before.Code {
			if err := s.repo.RecodeBoxes(ctx, id, c.Code); err != nil {
				return mapUnique(err, "renaming would clash with an existing box code")
			}
		}
		if c.Active != before.Active {
			if err := s.repo.SetColumnBoxesActive(ctx, id, c.Active); err != nil {
				return err
			}
		}
		out = c
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: actor, Action: "storage_column.update", Entity: "storage_column", EntityID: itoa(id), Before: before, After: c})
	})
	return out, err
}

// AddRows appends count rows to an active column.
func (s *Service) AddRows(ctx context.Context, actor, columnID int64, count int) ([]domain.Box, error) {
	if count < 1 || count > MaxRowsPerRequest {
		return nil, domain.Validation("invalid row count", map[string]string{"count": "must be between 1 and 100"})
	}
	var out []domain.Box
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		c, err := s.repo.GetColumnForUpdate(ctx, columnID)
		if err != nil {
			return mapNotFound(err)
		}
		if !c.Active {
			return domain.InactiveReference("column is inactive")
		}
		last, err := s.repo.MaxRow(ctx, columnID)
		if err != nil {
			return err
		}
		out, err = s.addRows(ctx, c, last, count)
		if err != nil {
			return err
		}
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: actor, Action: "storage_column.add_rows", Entity: "storage_column",
			EntityID: itoa(columnID), After: map[string]any{"from_row": last + 1, "count": count}})
	})
	return out, err
}

// UpdateBox (de)activates a box. A box holding stock cannot be deactivated, and a box in
// an inactive column cannot be activated.
func (s *Service) UpdateBox(ctx context.Context, actor, id int64, in BoxInput) (*domain.Box, error) {
	var out *domain.Box
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		b, err := s.repo.GetBoxForUpdate(ctx, id)
		if err != nil {
			return mapNotFound(err)
		}
		before := *b
		if in.Active != nil {
			b.Active = *in.Active
		}
		if before.Active && !b.Active {
			stock, err := s.repo.StockInBox(ctx, id)
			if err != nil {
				return err
			}
			if stock > 0 {
				return domain.Conflict("box still holds stock; move it out first").WithDetails(map[string]any{"stock": stock})
			}
		}
		if !before.Active && b.Active {
			c, err := s.repo.GetColumnForUpdate(ctx, b.ColumnID)
			if err != nil {
				return err
			}
			if !c.Active {
				return domain.InactiveReference("column is inactive; activate it first")
			}
		}
		if err := s.repo.UpdateBox(ctx, b); err != nil {
			return err
		}
		out = b
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: actor, Action: "storage_box.update", Entity: "storage_box", EntityID: itoa(id), Before: before, After: b})
	})
	return out, err
}

func (s *Service) addRows(ctx context.Context, c *domain.Column, after, count int) ([]domain.Box, error) {
	boxes := make([]domain.Box, 0, count)
	for i := 1; i <= count; i++ {
		b := domain.Box{ColumnID: c.ID, RowNo: after + i, Code: domain.BoxCode(c.Code, after+i)}
		if err := s.repo.CreateBox(ctx, &b); err != nil {
			return nil, mapUnique(err, "box code already exists")
		}
		boxes = append(boxes, b)
	}
	return boxes, nil
}

func applyColumn(c *domain.Column, in ColumnInput) error {
	fields := map[string]string{}
	if in.Code != nil {
		code := strings.ToUpper(strings.TrimSpace(*in.Code))
		if !codePattern.MatchString(code) {
			fields["code"] = "must be 1-10 letters or digits"
		}
		c.Code = code
	}
	if in.Name != nil {
		name := strings.Join(strings.Fields(*in.Name), " ")
		if n := utf8.RuneCountInString(name); n == 0 || n > 80 {
			fields["name"] = "must be 1-80 characters"
		}
		c.Name = name
	}
	if in.Position != nil {
		if *in.Position < 0 {
			fields["position"] = "must not be negative"
		}
		c.Position = *in.Position
	}
	if in.Active != nil {
		c.Active = *in.Active
	}
	if len(fields) > 0 {
		return domain.Validation("invalid column", fields)
	}
	return nil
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
