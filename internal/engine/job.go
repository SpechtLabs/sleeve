package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/spechtlabs/sleeve/internal/music"
)

// What a job does to its songs.
const (
	JobDetails = "details" // writes genre, tempo and mood
	JobAlbums  = "albums"  // moves singles to their albums
	JobArtists = "artists" // names artists who share a song on their own
)

const (
	eventJob = "job"
	jobKey   = "job/now"
	// jobPortion is how many songs become one entry in the history. New music
	// and edits by hand get their turn in between.
	jobPortion = 50
	// jobGiveUp is how many songs in a row may fail before the job ends. Then
	// it isn't about the songs, but about a full disk, for example.
	jobGiveUp = 10
)

// jobPause is the break while MusicBrainz doesn't answer.
var jobPause = 5 * time.Minute

// Job is work on many songs that goes on without the page, and after a restart.
type Job struct {
	Kind string `json:"kind"`
	// Problem is why the first song failed, or why the job waits or ended.
	Problem  string `json:"problem,omitempty"`
	Done     int    `json:"done"` // of Total, with those that failed or had nothing to change
	Total    int    `json:"total"`
	Changed  int    `json:"changed"`
	Failed   int    `json:"failed,omitempty"`
	Waiting  bool   `json:"waiting,omitempty"`
	Stopping bool   `json:"stopping,omitempty"`
	Finished bool   `json:"finished,omitempty"`
}

// jobs is the job and what's left of it.
type jobs struct {
	wake chan struct{}
	now  *savedJob
	mu   sync.Mutex
}

type savedJob struct {
	Songs []string `json:"songs"`
	Job
}

// Job returns the current job, or the last one until somebody has seen its end.
func (e *Engine) Job() *Job {
	e.jobs.mu.Lock()
	defer e.jobs.mu.Unlock()
	if e.jobs.now == nil {
		return nil
	}
	j := e.jobs.now.Job
	return &j
}

// StartJob works on these songs in the background.
func (e *Engine) StartJob(ctx context.Context, kind string, songs []string) error {
	if !slices.Contains([]string{JobDetails, JobAlbums, JobArtists}, kind) {
		return answer("There's no job called %q.", kind)
	}
	if len(songs) == 0 {
		return answer("No songs are selected.")
	}
	e.jobs.mu.Lock()
	if e.jobs.now != nil && !e.jobs.now.Finished {
		e.jobs.mu.Unlock()
		return answer("sleeve is still busy with the songs from before. Wait for it, or stop it first.")
	}
	e.jobs.now = &savedJob{Songs: songs, Kind: kind, Total: len(songs)}
	err := e.keepJob(ctx)
	if err != nil {
		e.jobs.now = nil
	}
	e.jobs.mu.Unlock()
	if err != nil {
		return err
	}
	e.wakeJob()
	return nil
}

// StopJob ends the job after the songs that are being written. If it has ended
// already, it's forgotten.
func (e *Engine) StopJob(ctx context.Context) error {
	e.jobs.mu.Lock()
	switch {
	case e.jobs.now == nil:
	case e.jobs.now.Finished:
		e.jobs.now = nil
	default:
		e.jobs.now.Stopping = true
	}
	err := e.keepJob(ctx)
	e.jobs.mu.Unlock()
	e.wakeJob()
	return err
}

func (e *Engine) wakeJob() {
	select {
	case e.jobs.wake <- struct{}{}:
	default:
	}
	e.Events.Send(Event{Kind: eventJob})
}

// keepJob saves the job for the next start. The caller holds the lock.
func (e *Engine) keepJob(ctx context.Context) error {
	body, err := json.Marshal(e.jobs.now)
	if err != nil {
		return fmt.Errorf("keep the job: %w", err)
	}
	return e.DB.SaveAnswer(ctx, jobKey, body)
}

// RunJobs works on the job of the last run, and then on every new one.
func (e *Engine) RunJobs(ctx context.Context) error {
	body, ok, err := e.DB.Answer(ctx, jobKey)
	if err != nil {
		return fmt.Errorf("read the job: %w", err)
	}
	if ok {
		var old *savedJob
		if err := json.Unmarshal(body, &old); err != nil {
			e.Log.WarnContext(ctx, "the job of the last run can't be read", slog.Any("error", err))
		}
		e.jobs.mu.Lock()
		if e.jobs.now == nil {
			e.jobs.now = old
		}
		e.jobs.mu.Unlock()
	}
	for {
		wait := e.workOnJob(ctx)
		var again <-chan time.Time
		if wait > 0 {
			again = time.After(wait)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-again:
		case <-e.jobs.wake:
		}
	}
}

// workOnJob goes on until the job is done, or returns how long it has to wait.
func (e *Engine) workOnJob(ctx context.Context) time.Duration {
	bad := 0 // in a row
	for size := jobPortion; ctx.Err() == nil; {
		kind, part := e.nextPart(ctx, size)
		if len(part) == 0 {
			return 0
		}
		changed, err := e.jobPart(ctx, kind, part)
		switch {
		case ctx.Err() != nil: // the next start repeats this part
			return 0
		case errors.Is(err, music.ErrUnreachable):
			e.noteJob(ctx, func(j *savedJob) { j.Waiting = true })
			return jobPause
		case err != nil && len(part) > 1:
			size = len(part) / 2 // close in on the one that fails; the others don't have to suffer
			continue
		case err != nil:
			bad++
			e.Log.WarnContext(ctx, "a song is left out", slog.String("song", part[0]), slog.Any("error", err))
			e.noteJob(ctx, func(j *savedJob) {
				j.Failed++
				if j.Problem == "" {
					j.Problem = part[0] + ": " + strings.TrimPrefix(err.Error(), ErrAnswer.Error()+": ")
				}
				if j.did(1); bad == jobGiveUp {
					j.Finished = true
				}
			})
		default:
			bad = 0
			e.noteJob(ctx, func(j *savedJob) {
				j.Changed += changed
				j.did(len(part))
			})
		}
		size = min(2*size, jobPortion)
	}
	return 0
}

// nextPart returns the next songs of the job, and ends a job without any.
func (e *Engine) nextPart(ctx context.Context, size int) (kind string, part []string) {
	e.jobs.mu.Lock()
	j := e.jobs.now
	if j == nil || j.Finished {
		e.jobs.mu.Unlock()
		return "", nil
	}
	if !j.Stopping && len(j.Songs) > 0 {
		defer e.jobs.mu.Unlock()
		return j.Kind, j.Songs[:min(size, len(j.Songs))]
	}
	end := j.Job
	e.jobs.mu.Unlock()
	e.noteJob(ctx, func(j *savedJob) { j.Finished, j.Songs = true, nil })
	e.Log.InfoContext(ctx, "the job is done", slog.String("job", end.Kind), slog.Int("changed", end.Changed), slog.Int("failed", end.Failed))
	return "", nil
}

func (e *Engine) jobPart(ctx context.Context, kind string, songs []string) (int, error) {
	run := e.WriteDetails
	switch kind {
	case JobAlbums:
		run = func(ctx context.Context, songs []string) (*Effect, error) { return e.MoveHome(ctx, songs, false) }
	case JobArtists:
		run = func(ctx context.Context, songs []string) (*Effect, error) { return e.NameArtists(ctx, songs, false) }
	}
	out, err := run(ctx, songs)
	if errors.Is(err, errNothing) { // somebody was faster, or the song is gone
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return out.Songs, nil
}

// noteJob changes the job, saves it and tells the page.
func (e *Engine) noteJob(ctx context.Context, change func(*savedJob)) {
	e.jobs.mu.Lock()
	e.jobs.now.Waiting = false
	change(e.jobs.now)
	err := e.keepJob(ctx)
	e.jobs.mu.Unlock()
	if err != nil { // the songs are written all the same
		e.Log.WarnContext(ctx, "can't save how far the job is", slog.Any("error", err))
	}
	e.Events.Send(Event{Kind: eventJob})
}

func (j *savedJob) did(n int) {
	j.Done += n
	j.Songs = j.Songs[n:]
}
