package engine

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAJobSurvivesARestartAndSkipsBadSongs(t *testing.T) {
	b := newBench(t)
	b.archive()
	b.drop(b.rip("rip", ".flac", 1, 2, 3, 4))
	b.e.cfg.Details = true
	if err := b.e.lookUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	songs := paths(".flac", 1, 2, 3, 4)
	// One file is damaged on the disk after sleeve has read it.
	if err := os.WriteFile(b.e.LibraryPath(songs[1]), []byte("no music"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := b.e.StartJob(t.Context(), JobDetails, append(songs, "gone/song.flac")); err != nil {
		t.Fatal(err)
	}
	if err := b.e.StartJob(t.Context(), JobDetails, songs); !errors.Is(err, ErrAnswer) {
		t.Errorf("a second job: %v", err)
	}
	// sleeve stops before it has begun. The next start finds the job.
	b.e.jobs.now = nil
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- b.e.RunJobs(ctx) }()
	for start := time.Now(); b.e.Job() == nil || !b.e.Job().Finished; time.Sleep(10 * time.Millisecond) {
		if time.Since(start) > 30*time.Second {
			t.Fatalf("still at %+v", b.e.Job())
		}
	}
	stop()
	if err := <-ended; err != nil {
		t.Fatal(err)
	}
	if j := b.e.Job(); j.Done != 5 || j.Total != 5 || j.Changed != 3 || j.Failed != 1 || !strings.Contains(j.Problem, songs[1]) {
		t.Errorf("%+v", j)
	}
	changes, err := b.e.DB.History(t.Context(), 0, 10)
	if err != nil || len(changes) != 3 { // the drop, the first song, and the two after the damaged one
		t.Errorf("%d changes, %v", len(changes), err)
	}
	if set := b.tags(songs[0]); set.Genre != "Dream Pop" {
		t.Errorf("genre %q", set.Genre)
	}
	if err := b.e.StopJob(t.Context()); err != nil || b.e.Job() != nil {
		t.Errorf("nobody can close it: %v", err)
	}
}

func TestAJobStops(t *testing.T) {
	b := newBench(t)
	if err := b.e.StartJob(t.Context(), "dance", []string{"a"}); !errors.Is(err, ErrAnswer) {
		t.Errorf("an unknown job: %v", err)
	}
	if err := b.e.StartJob(t.Context(), JobAlbums, []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if err := b.e.StopJob(t.Context()); err != nil {
		t.Fatal(err)
	}
	b.e.workOnJob(t.Context())
	if j := b.e.Job(); !j.Finished || j.Done != 0 {
		t.Errorf("%+v", j)
	}
}
