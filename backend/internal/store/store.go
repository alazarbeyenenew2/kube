// Package store is the PostgreSQL data access layer. Every query is
// parameterised; nothing interpolates user input into SQL.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"kubelab/internal/auth"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("duplicate")
)

type Store struct{ DB *pgxpool.Pool }

func New(db *pgxpool.Pool) *Store { return &Store{DB: db} }

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ---- users & sessions -------------------------------------------------------

const userCols = `id::text, email, display_name, role, created_at`

func scanUser(row pgx.Row, extra ...any) (*auth.User, error) {
	u := &auth.User{}
	dest := append([]any{&u.ID, &u.Email, &u.DisplayName, &u.Role, &u.CreatedAt}, extra...)
	if err := row.Scan(dest...); err != nil {
		return nil, notFound(err)
	}
	return u, nil
}

func (s *Store) CreateUser(ctx context.Context, email, name, hash, role string) (*auth.User, error) {
	u, err := scanUser(s.DB.QueryRow(ctx,
		`INSERT INTO users (email, display_name, password_hash, role) VALUES ($1,$2,$3,$4) RETURNING `+userCols,
		email, name, hash, role))
	if err != nil && isUnique(err) {
		return nil, ErrDuplicate
	}
	return u, err
}

func (s *Store) UserByEmail(ctx context.Context, email string) (*auth.User, string, error) {
	var hash string
	u, err := scanUser(s.DB.QueryRow(ctx, `SELECT `+userCols+`, password_hash FROM users WHERE lower(email)=lower($1)`, email), &hash)
	return u, hash, err
}

// EnsureAdmin creates or promotes the bootstrap admin account.
func (s *Store) EnsureAdmin(ctx context.Context, email, hash string) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO users (email, display_name, password_hash, role)
		VALUES (lower($1), 'Admin', $2, 'admin')
		ON CONFLICT (lower(email)) DO UPDATE SET role='admin', password_hash=EXCLUDED.password_hash`, email, hash)
	return err
}

func (s *Store) UpdateDisplayName(ctx context.Context, id, name string) (*auth.User, error) {
	return scanUser(s.DB.QueryRow(ctx, `UPDATE users SET display_name=$2 WHERE id=$1 RETURNING `+userCols, id, name))
}

func (s *Store) CreateSession(ctx context.Context, userID, tokenHash string, ttl time.Duration) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO user_sessions (token_hash, user_id, expires_at) VALUES ($1,$2, now() + $3::interval)`,
		tokenHash, userID, ttl.String())
	return err
}

func (s *Store) UserBySession(ctx context.Context, tokenHash string) (*auth.User, error) {
	return scanUser(s.DB.QueryRow(ctx, `SELECT u.id::text, u.email, u.display_name, u.role, u.created_at
		FROM user_sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash=$1 AND s.expires_at > now()`, tokenHash))
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM user_sessions WHERE token_hash=$1`, tokenHash)
	return err
}

// Cleanup removes expired sessions and labs.
func (s *Store) Cleanup(ctx context.Context) (sessions, labs int64, err error) {
	t, err := s.DB.Exec(ctx, `DELETE FROM user_sessions WHERE expires_at < now()`)
	if err != nil {
		return
	}
	sessions = t.RowsAffected()
	t, err = s.DB.Exec(ctx, `DELETE FROM lab_sessions WHERE expires_at < now()`)
	if err != nil {
		return
	}
	labs = t.RowsAffected()
	return
}

// ---- audit -------------------------------------------------------------------

func (s *Store) Audit(ctx context.Context, actorID, action, target string, detail map[string]any) error {
	if detail == nil {
		detail = map[string]any{}
	}
	b, _ := json.Marshal(detail)
	_, err := s.DB.Exec(ctx, `INSERT INTO audit_events (actor_id, action, target, detail) VALUES ($1,$2,$3,$4)`, actorID, action, target, b)
	return err
}

type AuditEvent struct {
	ID        int64          `json:"id"`
	Actor     string         `json:"actor"`
	Action    string         `json:"action"`
	Target    string         `json:"target"`
	Detail    map[string]any `json:"detail"`
	CreatedAt time.Time      `json:"created_at"`
}

func (s *Store) RecentAudit(ctx context.Context, limit int) ([]AuditEvent, error) {
	rows, err := s.DB.Query(ctx, `SELECT a.id, COALESCE(u.email,'(deleted)'), a.action, a.target, a.detail, a.created_at
		FROM audit_events a LEFT JOIN users u ON u.id=a.actor_id ORDER BY a.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AuditEvent, error) {
		var e AuditEvent
		err := r.Scan(&e.ID, &e.Actor, &e.Action, &e.Target, &e.Detail, &e.CreatedAt)
		return e, err
	})
}
