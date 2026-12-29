package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// States of a share.
const (
	ShareWaiting   = "waiting"
	ShareSending   = "sending"
	ShareSent      = "sent"
	ShareWithdrawn = "withdrawn"
	ShareRefused   = "refused"
)

// Share is a match that you made by hand and that AcoustID doesn't know yet.
type Share struct {
	SHA256    string
	Recording string
	State     string
	Note      string
	FileID    int64
	Due       int64 // not before this
	Changed   int64
}

// AddShare queues a match. What was sent once isn't queued again.
func (s *Store) AddShare(ctx context.Context, x *Share) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO shares (file_id, sha256, recording, state, due, changed)
		SELECT ?1, ?2, ?3, 'waiting', ?4, unixepoch()
		WHERE NOT EXISTS (SELECT 1 FROM shares WHERE sha256 = ?2 AND recording = ?3 AND state = 'sent')
		ON CONFLICT (file_id) DO UPDATE SET sha256 = excluded.sha256, recording = excluded.recording, state = 'waiting', note = '', due = excluded.due, changed = excluded.changed`,
		x.FileID, x.SHA256, x.Recording, x.Due)
	if err != nil {
		return fmt.Errorf("queue a match for AcoustID: %w", err)
	}
	return nil
}

// CancelShares cancels matches that weren't sent yet.
func (s *Store) CancelShares(ctx context.Context, files ...int64) error {
	ids, err := json.Marshal(files)
	if err != nil {
		return fmt.Errorf("cancel matches: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE shares SET state = 'withdrawn', changed = unixepoch() WHERE state IN ('waiting', 'sending') AND file_id IN (SELECT value FROM json_each(?))`, string(ids)); err != nil {
		return fmt.Errorf("cancel matches: %w", err)
	}
	return nil
}

// TakeShares marks matches as being sent and returns them. A match is ready
// when its time has come and its file has a place. What a crash left behind is
// taken again: AcoustID doesn't mind a repetition.
func (s *Store) TakeShares(ctx context.Context, now time.Time, limit int) (out []*Share, err error) {
	rows, err := s.db.QueryContext(ctx, `
		UPDATE shares SET state = 'sending', changed = ?1 WHERE file_id IN (
			SELECT x.file_id FROM shares x JOIN files f ON f.id = x.file_id
			WHERE x.state IN ('waiting', 'sending') AND x.due <= ?1 AND f.state IN ('shelved', 'known', 'attic')
			ORDER BY x.due, x.file_id LIMIT ?2)
		RETURNING file_id, sha256, recording, state, note, due, changed`, now.Unix(), limit)
	if err != nil {
		return nil, fmt.Errorf("read matches for AcoustID: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanShares(rows)
}

func scanShares(rows *sql.Rows) (out []*Share, err error) {
	for rows.Next() {
		x := &Share{}
		if err := rows.Scan(&x.FileID, &x.SHA256, &x.Recording, &x.State, &x.Note, &x.Due, &x.Changed); err != nil {
			return nil, fmt.Errorf("read matches for AcoustID: %w", err)
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SettleShares records what became of matches that TakeShares returned. If a
// match was withdrawn in the meantime, only "sent" can still change that: it's
// the truth, and nothing takes it back.
func (s *Store) SettleShares(ctx context.Context, state, note string, files ...int64) error {
	ids, err := json.Marshal(files)
	if err != nil {
		return fmt.Errorf("settle matches: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE shares SET state = ?1, note = ?2, changed = unixepoch() WHERE file_id IN (SELECT value FROM json_each(?3)) AND (state = 'sending' OR ?1 = 'sent')`, state, note, string(ids)); err != nil {
		return fmt.Errorf("settle matches: %w", err)
	}
	return nil
}

// SharesOf returns the matches for some files of drops.
func (s *Store) SharesOf(ctx context.Context, files []int64) (map[int64]*Share, error) {
	ids, err := json.Marshal(files)
	if err != nil {
		return nil, fmt.Errorf("read matches for AcoustID: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT file_id, sha256, recording, state, note, due, changed FROM shares WHERE file_id IN (SELECT value FROM json_each(?))`, string(ids))
	if err != nil {
		return nil, fmt.Errorf("read matches for AcoustID: %w", err)
	}
	defer func() { _ = rows.Close() }()
	xs, err := scanShares(rows)
	out := make(map[int64]*Share, len(xs))
	for _, x := range xs {
		out[x.FileID] = x
	}
	return out, err
}
