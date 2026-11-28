package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	MaxLabStateBytes = 1 << 20 // 1 MiB per lab snapshot
	historyRetention = 200
)

type Lab struct {
	ID         string    `json:"id"`
	UserID     string    `json:"-"`
	Context    string    `json:"context"`
	Template   string    `json:"template"`
	State      []byte    `json:"-"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	ResetCount int       `json:"reset_count"`
}

const labCols = `id::text, user_id::text, context, template, state, created_at, updated_at, expires_at, reset_count`

func scanLab(row pgx.Row) (*Lab, error) {
	l := &Lab{}
	if err := row.Scan(&l.ID, &l.UserID, &l.Context, &l.Template, &l.State, &l.CreatedAt, &l.UpdatedAt, &l.ExpiresAt, &l.ResetCount); err != nil {
		return nil, notFound(err)
	}
	return l, nil
}

// LabByContext returns the learner's live (non-expired) lab for a context.
func (s *Store) LabByContext(ctx context.Context, userID, labContext string) (*Lab, error) {
	return scanLab(s.DB.QueryRow(ctx, `SELECT `+labCols+` FROM lab_sessions WHERE user_id=$1 AND context=$2 AND expires_at > now()`, userID, labContext))
}

// LabByID enforces ownership: a lab is only visible to the user who owns it.
func (s *Store) LabByID(ctx context.Context, userID, labID string) (*Lab, error) {
	return scanLab(s.DB.QueryRow(ctx, `SELECT `+labCols+` FROM lab_sessions WHERE id=$1::uuid AND user_id=$2 AND expires_at > now()`, labID, userID))
}

// UpsertLab creates the lab for a context, replacing an expired or existing one.
func (s *Store) UpsertLab(ctx context.Context, userID, labContext, template string, state []byte, ttl time.Duration, isReset bool) (*Lab, error) {
	return scanLab(s.DB.QueryRow(ctx, `INSERT INTO lab_sessions (user_id, context, template, state, expires_at)
		VALUES ($1,$2,$3,$4, now() + $5::interval)
		ON CONFLICT (user_id, context) DO UPDATE SET template=EXCLUDED.template, state=EXCLUDED.state,
			updated_at=now(), expires_at=EXCLUDED.expires_at,
			reset_count = lab_sessions.reset_count + CASE WHEN $6 THEN 1 ELSE 0 END,
			created_at = CASE WHEN lab_sessions.expires_at < now() THEN now() ELSE lab_sessions.created_at END
		RETURNING `+labCols, userID, labContext, template, state, ttl.String(), isReset))
}

// WithLab locks the lab row for the duration of fn so concurrent commands
// from two browser tabs apply in order. If fn returns a new state it is saved.
func (s *Store) WithLab(ctx context.Context, userID, labID string, ttl time.Duration, fn func(l *Lab) ([]byte, error)) (*Lab, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	l, err := scanLab(tx.QueryRow(ctx, `SELECT `+labCols+` FROM lab_sessions WHERE id=$1::uuid AND user_id=$2 AND expires_at > now() FOR UPDATE`, labID, userID))
	if err != nil {
		return nil, err
	}
	newState, err := fn(l)
	if err != nil {
		return nil, err
	}
	if newState != nil {
		l.State = newState
	}
	if err := tx.QueryRow(ctx, `UPDATE lab_sessions SET state=$2, updated_at=now(), expires_at=now() + $3::interval WHERE id=$1::uuid RETURNING updated_at, expires_at`,
		l.ID, l.State, ttl.String()).Scan(&l.UpdatedAt, &l.ExpiresAt); err != nil {
		return nil, err
	}
	return l, tx.Commit(ctx)
}

func (s *Store) AddHistory(ctx context.Context, labID, command string, isErr bool) error {
	if _, err := s.DB.Exec(ctx, `INSERT INTO lab_command_history (lab_id, command, is_error) VALUES ($1::uuid,$2,$3)`, labID, command, isErr); err != nil {
		return err
	}
	_, err := s.DB.Exec(ctx, `DELETE FROM lab_command_history WHERE lab_id=$1::uuid AND id <= (
		SELECT id FROM lab_command_history WHERE lab_id=$1::uuid ORDER BY id DESC OFFSET $2 LIMIT 1)`, labID, historyRetention)
	return err
}

type HistoryEntry struct {
	Command   string    `json:"command"`
	IsError   bool      `json:"is_error"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) History(ctx context.Context, labID string, limit int) ([]HistoryEntry, error) {
	rows, err := s.DB.Query(ctx, `SELECT command, is_error, created_at FROM (
		SELECT id, command, is_error, created_at FROM lab_command_history WHERE lab_id=$1::uuid ORDER BY id DESC LIMIT $2) h ORDER BY id`, labID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (HistoryEntry, error) {
		var h HistoryEntry
		err := r.Scan(&h.Command, &h.IsError, &h.CreatedAt)
		return h, err
	})
}

func (s *Store) ClearHistory(ctx context.Context, labID string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM lab_command_history WHERE lab_id=$1::uuid`, labID)
	return err
}
