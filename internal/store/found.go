package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/spechtlabs/sleeve/internal/music"
)

// Found is what files of a drop turned out to be: a song, or several songs of
// one album.
type Found struct {
	File     *music.File `json:"-"`
	State    string      `json:"state"` // shelved, known, attic (the library has it as good or better), asked
	Artist   string      `json:"artist,omitempty"`
	Title    string      `json:"title"` // of the song, or of the album if there are several files
	Album    string      `json:"album,omitempty"`
	Year     string      `json:"year,omitempty"`
	Dir      string      `json:"dir,omitempty"`  // below the library
	Path     string      `json:"path,omitempty"` // of a single song, below the library
	Files    int         `json:"files"`
	Question int64       `json:"question,omitempty"`
}

// addColumns brings a database from an older version up to date.
func (s *Store) addColumns(ctx context.Context) error {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('files') WHERE name = 'twin'`).Scan(&n); err != nil || n > 0 {
		return err
	}
	_, err := s.db.ExecContext(ctx, `ALTER TABLE files ADD COLUMN twin TEXT NOT NULL DEFAULT ''`)
	return err
}

// FoundIn says what the files of a drop turned out to be, the largest groups
// first, and how many more groups there are than limit.
func (s *Store) FoundIn(ctx context.Context, drop int64, limit int) (found []Found, more int, err error) {
	found = []Found{}
	rows, err := s.db.QueryContext(ctx, `
		SELECT CASE WHEN q.id IS NULL THEN f.state ELSE 'asked' END AS became, count(*), coalesce(min(t.body), ''), coalesce(q.id, 0), coalesce(q.title, ''), count(*) OVER ()
		FROM files f
		LEFT JOIN questions q ON q.state = 'open' AND q.id = CASE
			WHEN f.state = 'asked' THEN f.question_id
			WHEN f.state = 'known' AND f.note = 'waiting' THEN (SELECT g.question_id FROM files g WHERE g.state = 'asked' AND g.sha256 = f.sha256 LIMIT 1) END
		LEFT JOIN tracks t ON t.path = CASE WHEN f.state IN ('shelved', 'known') THEN f.result WHEN f.state = 'attic' AND f.twin <> '' THEN f.twin END
		WHERE f.drop_id = ? AND (t.path IS NOT NULL OR q.id IS NOT NULL)
		GROUP BY became, q.id, t.dir, CASE WHEN json_extract(CAST(t.body AS TEXT), '$.album') THEN '' ELSE t.path END
		ORDER BY count(*) DESC, min(f.path) LIMIT ?`, drop, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("read what a drop became: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var f Found
		var body []byte
		var all int
		if err := rows.Scan(&f.State, &f.Files, &body, &f.Question, &f.Title, &all); err != nil {
			return nil, 0, fmt.Errorf("read what a drop became: %w", err)
		}
		if len(body) > 0 {
			var t Track
			if err := json.Unmarshal(body, &t); err != nil {
				return nil, 0, fmt.Errorf("read what a drop became: %w", err)
			}
			f.describe(&t)
		}
		found, more = append(found, f), all-limit
	}
	return found, max(0, more), rows.Err()
}

func (f *Found) describe(t *Track) {
	f.Dir, f.Year = t.Dir, t.Tags.OriginalDate
	if f.Year == "" {
		f.Year = t.Tags.Year
	}
	f.Year = f.Year[:min(4, len(f.Year))]
	if f.Files > 1 {
		f.Artist, f.Title = t.Tags.AlbumArtist, t.Tags.Album
		return
	}
	f.Artist, f.Title, f.Path, f.File = t.Tags.Artist, t.Tags.Title, t.Path, &t.File
	if t.Album {
		f.Album = t.Tags.Album
	}
}
