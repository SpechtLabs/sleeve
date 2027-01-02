package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	slash "path"
	"strings"
	"time"

	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/tags"
	"github.com/spechtlabs/sleeve/internal/text"
)

// Track is one song in the library.
type Track struct {
	Path string     `json:"path"` // below the library
	Dir  string     `json:"dir"`
	Tags tags.Set   `json:"tags"`
	File music.File `json:"file"`
	// Album says whether the song lives in an album folder.
	Album bool `json:"album"`
}

// Move is one rename.
type Move struct {
	From string `json:"from"`
	To   string `json:"to"`
	Size int64  `json:"size,omitempty"`
}

// AtticEntry is a file that isn't in the library anymore, or never got in.
type AtticEntry struct {
	Path    string `json:"path"` // below the attic
	Was     string `json:"was"`  // where it was in the library or in the drop
	Why     string `json:"why"`
	Title   string `json:"title"`
	DropID  int64  `json:"drop"`
	Size    int64  `json:"size"`
	Created int64  `json:"created"`
}

// Change is a set of renames that belong together. It's written down before
// the first rename, so a crash can't leave it half done.
type Change struct {
	Kind     string       `json:"kind"`
	Title    string       `json:"title"`
	Dir      string       `json:"dir"`
	State    string       `json:"state"`
	Evidence []string     `json:"evidence,omitempty"`
	Moves    []Move       `json:"moves"`
	Added    []Track      `json:"added,omitempty"`
	Removed  []Track      `json:"removed,omitempty"`
	Attic    []AtticEntry `json:"attic,omitempty"`   // new entries
	Emptied  []AtticEntry `json:"emptied,omitempty"` // entries that leave the attic
	Edits    []Edit       `json:"edits,omitempty"`   // songs that got other tags or another cover
	// Spent are dropped files whose audio is in the library now, sample for
	// sample. They're removed after the change.
	Spent   []string  `json:"spent,omitempty"`
	Settled []Settled `json:"settled,omitempty"` // files of drops whose fate this decides
	Books   int       `json:"books,omitempty"`   // files that went to the audiobooks
	ID      int64     `json:"id"`
	DropID  int64     `json:"drop"`
	Undoes  int64     `json:"undoes,omitempty"`
	Reopens int64     `json:"reopens,omitempty"` // a question that's open again after this
	Answers int64     `json:"answers,omitempty"` // a question that this settles: it was a book
	Created int64     `json:"created"`
	Undone  int64     `json:"undone"`
}

// Edit is a song whose tags, name or cover changed. The audio is the same, so
// the old tags are all it takes to bring the old file back.
type Edit struct {
	From    string   `json:"from"`
	To      string   `json:"to"`
	SHA256  string   `json:"sha256"`         // of the new file
	Kept    string   `json:"kept,omitempty"` // the old cover, in the attic
	Old     tags.Set `json:"old"`
	New     tags.Set `json:"new"`
	Size    int64    `json:"size"`
	Cover   string   `json:"cover,omitempty"`   // checksum of the new cover, if it changed
	Picture bool     `json:"picture,omitempty"` // the cover changed, or is gone if there's no checksum
}

// Settled is the new state of a dropped file.
type Settled struct {
	State  string `json:"state"`
	Note   string `json:"note,omitempty"`
	Result string `json:"result,omitempty"`
	Twin   string `json:"twin,omitempty"` // the song in the library that made this one unnecessary
	ID     int64  `json:"id"`
}

// States of a change.
const (
	ChangePlanned = "planned"
	ChangeDone    = "done"
)

// PlanChange writes a change down before anything moves.
func (s *Store) PlanChange(ctx context.Context, c *Change) error {
	c.State, c.Created = ChangePlanned, time.Now().Unix()
	body, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("plan change: %w", err)
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO changes (drop_id, kind, title, dir, state, body, created) VALUES (?, ?, ?, ?, ?, ?, ?)`, c.DropID, c.Kind, c.Title, c.Dir, c.State, body, c.Created)
	if err != nil {
		return fmt.Errorf("plan change: %w", err)
	}
	if c.ID, err = res.LastInsertId(); err != nil {
		return fmt.Errorf("plan change: %w", err)
	}
	return nil
}

// FinishChange records that all renames are done and updates the library.
func (s *Store) FinishChange(ctx context.Context, c *Change) error {
	return s.changeTracks(ctx, func(tx *sql.Tx) error {
		for i := range c.Removed {
			if _, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE path = ?`, c.Removed[i].Path); err != nil {
				return err
			}
		}
		for i := range c.Added {
			if err := addTrack(ctx, tx, &c.Added[i]); err != nil {
				return err
			}
		}
		if err := editTracks(ctx, tx, c.Edits); err != nil {
			return err
		}
		for _, a := range c.Emptied {
			if _, err := tx.ExecContext(ctx, `DELETE FROM attic WHERE path = ?`, a.Path); err != nil {
				return err
			}
		}
		for _, a := range c.Attic {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO attic (path, was, why, title, drop_id, size, created) VALUES (?, ?, ?, ?, ?, ?, ?)`, a.Path, a.Was, a.Why, a.Title, a.DropID, a.Size, c.Created); err != nil {
				return err
			}
		}
		for _, f := range c.Settled {
			if _, err := tx.ExecContext(ctx, `UPDATE files SET state = ?, note = ?, result = ?, twin = ? WHERE id = ?`, f.State, f.Note, f.Result, f.Twin, f.ID); err != nil {
				return err
			}
		}
		if c.Reopens > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE questions SET state = 'open', answer = '', answered = 0 WHERE id = ?`, c.Reopens); err != nil {
				return err
			}
		}
		if c.Answers > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE questions SET state = 'answered', answer = ?, answered = unixepoch() WHERE id = ?`, `{"action":"book"}`, c.Answers); err != nil {
				return err
			}
		}
		if c.Undoes > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE changes SET undone = unixepoch() WHERE id = ?`, c.Undoes); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE changes SET state = ? WHERE id = ?`, ChangeDone, c.ID)
		return err
	})
}

// editTracks gives songs their new tags and paths. It reads all of them
// first, because two songs may trade places.
func editTracks(ctx context.Context, tx *sql.Tx, edits []Edit) error {
	ts := make([]Track, len(edits))
	for i := range edits {
		var body []byte
		if err := tx.QueryRowContext(ctx, `SELECT body FROM tracks WHERE path = ?`, edits[i].From).Scan(&body); err != nil {
			return fmt.Errorf("%s: %w", edits[i].From, err)
		}
		if err := json.Unmarshal(body, &ts[i]); err != nil {
			return err
		}
	}
	for i := range edits {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE path = ?`, edits[i].From); err != nil {
			return err
		}
		// Drops name the songs they became. The mark keeps trades apart.
		for _, column := range []string{"result", "twin"} {
			if _, err := tx.ExecContext(ctx, `UPDATE files SET `+column+` = '//' || ? WHERE `+column+` = ?`, edits[i].To, edits[i].From); err != nil {
				return err
			}
		}
	}
	for i := range edits {
		x, t := &edits[i], &ts[i]
		was := t.File.SHA256
		t.Path, t.Dir, t.Tags, t.Album = x.To, slash.Dir(x.To), x.New, !x.New.Single()
		t.File.SHA256, t.File.Size = x.SHA256, x.Size
		if err := addTrack(ctx, tx, t); err != nil {
			return err
		}
		for _, column := range []string{"result", "twin"} {
			if _, err := tx.ExecContext(ctx, `UPDATE files SET `+column+` = ? WHERE `+column+` = '//' || ?`, x.To, x.To); err != nil {
				return err
			}
		}
		// Whether it has a cover, as far as sleeve knows.
		q, args := `INSERT OR REPLACE INTO pictures (sha256, has) SELECT ?, has FROM pictures WHERE sha256 = ?`, []any{x.SHA256, was}
		if x.Picture {
			q, args = `INSERT OR REPLACE INTO pictures (sha256, has) VALUES (?, ?)`, []any{x.SHA256, x.Cover != ""}
		}
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return err
		}
	}
	return nil
}

// Pictures says which files have a cover inside, by checksum. A file that
// isn't in the map hasn't been looked at.
func (s *Store) Pictures(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT sha256, has FROM pictures`)
	if err != nil {
		return nil, fmt.Errorf("read covers: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]bool{}
	for rows.Next() {
		var sum string
		var has bool
		if err := rows.Scan(&sum, &has); err != nil {
			return nil, fmt.Errorf("read covers: %w", err)
		}
		out[sum] = has
	}
	return out, rows.Err()
}

// SavePicture remembers whether a file has a cover inside.
func (s *Store) SavePicture(ctx context.Context, sha256 string, has bool) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO pictures (sha256, has) VALUES (?, ?)`, sha256, has)
	return err
}

func addTrack(ctx context.Context, tx *sql.Tx, t *Track) error {
	body, err := json.Marshal(t)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT OR REPLACE INTO tracks (path, dir, artist, release_group, recording, sample, body) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.Path, t.Dir, text.Key(t.Tags.AlbumArtist), t.Tags.ReleaseGroup, t.Tags.Recording, t.File.SampleMD5, body)
	return err
}

// ReplaceTracks forgets the library and stores a new scan of it.
func (s *Store) ReplaceTracks(ctx context.Context, ts []Track) error {
	return s.changeTracks(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tracks`); err != nil {
			return err
		}
		for i := range ts {
			if err := addTrack(ctx, tx, &ts[i]); err != nil {
				return err
			}
		}
		return nil
	})
}

// TrackPaths lists where every song of the library should be.
func (s *Store) TrackPaths(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path FROM tracks ORDER BY path`)
	if err != nil {
		return nil, fmt.Errorf("read the library: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, fmt.Errorf("read the library: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// FollowTracks removes songs whose files are gone already, and adds songs
// that turned up.
func (s *Store) FollowTracks(ctx context.Context, gone []string, found []Track) error {
	return s.changeTracks(ctx, func(tx *sql.Tx) error {
		for _, p := range gone {
			if _, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE path = ?`, p); err != nil {
				return err
			}
		}
		for i := range found {
			if err := addTrack(ctx, tx, &found[i]); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) changes(ctx context.Context, where string, args ...any) ([]*Change, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, state, undone, body FROM changes `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("read changes: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*Change
	for rows.Next() {
		var body []byte
		var id, undone int64
		var state string
		if err := rows.Scan(&id, &state, &undone, &body); err != nil {
			return nil, fmt.Errorf("read changes: %w", err)
		}
		c := &Change{}
		if err := json.Unmarshal(body, c); err != nil {
			return nil, fmt.Errorf("read changes: %w", err)
		}
		c.ID, c.State, c.Undone = id, state, undone
		out = append(out, c)
	}
	return out, rows.Err()
}

// Unfinished returns the changes that a crash interrupted.
func (s *Store) Unfinished(ctx context.Context) ([]*Change, error) {
	return s.changes(ctx, `WHERE state = 'planned' ORDER BY id`)
}

// TakenBack returns the files of a drop that a change of this kind had moved
// before a person undid it.
func (s *Store) TakenBack(ctx context.Context, drop int64, kind string) (map[int64]bool, error) {
	cs, err := s.changes(ctx, `WHERE drop_id = ? AND kind = ? AND undone > 0`, drop, kind)
	if err != nil {
		return nil, err
	}
	out := map[int64]bool{}
	for _, c := range cs {
		for _, f := range c.Settled {
			out[f.ID] = true
		}
	}
	return out, nil
}

// History returns finished changes, newest first, older than before (0 for
// all).
func (s *Store) History(ctx context.Context, before int64, limit int) ([]*Change, error) {
	if before <= 0 {
		before = 1 << 62
	}
	return s.changes(ctx, `WHERE state = 'done' AND id < ? ORDER BY id DESC LIMIT ?`, before, limit)
}

// Search is History for an artist or an album.
func (s *Store) Search(ctx context.Context, words string, before int64, limit int) ([]*Change, error) {
	if words == "" {
		return s.History(ctx, before, limit)
	}
	if before <= 0 {
		before = 1 << 62
	}
	like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(words)
	return s.changes(ctx, `WHERE state = 'done' AND id < ? AND (title LIKE '%' || ? || '%' ESCAPE '\' OR dir LIKE '%' || ? || '%' ESCAPE '\') ORDER BY id DESC LIMIT ?`, before, like, like, limit)
}

// LastTrack returns the song that a path held most recently, from the
// history, or nil.
func (s *Store) LastTrack(ctx context.Context, path string) (*Track, error) {
	cs, err := s.changes(ctx, `WHERE state = 'done' AND dir <> '' AND id IN (SELECT c.id FROM changes c, json_each(CAST(c.body AS TEXT), '$.removed') r WHERE r.value ->> '$.path' = ? UNION SELECT c.id FROM changes c, json_each(CAST(c.body AS TEXT), '$.added') a WHERE a.value ->> '$.path' = ?) ORDER BY id DESC`, path, path)
	if err != nil {
		return nil, err
	}
	for _, c := range cs {
		for _, ts := range [][]Track{c.Removed, c.Added} {
			for i := range ts {
				if ts[i].Path == path {
					return &ts[i], nil
				}
			}
		}
	}
	return nil, nil
}

// Change returns one change, or nil.
func (s *Store) Change(ctx context.Context, id int64) (*Change, error) {
	cs, err := s.changes(ctx, `WHERE id = ?`, id)
	if err != nil || len(cs) == 0 {
		return nil, err
	}
	return cs[0], nil
}

func (s *Store) tracks(ctx context.Context, where string, args ...any) ([]*Track, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT body FROM tracks `+where+` ORDER BY path`, args...)
	if err != nil {
		return nil, fmt.Errorf("read library: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*Track
	for rows.Next() {
		var body []byte
		if err := rows.Scan(&body); err != nil {
			return nil, fmt.Errorf("read library: %w", err)
		}
		t := &Track{}
		if err := json.Unmarshal(body, t); err != nil {
			return nil, fmt.Errorf("read library: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TracksIn returns the songs of one folder.
func (s *Store) TracksIn(ctx context.Context, dir string) ([]*Track, error) {
	return s.tracks(ctx, `WHERE dir = ?`, dir)
}

// TracksOfGroup returns every edition of an album.
func (s *Store) TracksOfGroup(ctx context.Context, id string) ([]*Track, error) {
	if id == "" {
		return nil, nil
	}
	return s.tracks(ctx, `WHERE release_group = ?`, id)
}

// TracksBy returns everything by an album artist.
func (s *Store) TracksBy(ctx context.Context, artist string) ([]*Track, error) {
	return s.tracks(ctx, `WHERE artist = ?`, text.Key(artist))
}

// TracksOf returns every copy of a recording.
func (s *Store) TracksOf(ctx context.Context, recording string) ([]*Track, error) {
	if recording == "" {
		return nil, nil
	}
	return s.tracks(ctx, `WHERE recording = ?`, recording)
}

// TracksWith returns every song with exactly these samples.
func (s *Store) TracksWith(ctx context.Context, sampleMD5 string) ([]*Track, error) {
	if sampleMD5 == "" {
		return nil, nil
	}
	return s.tracks(ctx, `WHERE sample = ?`, sampleMD5)
}

// Track returns the song at a path, or nil.
func (s *Store) Track(ctx context.Context, path string) (*Track, error) {
	ts, err := s.tracks(ctx, `WHERE path = ?`, path)
	if err != nil || len(ts) == 0 {
		return nil, err
	}
	return ts[0], nil
}

// AllTracks returns the whole library.
func (s *Store) AllTracks(ctx context.Context) ([]*Track, error) { return s.tracks(ctx, ``) }

// Library returns every song without its fingerprint. The songs are shared, so
// nobody may change them.
func (s *Store) Library(ctx context.Context) ([]*Track, error) {
	s.lean.Lock()
	defer s.lean.Unlock()
	if s.lean.tracks != nil {
		return s.lean.tracks, nil
	}
	ts, err := s.AllTracks(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		t.File.Raw, t.File.Fingerprint = nil, ""
	}
	if ts == nil {
		ts = []*Track{}
	}
	s.lean.tracks = ts
	return ts, nil
}

// changeTracks runs a transaction that changes songs.
func (s *Store) changeTracks(ctx context.Context, do func(*sql.Tx) error) error {
	s.lean.Lock()
	defer s.lean.Unlock()
	s.lean.tracks = nil
	return s.tx(ctx, do)
}

// ArtistNames returns the spelling of every album artist in the library.
func (s *Store) ArtistNames(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT json_extract(body, '$.tags.albumartist') FROM tracks`)
	if err != nil {
		return nil, fmt.Errorf("read artists: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, fmt.Errorf("read artists: %w", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Attic returns what's in the attic, newest first.
func (s *Store) Attic(ctx context.Context) ([]AtticEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path, was, why, title, drop_id, size, created FROM attic ORDER BY created DESC, path`)
	if err != nil {
		return nil, fmt.Errorf("read attic: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []AtticEntry{}
	for rows.Next() {
		var a AtticEntry
		if err := rows.Scan(&a.Path, &a.Was, &a.Why, &a.Title, &a.DropID, &a.Size, &a.Created); err != nil {
			return nil, fmt.Errorf("read attic: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ForgetAttic removes an entry whose file a person deleted.
func (s *Store) ForgetAttic(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM attic WHERE path = ?`, path)
	return err
}

func (s *Store) tx(ctx context.Context, do func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("start transaction: %w", err)
	}
	if err := do(tx); err != nil {
		return errors.Join(fmt.Errorf("write database: %w", err), tx.Rollback())
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("write database: %w", err)
	}
	return nil
}
