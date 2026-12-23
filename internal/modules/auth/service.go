// Package auth signs users in with phone and password and issues tokens: a short-lived
// Ed25519 JWT access token and an opaque, rotating refresh token stored only as a hash.
package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/cache"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
	"github.com/saayaon/stockbox-backend/internal/platform/security"
	"github.com/saayaon/stockbox-backend/pkg/phone"
)

// hashToken returns the value stored for a refresh token; the token itself is never kept.
func hashToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// Settings are the auth limits from configuration.
type Settings struct {
	AccessTTL         time.Duration
	RefreshTTL        time.Duration
	PasswordChangeTTL time.Duration
	MaxFailedAttempts int
	LockoutDuration   time.Duration
	StatusCacheTTL    time.Duration
}

// Errors returned to clients.
var (
	errInvalidCredentials = domain.NewError(http.StatusUnauthorized, domain.CodeInvalidCredentials, "phone number or password is incorrect")
	errInvalidRefresh     = domain.Unauthenticated("refresh token is invalid or expired")
)

// Service implements sign-in, token refresh, sign-out and password change.
type Service struct {
	users  UserRepository
	tokens TokenRepository
	tx     database.TxRunner
	hasher security.PasswordHasher
	signer *security.TokenSigner
	audit  domain.AuditRecorder
	cfg    Settings
	now    func() time.Time
	cache  *cache.TTL[int64, *domain.User]
	// dummyHash is verified when the phone is unknown, so a wrong phone takes as long
	// as a wrong password and the response time does not reveal which numbers exist.
	dummyHash string
}

// NewService builds a Service.
func NewService(users UserRepository, tokens TokenRepository, tx database.TxRunner, hasher security.PasswordHasher,
	signer *security.TokenSigner, rec domain.AuditRecorder, cfg Settings, now func() time.Time) (*Service, error) {
	dummy, err := hasher.Hash("stockbox-timing-equaliser")
	if err != nil {
		return nil, err
	}
	s := &Service{users: users, tokens: tokens, tx: tx, hasher: hasher, signer: signer, audit: rec, cfg: cfg, now: now, dummyHash: dummy}
	s.cache = cache.NewTTL(cfg.StatusCacheTTL, now, users.GetByID)
	return s, nil
}

type loginOutcome int

const (
	outcomeOK loginOutcome = iota
	outcomeBadCredentials
	outcomeLocked
)

// Login checks the phone and password. Unknown phone, disabled account and wrong password
// all give the same error. Repeated failures lock the account for a while.
func (s *Service) Login(ctx context.Context, in LoginInput) (*LoginResult, error) {
	e164, err := phone.Normalize(in.Phone)
	if err != nil || in.Password == "" || len(in.Password) > security.MaxPasswordLength*4 {
		_, _ = s.hasher.Verify("x", s.dummyHash)
		return nil, errInvalidCredentials
	}

	var (
		outcome     loginOutcome
		lockedUntil time.Time
		u           *domain.User
	)
	// Failures are committed too, so the transaction returns nil and the outcome is
	// turned into an error afterwards.
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		u, err = s.users.GetByPhoneForUpdate(ctx, e164)
		if errors.Is(err, domain.ErrUserNotFound) {
			_, _ = s.hasher.Verify(in.Password, s.dummyHash)
			outcome = outcomeBadCredentials
			return nil
		}
		if err != nil {
			return err
		}
		now := s.now()
		if u.LockedUntil != nil && u.LockedUntil.After(now) {
			outcome, lockedUntil = outcomeLocked, *u.LockedUntil
			return nil
		}
		ok, err := s.hasher.Verify(in.Password, u.PasswordHash)
		if err != nil {
			return err
		}
		if !ok {
			outcome = outcomeBadCredentials
			failed := u.FailedAttempts + 1
			var until *time.Time
			if failed >= s.cfg.MaxFailedAttempts {
				t := now.Add(s.cfg.LockoutDuration)
				until, failed = &t, 0
			}
			return s.users.RecordLoginFailure(ctx, u.ID, failed, until)
		}
		if !u.IsActive() {
			outcome = outcomeBadCredentials
			return nil
		}
		u.LastLoginAt = &now
		return s.users.RecordLoginSuccess(ctx, u.ID, now)
	})
	if err != nil {
		return nil, err
	}
	switch outcome {
	case outcomeBadCredentials:
		return nil, errInvalidCredentials
	case outcomeLocked:
		return nil, domain.NewError(http.StatusLocked, domain.CodeAccountLocked, "too many failed attempts; try again later").
			WithDetails(map[string]any{"locked_until": lockedUntil, "retry_after_seconds": int(lockedUntil.Sub(s.now()).Seconds()) + 1})
	}

	if u.MustChangePassword {
		tok, exp, err := s.signer.Sign(u.ID, string(u.Role), string(domain.ScopePasswordChange), s.cfg.PasswordChangeTTL)
		if err != nil {
			return nil, domain.Internal(err)
		}
		return &LoginResult{PasswordChangeRequired: true, PasswordChangeToken: tok, PasswordChangeExpires: &exp, User: u}, nil
	}
	tokens, err := s.issue(ctx, u, deviceOf(in.DeviceID))
	if err != nil {
		return nil, err
	}
	return &LoginResult{Tokens: tokens, User: u}, nil
}

// Refresh rotates a refresh token. Presenting a token that was already rotated or revoked
// means it may have been stolen, so every session of that user is ended.
func (s *Service) Refresh(ctx context.Context, raw string) (*Tokens, error) {
	if raw == "" {
		return nil, errInvalidRefresh
	}
	var (
		out    *Tokens
		reused bool
	)
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		t, err := s.tokens.GetByHashForUpdate(ctx, hashToken(raw))
		if err != nil {
			return err
		}
		if t == nil {
			return errInvalidRefresh
		}
		now := s.now()
		if t.RevokedAt != nil {
			reused = true
			return s.tokens.RevokeAllForUser(ctx, t.UserID, now)
		}
		if !t.ExpiresAt.After(now) {
			return errInvalidRefresh
		}
		u, err := s.users.GetByID(ctx, t.UserID)
		if err != nil {
			return err
		}
		if !u.IsActive() {
			return errInvalidRefresh
		}
		if u.MustChangePassword {
			return domain.ErrPasswordChangeRequired
		}
		next, id, err := s.newSession(ctx, u, t.DeviceID)
		if err != nil {
			return err
		}
		out = next
		return s.tokens.MarkReplaced(ctx, t.ID, id, now)
	})
	if err != nil {
		return nil, err
	}
	if reused {
		return nil, errInvalidRefresh
	}
	return out, nil
}

// Logout revokes the caller's refresh token. Unknown tokens are ignored.
func (s *Service) Logout(ctx context.Context, userID int64, raw string) error {
	return s.tx.WithinTx(ctx, func(ctx context.Context) error {
		t, err := s.tokens.GetByHashForUpdate(ctx, hashToken(raw))
		if err != nil || t == nil || t.UserID != userID {
			return err
		}
		return s.tokens.Revoke(ctx, t.ID, s.now())
	})
}

// ChangePassword sets a new password, ends every other session and returns a new one.
func (s *Service) ChangePassword(ctx context.Context, p domain.Principal, in ChangePasswordInput) (*LoginResult, error) {
	var u *domain.User
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		u, err = s.users.GetByIDForUpdate(ctx, p.UserID)
		if err != nil {
			return err
		}
		if !u.IsActive() {
			return domain.Unauthenticated("account is disabled")
		}
		ok, err := s.hasher.Verify(in.CurrentPassword, u.PasswordHash)
		if err != nil {
			return err
		}
		if !ok {
			return errInvalidCredentials
		}
		if reason := security.CheckPassword(in.NewPassword, u.Phone); reason != "" {
			return domain.NewError(http.StatusBadRequest, domain.CodeWeakPassword, "new password "+reason)
		}
		if in.NewPassword == in.CurrentPassword {
			return domain.NewError(http.StatusBadRequest, domain.CodeWeakPassword, "new password must differ from the current one")
		}
		hash, err := s.hasher.Hash(in.NewPassword)
		if err != nil {
			return err
		}
		// Truncated to whole seconds so tokens issued right after it (iat is in seconds)
		// are not mistaken for older ones.
		now := s.now().Truncate(time.Second)
		if err := s.users.SetPassword(ctx, u.ID, hash, false, now); err != nil {
			return err
		}
		if err := s.tokens.RevokeAllForUser(ctx, u.ID, now); err != nil {
			return err
		}
		u.MustChangePassword, u.PasswordChangedAt = false, &now
		return s.audit.Record(ctx, domain.AuditEvent{ActorID: u.ID, Action: "user.change_password", Entity: "user", EntityID: itoa(u.ID)})
	})
	if err != nil {
		return nil, err
	}
	s.cache.Invalidate(u.ID)
	tokens, err := s.issue(ctx, u, deviceOf(in.DeviceID))
	if err != nil {
		return nil, err
	}
	return &LoginResult{Tokens: tokens, User: u}, nil
}

// Me returns the caller's account.
func (s *Service) Me(ctx context.Context, p domain.Principal) (*domain.User, error) {
	return s.users.GetByID(ctx, p.UserID)
}

// Authenticate verifies an access token and checks the account's current state. The role
// comes from the account, not the token, so a demotion applies without waiting for the
// token to expire.
func (s *Service) Authenticate(ctx context.Context, token string) (domain.Principal, error) {
	claims, err := s.signer.Verify(token)
	if err != nil {
		return domain.Principal{}, domain.Unauthenticated("access token is invalid or expired")
	}
	id, err := claims.UserID()
	if err != nil {
		return domain.Principal{}, domain.Unauthenticated("access token is invalid")
	}
	u, err := s.cache.Get(ctx, id)
	if errors.Is(err, domain.ErrUserNotFound) {
		return domain.Principal{}, domain.Unauthenticated("account no longer exists")
	}
	if err != nil {
		return domain.Principal{}, err
	}
	if !u.IsActive() {
		return domain.Principal{}, domain.Unauthenticated("account is disabled")
	}
	if u.PasswordChangedAt != nil && claims.IssuedAt != nil && claims.IssuedAt.Time.Before(u.PasswordChangedAt.Truncate(time.Second)) {
		return domain.Principal{}, domain.Unauthenticated("session ended because the password changed")
	}
	scope := domain.TokenScope(claims.Scope)
	if u.MustChangePassword {
		scope = domain.ScopePasswordChange
	}
	return domain.Principal{UserID: u.ID, Role: u.Role, Scope: scope}, nil
}

// RevokeAllSessions implements user.SessionRevoker.
func (s *Service) RevokeAllSessions(ctx context.Context, userID int64) error {
	s.cache.Invalidate(userID)
	return s.tokens.RevokeAllForUser(ctx, userID, s.now())
}

func (s *Service) issue(ctx context.Context, u *domain.User, device string) (*Tokens, error) {
	var out *Tokens
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		t, _, err := s.newSession(ctx, u, device)
		out = t
		return err
	})
	return out, err
}

func (s *Service) newSession(ctx context.Context, u *domain.User, device string) (*Tokens, uuid.UUID, error) {
	access, accessExp, err := s.signer.Sign(u.ID, string(u.Role), string(domain.ScopeAccess), s.cfg.AccessTTL)
	if err != nil {
		return nil, uuid.Nil, err
	}
	raw, err := security.RandomToken(32)
	if err != nil {
		return nil, uuid.Nil, err
	}
	rt := domain.RefreshToken{ID: uuid.New(), UserID: u.ID, DeviceID: device, ExpiresAt: s.now().Add(s.cfg.RefreshTTL)}
	if err := s.tokens.Insert(ctx, rt, hashToken(raw)); err != nil {
		return nil, uuid.Nil, err
	}
	return &Tokens{AccessToken: access, AccessExpiresAt: accessExp, RefreshToken: raw,
		RefreshExpiresAt: rt.ExpiresAt, TokenType: "Bearer"}, rt.ID, nil
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func deviceOf(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "unknown"
	}
	if len(id) > 100 {
		id = id[:100]
	}
	return id
}
