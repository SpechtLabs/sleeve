package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/spechtlabs/sleeve/internal/store"
)

func TestBackupKeepsSevenDays(t *testing.T) {
	b := newBench(t)
	dir := filepath.Join(b.root, "backup")
	for day := range 9 {
		for range 2 { // the second one on a day does nothing
			if err := b.e.backup(t.Context(), dir, fmt.Sprintf("2026-01-%02d", day+1)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "my-notes.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := b.e.backup(t.Context(), dir, "2026-01-10"); err != nil {
		t.Fatal(err)
	}
	got := tree(dir)
	if len(got) != 8 || got[0] != "my-notes.txt" || got[1] != "sleeve-2026-01-04.db" {
		t.Errorf("backups: %q", got)
	}
	db, err := store.Open(t.Context(), filepath.Join(dir, "sleeve-2026-01-10.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.AllTracks(t.Context()); err != nil {
		t.Error(err)
	}
	_ = db.Close()
}
