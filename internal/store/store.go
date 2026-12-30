// Package store keeps sleeve's memory in one SQLite file: answers from
// MusicBrainz and AcoustID, checked files, imports and decisions.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	_ "modernc.org/sqlite" // the database driver

	"github.com/spechtlabs/sleeve/internal/music"
)

const schema = `
CREATE TABLE IF NOT EXISTS answers (key TEXT PRIMARY KEY, body BLOB NOT NULL, fetched INTEGER NOT NULL DEFAULT (unixepoch())) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS checked (sha256 TEXT PRIMARY KEY, version INTEGER NOT NULL, file BLOB NOT NULL) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS drops (
	id INTEGER PRIMARY KEY, name TEXT NOT NULL, origin TEXT NOT NULL, state TEXT NOT NULL, message TEXT NOT NULL DEFAULT '',
	bytes INTEGER NOT NULL DEFAULT 0, others TEXT NOT NULL DEFAULT '{}', created INTEGER NOT NULL, finished INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS files (
	id INTEGER PRIMARY KEY, drop_id INTEGER NOT NULL REFERENCES drops(id), path TEXT NOT NULL, disk TEXT NOT NULL, sha256 TEXT NOT NULL DEFAULT '',
	state TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT '', question_id INTEGER NOT NULL DEFAULT 0, UNIQUE (drop_id, path));
CREATE INDEX IF NOT EXISTS files_question ON files(question_id) WHERE question_id > 0;
CREATE TABLE IF NOT EXISTS questions (
	id INTEGER PRIMARY KEY, drop_id INTEGER NOT NULL REFERENCES drops(id), why TEXT NOT NULL, title TEXT NOT NULL, body BLOB NOT NULL,
	state TEXT NOT NULL, answer TEXT NOT NULL DEFAULT '', created INTEGER NOT NULL, answered INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS questions_state ON questions(state);
CREATE TABLE IF NOT EXISTS tracks (
	path TEXT PRIMARY KEY, dir TEXT NOT NULL, artist TEXT NOT NULL, release_group TEXT NOT NULL, recording TEXT NOT NULL, sample TEXT NOT NULL, body BLOB NOT NULL) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS tracks_sample ON tracks(sample);
CREATE INDEX IF NOT EXISTS tracks_dir ON tracks(dir);
CREATE INDEX IF NOT EXISTS tracks_group ON tracks(release_group) WHERE release_group <> '';
CREATE INDEX IF NOT EXISTS tracks_recording ON tracks(recording) WHERE recording <> '';
CREATE INDEX IF NOT EXISTS tracks_artist ON tracks(artist);
CREATE TABLE IF NOT EXISTS changes (
	id INTEGER PRIMARY KEY, drop_id INTEGER NOT NULL, kind TEXT NOT NULL, title TEXT NOT NULL, dir TEXT NOT NULL, state TEXT NOT NULL,
	body BLOB NOT NULL, created INTEGER NOT NULL, undone INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS changes_drop ON changes(drop_id);
CREATE TABLE IF NOT EXISTS attic (
	path TEXT PRIMARY KEY, was TEXT NOT NULL, why TEXT NOT NULL, title TEXT NOT NULL, drop_id INTEGER NOT NULL, size INTEGER NOT NULL, created INTEGER NOT NULL) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS rules (
	id INTEGER PRIMARY KEY, pattern TEXT NOT NULL UNIQUE, artist TEXT NOT NULL, uses INTEGER NOT NULL DEFAULT 0, created INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS hidden_gaps (release TEXT PRIMARY KEY) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS sessions (key TEXT PRIMARY KEY, name TEXT NOT NULL, until INTEGER NOT NULL) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS pictures (sha256 TEXT PRIMARY KEY, has INTEGER NOT NULL) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS shares (
	file_id INTEGER PRIMARY KEY REFERENCES files(id), sha256 TEXT NOT NULL, recording TEXT NOT NULL, state TEXT NOT NULL, note TEXT NOT NULL DEFAULT '',
	due INTEGER NOT NULL, changed INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS shares_state ON shares(state, due);
`

// checkVersion goes up when the check step learns something new, so old
// results aren't reused.
const checkVersion = 1

// Store is safe for use by several goroutines.
type Store struct {
	db   *sql.DB
	lean leanTracks
}

// leanTracks keeps the library in memory until a song changes.
type leanTracks struct {
	tracks []*Track
	sync.Mutex
}

// Open opens the database and creates it if needed.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=synchronous(FULL)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return nil, errors.Join(fmt.Errorf("prepare database: %w", err), db.Close())
	}
	s := &Store{db: db}
	if err := s.addColumns(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("update database: %w", err), db.Close())
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Answer returns a remembered answer.
func (s *Store) Answer(ctx context.Context, key string) ([]byte, bool, error) {
	var body []byte
	err := s.db.QueryRowContext(ctx, `SELECT body FROM answers WHERE key = ?`, key).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return body, err == nil, err
}

// SaveAnswer remembers an answer.
func (s *Store) SaveAnswer(ctx context.Context, key string, body []byte) error {
	if body == nil {
		body = []byte{}
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO answers (key, body) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET body = excluded.body, fetched = unixepoch()`, key, body)
	return err
}

// Checked returns what an earlier check found out about the same bytes.
func (s *Store) Checked(ctx context.Context, sha string) (*music.File, error) {
	var raw []byte
	err := s.db.QueryRowContext(ctx, `SELECT file FROM checked WHERE sha256 = ? AND version = ?`, sha, checkVersion).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("look up file: %w", err)
	}
	var f music.File
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("read stored file: %w", err)
	}
	return &f, nil
}

// SaveChecked remembers the result of a check.
func (s *Store) SaveChecked(ctx context.Context, f *music.File) error {
	raw, err := json.Marshal(f)
	if err != nil {
		return fmt.Errorf("store file: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO checked (sha256, version, file) VALUES (?, ?, ?) ON CONFLICT (sha256) DO UPDATE SET version = excluded.version, file = excluded.file`, f.SHA256, checkVersion, raw); err != nil {
		return fmt.Errorf("store file: %w", err)
	}
	return nil
}
