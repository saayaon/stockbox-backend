// Package user manages accounts: admins create users with a temporary password, change
// their role or status, and reset their password.
package user

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
	"github.com/saayaon/stockbox-backend/internal/platform/security"
	"github.com/saayaon/stockbox-backend/pkg/phone"
)

func roleOf(s string) domain.Role { return domain.Role(s) }

// Service holds the account rules.
type Service struct {
	repo       Repository
	tx         database.TxRunner
	hasher     security.PasswordHasher
	audit      domain.AuditRecorder
	sessions   SessionRevoker
	now        func() time.Time
	tempPwdLen int
}

// NewService builds a Service.
func NewService(repo Repository, tx database.TxRunner, hasher security.PasswordHasher, rec domain.AuditRecorder,
	sessions SessionRevoker, now func() time.Time, tempPwdLen int) *Service {
	return &Service{repo: repo, tx: tx, hasher: hasher, audit: rec, sessions: sessions, now: now, tempPwdLen: tempPwdLen}
}

// Create adds a user. actorID is 0 for the bootstrap command.
func (s *Service) Create(ctx context.Context, actorID int64, in CreateInput) (*Created, error) {
	fields := map[string]string{}
	e164, err := phone.Normalize(in.Phone)
	if err != nil {
		fields["phone"] = "is not a valid phone number"
	}
	name, msg := cleanName(in.Name)
	if msg != "" {
		fields["name"] = msg
	}
	if in.Role == "" {
		in.Role = domain.RoleUser
	}
	if !in.Role.Valid() {
		fields["role"] = "must be ADMIN or USER"
	}
	if len(fields) > 0 {
		return nil, domain.Validation("invalid user", fields)
	}

	temp, err := security.TemporaryPassword(s.tempPwdLen)
	if err != nil {
		return nil, domain.Internal(err)
	}
	hash, err := s.hasher.Hash(temp)
	if err != nil {
		return nil, domain.Internal(err)
	}
	u := &domain.User{Phone: e164, Name: name, Role: in.Role, Status: domain.StatusActive, PasswordHash: hash, MustChangePassword: true}
	if actorID > 0 {
		u.CreatedBy = &actorID
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repo.Create(ctx, u); err != nil {
			if database.IsUniqueViolation(err) {
				return domain.Conflict("a user with this phone number already exists")
			}
			return err
		}
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: actorID, Action: "user.create", Entity: "user",
			EntityID: strconv.FormatInt(u.ID, 10), After: u})
	})
	if err != nil {
		return nil, err
	}
	return &Created{User: u, TemporaryPassword: temp}, nil
}

// Get returns a user.
func (s *Service) Get(ctx context.Context, id int64) (*domain.User, error) {
	u, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, domain.ErrUserNotFound) {
		return nil, domain.NotFound("user")
	}
	return u, err
}

// List returns users.
func (s *Service) List(ctx context.Context, f domain.UserFilter) ([]domain.User, error) {
	if f.Role != "" && !f.Role.Valid() {
		return nil, domain.Validation("invalid role filter", map[string]string{"role": "must be ADMIN or USER"})
	}
	if f.Status != "" && !f.Status.Valid() {
		return nil, domain.Validation("invalid status filter", map[string]string{"status": "must be ACTIVE or DISABLED"})
	}
	return s.repo.List(ctx, f)
}

// Update changes a user's name, role or status. Disabling or demoting a user ends their
// sessions. Nobody may disable or demote themselves, and the last active admin stays.
func (s *Service) Update(ctx context.Context, actorID, id int64, in UpdateInput) (*domain.User, error) {
	fields := map[string]string{}
	var name string
	if in.Name != nil {
		var msg string
		if name, msg = cleanName(*in.Name); msg != "" {
			fields["name"] = msg
		}
	}
	if in.Role != nil && !in.Role.Valid() {
		fields["role"] = "must be ADMIN or USER"
	}
	if in.Status != nil && !in.Status.Valid() {
		fields["status"] = "must be ACTIVE or DISABLED"
	}
	if len(fields) > 0 {
		return nil, domain.Validation("invalid update", fields)
	}

	var out *domain.User
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		u, err := s.repo.GetByIDForUpdate(ctx, id)
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.NotFound("user")
		}
		if err != nil {
			return err
		}
		before := *u
		if in.Name != nil {
			u.Name = name
		}
		if in.Role != nil {
			u.Role = *in.Role
		}
		if in.Status != nil {
			u.Status = *in.Status
		}
		losesAdmin := before.IsActiveAdmin() && !u.IsActiveAdmin()
		if losesAdmin && actorID == id {
			return domain.Conflict("you cannot disable or demote yourself")
		}
		if losesAdmin {
			admins, err := s.repo.LockActiveAdmins(ctx)
			if err != nil {
				return err
			}
			if len(admins) <= 1 {
				return domain.Conflict("cannot disable or demote the last active admin")
			}
		}
		if err := s.repo.UpdateProfile(ctx, u); err != nil {
			return err
		}
		if before.Role != u.Role || (before.IsActive() && !u.IsActive()) {
			if err := s.sessions.RevokeAllSessions(ctx, u.ID); err != nil {
				return err
			}
		}
		out = u
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: actorID, Action: "user.update", Entity: "user",
			EntityID: strconv.FormatInt(id, 10), Before: before, After: u})
	})
	return out, err
}

// ResetPassword gives the user a new temporary password, clears any lockout and ends
// their sessions. They must change it at next sign-in.
func (s *Service) ResetPassword(ctx context.Context, actorID, id int64) (*Created, error) {
	temp, err := security.TemporaryPassword(s.tempPwdLen)
	if err != nil {
		return nil, domain.Internal(err)
	}
	hash, err := s.hasher.Hash(temp)
	if err != nil {
		return nil, domain.Internal(err)
	}
	var out *domain.User
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		u, err := s.repo.GetByIDForUpdate(ctx, id)
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.NotFound("user")
		}
		if err != nil {
			return err
		}
		now := s.now()
		if err := s.repo.SetPassword(ctx, id, hash, true, now); err != nil {
			return err
		}
		if err := s.sessions.RevokeAllSessions(ctx, id); err != nil {
			return err
		}
		u.MustChangePassword, u.LockedUntil, u.PasswordChangedAt = true, nil, &now
		out = u
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: actorID, Action: "user.reset_password", Entity: "user",
			EntityID: strconv.FormatInt(id, 10)})
	})
	if err != nil {
		return nil, err
	}
	return &Created{User: out, TemporaryPassword: temp}, nil
}

func cleanName(raw string) (string, string) {
	name := strings.Join(strings.Fields(raw), " ")
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		return "", "is required"
	case n > 100:
		return "", "must be at most 100 characters"
	}
	return name, ""
}
