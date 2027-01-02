package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSongsMovedByHandStayKnown(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("one", ".flac", 1, 2, 3, 4))
	look := func() {
		t.Helper()
		if err := b.e.follow(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	known := func() []string {
		t.Helper()
		paths, err := b.e.DB.TrackPaths(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return paths
	}
	before := known()
	dir := filepath.Dir(b.e.LibraryPath(before[0]))
	if err := os.Rename(dir, filepath.Join(filepath.Dir(dir), "Covers")); err != nil {
		t.Fatal(err)
	}
	look()
	moved := make([]string, len(before))
	for i, p := range before {
		moved[i] = "Odile Marrow/Covers/" + filepath.Base(p)
	}
	b.want("library", known(), moved...)

	// A new file may still be on its way, and one that isn't music stays out.
	b.song("new/Low Tide.mp3", 5, 14, "Low Tide", "Wren Okafor", "Singles")
	for name, from := range map[string]string{"Low Tide.mp3": filepath.Join(b.src, "new/Low Tide.mp3"), "Broken.mp3": ""} {
		body := []byte("no music")
		if from != "" {
			var err error
			if body, err = os.ReadFile(from); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(filepath.Dir(dir), name), body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	look()
	b.want("library", known(), moved...)
	look()
	b.want("library", known(), append(moved, "Odile Marrow/Low Tide.mp3")...)

	if err := os.RemoveAll(filepath.Join(filepath.Dir(dir), "Covers")); err != nil {
		t.Fatal(err)
	}
	look()
	b.want("library", known(), "Odile Marrow/Low Tide.mp3")
}
