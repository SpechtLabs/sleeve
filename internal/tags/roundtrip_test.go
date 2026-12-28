package tags

import (
	"context"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/spechtlabs/sleeve/internal/audio"
)

// TestRoundTripArchive writes tags into copies of real files and compares
// the samples. It runs only with SLEEVE_ARCHIVE set to a music folder, and
// SLEEVE_SAMPLE says how many files of each type it takes.
func TestRoundTripArchive(t *testing.T) {
	root := os.Getenv("SLEEVE_ARCHIVE")
	if root == "" {
		t.Skip("SLEEVE_ARCHIVE isn't set")
	}
	limit, err := strconv.Atoi(os.Getenv("SLEEVE_SAMPLE"))
	if err != nil {
		limit = 20
	}
	byType := map[string][]string{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return err
		}
		switch ext := strings.ToLower(filepath.Ext(p)); ext {
		case ".flac", ".mp3", ".opus", ".m4a":
			byType[ext] = append(byType[ext], p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rng, img := rand.New(rand.NewPCG(1, 2)), cover(t)
	slots, wg := make(chan struct{}, runtime.NumCPU()/2), sync.WaitGroup{}
	for ext, files := range byType {
		rng.Shuffle(len(files), func(i, j int) { files[i], files[j] = files[j], files[i] })
		files = files[:min(limit, len(files))]
		t.Logf("%s: %d files", ext, len(files))
		for _, src := range files {
			wg.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				dst := filepath.Join(t.TempDir(), "x"+ext)
				if out, err := exec.Command("cp", src, dst).CombinedOutput(); err != nil {
					t.Errorf("copy: %s", out)
					return
				}
				if err := os.Chmod(dst, 0o600); err != nil {
					t.Error(err)
					return
				}
				f, _, err := audio.Probe(context.Background(), dst)
				if err != nil {
					t.Errorf("%s: %v", src, err)
					return
				}
				before, _, _ := audio.SampleMD5(context.Background(), dst, f.Channels)
				if err := Write(dst, f.Codec, full, img); err != nil {
					t.Errorf("%s: %v", src, err)
					return
				}
				after, _, _ := audio.SampleMD5(context.Background(), dst, f.Channels)
				if before != after {
					t.Errorf("audio changed: %s", src)
				}
				if got, err := Read(dst); err != nil || got.Title != full.Title || got.Album != full.Album || len(Cover(dst)) != len(img) {
					t.Errorf("tags of %s: %+v %v", src, got, err)
				}
			})
		}
	}
	wg.Wait()
}
