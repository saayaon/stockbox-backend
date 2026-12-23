package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
	"github.com/saayaon/stockbox-backend/pkg/paging"
)

// AuditRepository is the PostgreSQL audit log.
type AuditRepository struct{ db *database.DB }

// NewAuditRepository returns a repository on db.
func NewAuditRepository(db *database.DB) *AuditRepository { return &AuditRepository{db: db} }

// toJSON returns v as JSON text. It is passed as a string, not bytes, because with the
// simple query protocol (Supabase transaction pooler) bytes are sent as bytea.
func toJSON(v any) (*string, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	s := string(b)
	return &s, nil
}

// Record implements the audit recorder port.
func (s *AuditRepository) Record(ctx context.Context, e domain.AuditEvent) error {
	before, err := toJSON(e.Before)
	if err != nil {
		return fmt.Errorf("marshal audit before: %w", err)
	}
	after, err := toJSON(e.After)
	if err != nil {
		return fmt.Errorf("marshal audit after: %w", err)
	}
	var actor *int64
	if e.ActorID > 0 {
		actor = &e.ActorID
	}
	_, err = s.db.Q(ctx).Exec(ctx,
		`INSERT INTO audit_log (actor_id, action, entity, entity_id, before, after) VALUES ($1,$2,$3,$4,$5,$6)`,
		actor, e.Action, e.Entity, e.EntityID, before, after)
	if err != nil {
		return fmt.Errorf("insert audit: %w", err)
	}
	return nil
}

// List returns audit rows, newest first.
func (s *AuditRepository) List(ctx context.Context, f domain.AuditFilter) (paging.Page[domain.AuditRecord], error) {
	sql := `SELECT id, actor_id, action, entity, entity_id, before, after, at FROM audit_log WHERE TRUE`
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		sql += fmt.Sprintf(" AND "+cond, len(args))
	}
	if f.Entity != "" {
		add("entity = $%d", f.Entity)
	}
	if f.EntityID != "" {
		add("entity_id = $%d", f.EntityID)
	}
	if f.ActorID > 0 {
		add("actor_id = $%d", f.ActorID)
	}
	if c := f.Page.After; c != nil {
		id, err := strconv.ParseInt(c.ID, 10, 64)
		if err != nil {
			return paging.Page[domain.AuditRecord]{}, err
		}
		args = append(args, c.At, id)
		sql += fmt.Sprintf(" AND (at, id) < ($%d, $%d)", len(args)-1, len(args))
	}
	args = append(args, f.Page.Limit+1)
	sql += fmt.Sprintf(" ORDER BY at DESC, id DESC LIMIT $%d", len(args))

	rows, err := s.db.Q(ctx).Query(ctx, sql, args...)
	if err != nil {
		return paging.Page[domain.AuditRecord]{}, fmt.Errorf("list audit: %w", err)
	}
	defer rows.Close()
	var out []domain.AuditRecord
	for rows.Next() {
		var r domain.AuditRecord
		var before, after []byte
		if err := rows.Scan(&r.ID, &r.ActorID, &r.Action, &r.Entity, &r.EntityID, &before, &after, &r.At); err != nil {
			return paging.Page[domain.AuditRecord]{}, err
		}
		r.Before, r.After = before, after
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return paging.Page[domain.AuditRecord]{}, err
	}
	return paging.Build(out, f.Page.Limit, func(r domain.AuditRecord) paging.Cursor {
		return paging.Cursor{At: r.At, ID: strconv.FormatInt(r.ID, 10)}
	}), nil
}
