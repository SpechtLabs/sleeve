package store_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/spechtlabs/sleeve/internal/store"
)

func TestDatabaseFromAnOlderVersion(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sleeve.db")
	db, err := sql.Open("sqlite", "file:"+p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `CREATE TABLE files (id INTEGER PRIMARY KEY, drop_id INTEGER NOT NULL, path TEXT NOT NULL, disk TEXT NOT NULL, sha256 TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT '', question_id INTEGER NOT NULL DEFAULT 0, UNIQUE (drop_id, path));
		INSERT INTO files (drop_id, path, disk, state, note, result) VALUES (1, 'untitled.mp3', '', 'known', 'same', 'A/Singles/B.mp3')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time there's nothing left to update
		s, err := store.Open(t.Context(), p)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.ReplaceTracks(t.Context(), []store.Track{{Path: "A/Singles/B.mp3", Dir: "A/Singles"}}); err != nil {
			t.Fatal(err)
		}
		f, more, err := s.FoundIn(t.Context(), 1, 5)
		if err != nil || len(f) != 1 || more != 0 || f[0].Path != "A/Singles/B.mp3" {
			t.Errorf("found %+v, %d more, %v", f, more, err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
