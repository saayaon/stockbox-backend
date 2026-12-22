package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
)

const userCols = `id, phone_e164, name, role, status, password_hash, must_change_password,
	failed_attempts, locked_until, password_changed_at, last_login_at, created_by, created_at, updated_at`

// UserRepository is the PostgreSQL implementation of the user module's Repository.
type UserRepository struct{ db *database.DB }

// NewUserRepository returns a repository on db.
func NewUserRepository(db *database.DB) *UserRepository { return &UserRepository{db: db} }

func scanUser(row pgx.Row) (*domain.User, error) {
	var u domain.User
	var role, status string
	err := row.Scan(&u.ID, &u.Phone, &u.Name, &role, &status, &u.PasswordHash, &u.MustChangePassword,
		&u.FailedAttempts, &u.LockedUntil, &u.PasswordChangedAt, &u.LastLoginAt, &u.CreatedBy, &u.CreatedAt, &u.UpdatedAt)
	if database.IsNoRows(err) {
		return nil, domain.ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	u.Role, u.Status = domain.Role(role), domain.UserStatus(status)
	return &u, nil
}

// Create inserts u and fills its id and timestamps.
func (r *UserRepository) Create(ctx context.Context, u *domain.User) error {
	return r.db.Q(ctx).QueryRow(ctx, `
		INSERT INTO users (phone_e164, name, role, status, password_hash, must_change_password, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, created_at, updated_at`,
		u.Phone, u.Name, string(u.Role), string(u.Status), u.PasswordHash, u.MustChangePassword, u.CreatedBy,
	).Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt)
}

// GetByID loads a user.
func (r *UserRepository) GetByID(ctx context.Context, id int64) (*domain.User, error) {
	return scanUser(r.db.Q(ctx).QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
}

// GetByIDForUpdate loads and locks a user; it must run in a transaction.
func (r *UserRepository) GetByIDForUpdate(ctx context.Context, id int64) (*domain.User, error) {
	return scanUser(r.db.Q(ctx).QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1 FOR UPDATE`, id))
}

// GetByPhoneForUpdate loads and locks a user by phone; it must run in a transaction.
func (r *UserRepository) GetByPhoneForUpdate(ctx context.Context, phone string) (*domain.User, error) {
	return scanUser(r.db.Q(ctx).QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE phone_e164 = $1 FOR UPDATE`, phone))
}

// List returns users ordered by name.
func (r *UserRepository) List(ctx context.Context, f domain.UserFilter) ([]domain.User, error) {
	sql := `SELECT ` + userCols + ` FROM users WHERE TRUE`
	var args []any
	if f.Role != "" {
		args = append(args, string(f.Role))
		sql += fmt.Sprintf(" AND role = $%d", len(args))
	}
	if f.Status != "" {
		args = append(args, string(f.Status))
		sql += fmt.Sprintf(" AND status = $%d", len(args))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		args = append(args, "%"+escapeLike(q)+"%")
		sql += fmt.Sprintf(" AND (name ILIKE $%d OR phone_e164 LIKE $%d)", len(args), len(args))
	}
	sql += " ORDER BY lower(name), id"
	rows, err := r.db.Q(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

// UpdateProfile saves name, role and status.
func (r *UserRepository) UpdateProfile(ctx context.Context, u *domain.User) error {
	return r.db.Q(ctx).QueryRow(ctx,
		`UPDATE users SET name = $2, role = $3, status = $4, updated_at = now() WHERE id = $1 RETURNING updated_at`,
		u.ID, u.Name, string(u.Role), string(u.Status)).Scan(&u.UpdatedAt)
}

// SetPassword stores a new hash and clears any lockout.
func (r *UserRepository) SetPassword(ctx context.Context, id int64, hash string, mustChange bool, at time.Time) error {
	_, err := r.db.Q(ctx).Exec(ctx, `
		UPDATE users SET password_hash = $2, must_change_password = $3, password_changed_at = $4,
		       failed_attempts = 0, locked_until = NULL, updated_at = now()
		WHERE id = $1`, id, hash, mustChange, at)
	return err
}

// RecordLoginFailure stores the failure count and any lockout.
func (r *UserRepository) RecordLoginFailure(ctx context.Context, id int64, failed int, lockedUntil *time.Time) error {
	_, err := r.db.Q(ctx).Exec(ctx, `UPDATE users SET failed_attempts = $2, locked_until = $3 WHERE id = $1`, id, failed, lockedUntil)
	return err
}

// RecordLoginSuccess clears failures and stamps the login.
func (r *UserRepository) RecordLoginSuccess(ctx context.Context, id int64, at time.Time) error {
	_, err := r.db.Q(ctx).Exec(ctx, `UPDATE users SET failed_attempts = 0, locked_until = NULL, last_login_at = $2 WHERE id = $1`, id, at)
	return err
}

// LockActiveAdmins implements Repository.
func (r *UserRepository) LockActiveAdmins(ctx context.Context) ([]int64, error) {
	rows, err := r.db.Q(ctx).Query(ctx, `SELECT id FROM users WHERE role = 'ADMIN' AND status = 'ACTIVE' ORDER BY id FOR UPDATE`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
