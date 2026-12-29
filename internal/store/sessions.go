package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// SaveSession remembers who signed in. The key is a hash, so nobody can sign in
// with a copy of the database. Sessions that ended go away on the way.
func (s *Store) SaveSession(ctx context.Context, key, name string, until time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE until <= unixepoch()`); err != nil {
		return fmt.Errorf("remove old sessions: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO sessions (key, name, until) VALUES (?, ?, ?)`, key, name, until.Unix()); err != nil {
		return fmt.Errorf("save session: %w", err)
	}
	return nil
}

// Session returns the name of the person, or nothing if the session is unknown
// or over.
func (s *Store) Session(ctx context.Context, key string) (string, error) {
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM sessions WHERE key = ? AND until > unixepoch()`, key).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("look up session: %w", err)
	}
	return name, nil
}

// EndSession signs one browser out.
func (s *Store) EndSession(ctx context.Context, key string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE key = ?`, key); err != nil {
		return fmt.Errorf("end session: %w", err)
	}
	return nil
}
