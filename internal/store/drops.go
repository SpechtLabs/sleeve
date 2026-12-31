package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// States of a drop.
const (
	DropReceiving = "receiving" // files are still arriving
	DropWaiting   = "waiting"   // complete, waits for its turn
	DropWorking   = "working"
	DropDone      = "done" // everything is shelved, in the attic, or in the inbox
	DropFailed    = "failed"
	DropCanceled  = "canceled"
)

// States of a file.
const (
	FileNew     = "new"
	FileShelved = "shelved" // in the library
	FileAsked   = "asked"   // waits in the inbox
	FileAttic   = "attic"
	FileKnown   = "known" // the library has it already, nothing to do
	FileUndone  = "undone"
	FileBook    = "book" // among the audiobooks
)

// Drop is one thing that a person put in: a folder, a file or a pile.
type Drop struct {
	Others   map[string]int `json:"others"` // files that aren't audio, by extension
	Name     string         `json:"name"`
	Origin   string         `json:"origin"`
	State    string         `json:"state"`
	Message  string         `json:"message,omitempty"`
	ID       int64          `json:"id"`
	Bytes    int64          `json:"bytes"`
	Created  int64          `json:"created"`
	Finished int64          `json:"finished"`
}

// File is one file of a drop and what became of it.
type File struct {
	Path       string `json:"path"` // as dropped
	Disk       string `json:"-"`
	SHA256     string `json:"sha256"`
	State      string `json:"state"`
	Note       string `json:"note,omitempty"`
	Result     string `json:"result,omitempty"` // where it is now, below library or attic
	ID         int64  `json:"id"`
	DropID     int64  `json:"drop"`
	QuestionID int64  `json:"question,omitempty"`
}

// Question is something only a person can decide.
type Question struct {
	Why      string          `json:"why"`
	Title    string          `json:"title"`
	State    string          `json:"state"` // open, answered
	Answer   string          `json:"answer,omitempty"`
	Body     json.RawMessage `json:"body"`
	ID       int64           `json:"id"`
	DropID   int64           `json:"drop"`
	Created  int64           `json:"created"`
	Answered int64           `json:"answered,omitempty"`
}

// Rule files covers by one performer without asking again.
type Rule struct {
	Pattern string `json:"pattern"` // the words in the file name, such as "(MAPHRA Vocal Cover)"
	Artist  string `json:"artist"`
	ID      int64  `json:"id"`
	Uses    int64  `json:"uses"`
	Created int64  `json:"created"`
}

// AddDrop creates a drop.
func (s *Store) AddDrop(ctx context.Context, d *Drop) error {
	d.Created = time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `INSERT INTO drops (name, origin, state, created) VALUES (?, ?, ?, ?)`, d.Name, d.Origin, d.State, d.Created)
	if err != nil {
		return fmt.Errorf("add drop: %w", err)
	}
	d.ID, err = res.LastInsertId()
	return err
}

// SetDrop stores the state of a drop.
func (s *Store) SetDrop(ctx context.Context, d *Drop) error {
	others, err := json.Marshal(d.Others)
	if err != nil {
		return fmt.Errorf("update drop: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE drops SET state = ?, message = ?, bytes = ?, others = ?, finished = ? WHERE id = ?`, d.State, d.Message, d.Bytes, others, d.Finished, d.ID); err != nil {
		return fmt.Errorf("update drop: %w", err)
	}
	return nil
}

func (s *Store) drops(ctx context.Context, where string, args ...any) ([]*Drop, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, origin, state, message, bytes, others, created, finished FROM drops `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("read drops: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []*Drop{}
	for rows.Next() {
		d, others := &Drop{}, ""
		if err := rows.Scan(&d.ID, &d.Name, &d.Origin, &d.State, &d.Message, &d.Bytes, &others, &d.Created, &d.Finished); err != nil {
			return nil, fmt.Errorf("read drops: %w", err)
		}
		if err := json.Unmarshal([]byte(others), &d.Others); err != nil {
			return nil, fmt.Errorf("read drops: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Drops returns the newest drops.
func (s *Store) Drops(ctx context.Context, limit int) ([]*Drop, error) {
	return s.drops(ctx, `ORDER BY id DESC LIMIT ?`, limit)
}

// DropsIn returns the drops in a state, oldest first.
func (s *Store) DropsIn(ctx context.Context, state string) ([]*Drop, error) {
	return s.drops(ctx, `WHERE state = ? ORDER BY id`, state)
}

// Drop returns one drop, or nil.
func (s *Store) Drop(ctx context.Context, id int64) (*Drop, error) {
	ds, err := s.drops(ctx, `WHERE id = ?`, id)
	if err != nil || len(ds) == 0 {
		return nil, err
	}
	return ds[0], nil
}

// AddFiles registers the audio files of a drop. Files that are already known
// stay as they are, so a restarted job can call it again.
func (s *Store) AddFiles(ctx context.Context, fs []*File) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, f := range fs {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO files (drop_id, path, disk, state) VALUES (?, ?, ?, ?)`, f.DropID, f.Path, f.Disk, FileNew); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetFiles stores the state of files.
func (s *Store) SetFiles(ctx context.Context, fs ...*File) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, f := range fs {
			if _, err := tx.ExecContext(ctx, `UPDATE files SET disk = ?, sha256 = ?, state = ?, note = ?, result = ?, question_id = ? WHERE id = ?`, f.Disk, f.SHA256, f.State, f.Note, f.Result, f.QuestionID, f.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) files(ctx context.Context, where string, args ...any) ([]*File, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, drop_id, path, disk, sha256, state, note, result, question_id FROM files `+where+` ORDER BY path`, args...)
	if err != nil {
		return nil, fmt.Errorf("read files: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []*File{}
	for rows.Next() {
		f := &File{}
		if err := rows.Scan(&f.ID, &f.DropID, &f.Path, &f.Disk, &f.SHA256, &f.State, &f.Note, &f.Result, &f.QuestionID); err != nil {
			return nil, fmt.Errorf("read files: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// FilesOf returns the files of a drop.
func (s *Store) FilesOf(ctx context.Context, drop int64) ([]*File, error) {
	return s.files(ctx, `WHERE drop_id = ?`, drop)
}

// FilesFor returns the files that wait for a question.
func (s *Store) FilesFor(ctx context.Context, question int64) ([]*File, error) {
	return s.files(ctx, `WHERE question_id = ? AND state = 'asked'`, question)
}

// File returns one file, or nil.
func (s *Store) File(ctx context.Context, id int64) (*File, error) {
	fs, err := s.files(ctx, `WHERE id = ?`, id)
	if err != nil || len(fs) == 0 {
		return nil, err
	}
	return fs[0], nil
}

// Totals are the numbers next to the page names.
func (s *Store) Totals(ctx context.Context) (inbox, songs, atticFiles int, atticBytes int64, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM questions WHERE state = 'open'), (SELECT count(*) FROM tracks),
		(SELECT count(*) FROM attic), (SELECT coalesce(sum(size), 0) FROM attic)`).Scan(&inbox, &songs, &atticFiles, &atticBytes)
	return inbox, songs, atticFiles, atticBytes, err
}

// Songs counts the library.
func (s *Store) Songs(ctx context.Context) (n int, err error) {
	return n, s.db.QueryRowContext(ctx, `SELECT count(*) FROM tracks`).Scan(&n)
}

// HideGap keeps an incomplete album off the list, or puts it back on.
func (s *Store) HideGap(ctx context.Context, release string, hide bool) error {
	stmt := `DELETE FROM hidden_gaps WHERE release = ?`
	if hide {
		stmt = `INSERT OR IGNORE INTO hidden_gaps (release) VALUES (?)`
	}
	_, err := s.db.ExecContext(ctx, stmt, release)
	return err
}

// HiddenGaps returns the releases that nobody wants to complete.
func (s *Store) HiddenGaps(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT release FROM hidden_gaps`)
	if err != nil {
		return nil, fmt.Errorf("read gaps: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read gaps: %w", err)
		}
		out[id] = true
	}
	return out, rows.Err()
}

// IsAsked says whether another file with the same bytes waits in the inbox.
func (s *Store) IsAsked(ctx context.Context, sha256 string, except int64) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM files WHERE state = 'asked' AND sha256 = ? AND sha256 <> '' AND id <> ?`, sha256, except).Scan(&n)
	return n > 0, err
}

// CountFiles counts the files of a drop by state.
func (s *Store) CountFiles(ctx context.Context, drop int64) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT state, count(*) FROM files WHERE drop_id = ? GROUP BY state`, drop)
	if err != nil {
		return nil, fmt.Errorf("count files: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int{}
	for rows.Next() {
		var state string
		var n int
		if err := rows.Scan(&state, &n); err != nil {
			return nil, fmt.Errorf("count files: %w", err)
		}
		out[state] = n
	}
	return out, rows.Err()
}

// Ask stores a question together with the files that wait for it.
func (s *Store) Ask(ctx context.Context, q *Question, fs []*File) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		q.State, q.Created = "open", time.Now().Unix()
		res, err := tx.ExecContext(ctx, `INSERT INTO questions (drop_id, why, title, body, state, created) VALUES (?, ?, ?, ?, ?, ?)`, q.DropID, q.Why, q.Title, []byte(q.Body), q.State, q.Created)
		if err != nil {
			return err
		}
		if q.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		for _, f := range fs {
			f.State, f.QuestionID, f.Note = FileAsked, q.ID, q.Why
			if _, err := tx.ExecContext(ctx, `UPDATE files SET state = ?, question_id = ?, note = ? WHERE id = ?`, f.State, f.QuestionID, f.Note, f.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// Answered closes a question.
func (s *Store) Answered(ctx context.Context, id int64, answer string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE questions SET state = 'answered', answer = ?, answered = unixepoch() WHERE id = ?`, answer, id)
	return err
}

func (s *Store) questions(ctx context.Context, where string, args ...any) ([]*Question, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, drop_id, why, title, body, state, answer, created, answered FROM questions `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("read questions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []*Question{}
	for rows.Next() {
		q, body := &Question{}, []byte(nil)
		if err := rows.Scan(&q.ID, &q.DropID, &q.Why, &q.Title, &body, &q.State, &q.Answer, &q.Created, &q.Answered); err != nil {
			return nil, fmt.Errorf("read questions: %w", err)
		}
		q.Body = body
		out = append(out, q)
	}
	return out, rows.Err()
}

// OpenQuestions returns the inbox, oldest first.
func (s *Store) OpenQuestions(ctx context.Context) ([]*Question, error) {
	return s.questions(ctx, `WHERE state = 'open' ORDER BY id`)
}

// Question returns one question, or nil.
func (s *Store) Question(ctx context.Context, id int64) (*Question, error) {
	qs, err := s.questions(ctx, `WHERE id = ?`, id)
	if err != nil || len(qs) == 0 {
		return nil, err
	}
	return qs[0], nil
}

// Rules returns all rules, longest pattern first.
func (s *Store) Rules(ctx context.Context) ([]*Rule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, pattern, artist, uses, created FROM rules ORDER BY length(pattern) DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("read rules: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []*Rule{}
	for rows.Next() {
		r := &Rule{}
		if err := rows.Scan(&r.ID, &r.Pattern, &r.Artist, &r.Uses, &r.Created); err != nil {
			return nil, fmt.Errorf("read rules: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AddRule stores a rule; the same pattern again changes its artist.
func (s *Store) AddRule(ctx context.Context, pattern, artist string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO rules (pattern, artist, created) VALUES (?, ?, unixepoch()) ON CONFLICT (pattern) DO UPDATE SET artist = excluded.artist`, pattern, artist)
	return err
}

// UsedRule counts a use.
func (s *Store) UsedRule(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE rules SET uses = uses + 1 WHERE id = ?`, id)
	return err
}

// DeleteRule removes a rule.
func (s *Store) DeleteRule(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM rules WHERE id = ?`, id)
	return err
}

// Backup writes a consistent copy of the database to path, which must not
// exist yet.
func (s *Store) Backup(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}

// Reopen puts files that wait for an answer back into the queue, as if they
// had just arrived. Files that came back from the attic stay: sleeve had its
// say about them. So do the files of a drop that is being worked on.
func (s *Store) Reopen(ctx context.Context) (int, error) {
	n := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		const open = `SELECT id FROM questions WHERE state = 'open' AND why != 'restored' AND drop_id NOT IN (SELECT id FROM drops WHERE state IN ('working', 'receiving'))`
		if _, err := tx.ExecContext(ctx, `UPDATE drops SET state = ? WHERE id IN (SELECT drop_id FROM questions WHERE id IN (`+open+`))`, DropWaiting); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE files SET state = ?, question_id = 0, note = '' WHERE state = ? AND question_id IN (`+open+`)`, FileNew, FileAsked)
		if err != nil {
			return err
		}
		if files, err := res.RowsAffected(); err == nil {
			n = int(files)
		}
		_, err = tx.ExecContext(ctx, `UPDATE questions SET state = 'again', answered = unixepoch() WHERE id IN (`+open+`)`)
		return err
	})
	return n, err
}
