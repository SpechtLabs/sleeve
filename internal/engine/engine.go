// Package engine runs drops through the pipeline: check, identify, tag,
// verify, place. It's the only part that touches the library.
package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/spechtlabs/sleeve/internal/acousticbrainz"
	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/cover"
	"github.com/spechtlabs/sleeve/internal/listenbrainz"
	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
)

// Config says where things are.
type Config struct {
	// Library is the folder that Jellyfin reads.
	Library string
	// Work is sleeve's own folder. It has to be on the same file system as
	// the library, or renames fail.
	Work string
	// Books is the folder for audiobooks, on the same mount. Without it,
	// sleeve treats them like music.
	Books string
	// Workers is the number of files checked at the same time.
	Workers int
	// Share sends matches that a person made to AcoustID.
	Share bool
	// Details looks genre, tempo and mood up on ListenBrainz and AcousticBrainz.
	Details bool
}

// Notifier hears about new music, such as a media server that should scan.
type Notifier interface {
	Changed(ctx context.Context, dirs []string)
}

// Engine processes one drop at a time.
type Engine struct {
	DB       *store.Store
	MB       *musicbrainz.Client
	AcoustID *acoustid.Client
	Covers   *cover.Client
	Store    match.Catalog // a second opinion, or nil
	Genres   *listenbrainz.Client
	Sounds   *acousticbrainz.Client
	Log      *slog.Logger
	Notify   Notifier
	Events   *Hub
	// beforeMove lets a test cut the power between two renames.
	beforeMove func(n int)
	wake       chan struct{}
	paused     map[int64]pause // by drop; only the queue uses it
	jobs       jobs
	lookup     atomic.Pointer[Lookup]
	searched   atomic.Pointer[Lookup] // for the albums of singles
	nextShare  time.Time              // only the queue uses it
	cfg        Config
	mu         sync.Mutex          // guards the library
	seen       map[string]sighting // files that the library doesn't know
	following  sync.Mutex          // guards seen
}

// Folders below Config.Work.
const (
	incomingDir = "incoming"
	workDir     = "work"
	atticDir    = "attic"
)

// New prepares the folders and proves that renames between them work.
func New(cfg Config, db *store.Store, mb *musicbrainz.Client, ac *acoustid.Client, covers *cover.Client, log *slog.Logger) (*Engine, error) {
	e := &Engine{DB: db, MB: mb, AcoustID: ac, Covers: covers, Log: log, Events: NewHub(), wake: make(chan struct{}, 1), jobs: jobs{wake: make(chan struct{}, 1)}, cfg: cfg, paused: map[int64]pause{}}
	for _, d := range []string{cfg.Library, e.incoming(), e.work(), e.attic(), e.WatchedDir()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, fmt.Errorf("create folder: %w", err)
		}
	}
	if err := e.tryRename(cfg.Library); err != nil {
		return e, err
	}
	return e, e.prepareBooks()
}

func (e *Engine) incoming() string { return filepath.Join(e.cfg.Work, incomingDir) }
func (e *Engine) work() string     { return filepath.Join(e.cfg.Work, workDir) }
func (e *Engine) attic() string    { return filepath.Join(e.cfg.Work, atticDir) }

// DropDir is where the files of a drop arrive.
func (e *Engine) DropDir(id int64) string {
	return filepath.Join(e.incoming(), fmt.Sprintf("%06d", id))
}

// LibraryPath returns the full path of a song.
func (e *Engine) LibraryPath(rel string) string {
	return filepath.Join(e.cfg.Library, filepath.FromSlash(rel))
}

// AtticPath returns the full path of a file in the attic.
func (e *Engine) AtticPath(rel string) string {
	return filepath.Join(e.attic(), filepath.FromSlash(rel))
}

// tryRename fails early if a folder and the work folder aren't on the same
// mount: a rename has to be able to move an album in one step.
func (e *Engine) tryRename(folder string) error {
	probe := filepath.Join(e.work(), ".rename-test")
	target := filepath.Join(folder, ".sleeve-rename-test")
	if err := os.WriteFile(probe, nil, 0o600); err != nil {
		return fmt.Errorf("write to the work folder: %w", err)
	}
	if err := os.Rename(probe, target); err != nil {
		return errors.Join(fmt.Errorf("%s and the work folder must be on one mount: %w", folder, err), os.Remove(probe))
	}
	return os.Remove(target)
}

// Wake tells the engine that there's something to do.
func (e *Engine) Wake() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

const idlePoll = time.Minute

// Run processes drops until the context ends. First it finishes what a crash
// interrupted.
func (e *Engine) Run(ctx context.Context) error {
	if err := e.Recover(ctx); err != nil {
		return err
	}
	for {
		if err := e.Pending(ctx); err != nil && ctx.Err() == nil {
			e.Log.ErrorContext(ctx, "drops failed", slog.Any("error", err))
		}
		if err := e.sendShares(ctx); err != nil && ctx.Err() == nil {
			e.Log.ErrorContext(ctx, "sharing matches failed", slog.Any("error", err))
		}
		t := time.NewTimer(idlePoll)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil
		case <-e.wake:
			t.Stop()
		case <-t.C:
		}
	}
}

// Recover finishes interrupted changes and queues interrupted drops again.
func (e *Engine) Recover(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	cs, err := e.DB.Unfinished(ctx)
	if err != nil {
		return err
	}
	for _, c := range cs {
		e.Log.InfoContext(ctx, "finishing an interrupted change", slog.String("title", c.Title))
		if err := e.finish(ctx, c); err != nil {
			return err
		}
	}
	// Whatever is left in the work folder belongs to a change that was never
	// written down. The originals are still in incoming.
	if err := os.RemoveAll(e.work()); err != nil {
		return fmt.Errorf("clean the work folder: %w", err)
	}
	if err := os.MkdirAll(e.work(), 0o750); err != nil {
		return fmt.Errorf("create the work folder: %w", err)
	}
	return nil
}

// Interrupted returns the drops that still need work, oldest first.
func (e *Engine) Interrupted(ctx context.Context) ([]*store.Drop, error) {
	working, err := e.DB.DropsIn(ctx, store.DropWorking)
	if err != nil {
		return nil, err
	}
	waiting, err := e.DB.DropsIn(ctx, store.DropWaiting)
	return append(working, waiting...), err
}

// Pending processes every waiting drop, including those that a restart
// interrupted. It skips drops whose break isn't over.
func (e *Engine) Pending(ctx context.Context) error {
	ds, err := e.Interrupted(ctx)
	if err != nil {
		return err
	}
	for _, d := range ds {
		if time.Now().Before(e.paused[d.ID].until) {
			continue
		}
		if err := e.Process(ctx, d); err != nil {
			return err
		}
	}
	return nil
}

// pauses are the breaks between two tries of a drop. An overloaded service
// recovers sooner if it's asked less.
var pauses = []time.Duration{time.Minute, 2 * time.Minute, 5 * time.Minute, 15 * time.Minute}

type pause struct {
	until time.Time
	n     int
}

// pause decides when to try a drop again. The breaks grow while nothing gets
// through at all, and start over once something does.
func (e *Engine) pause(d *store.Drop, progress bool) time.Duration {
	n := e.paused[d.ID].n
	if progress {
		n = 0
	}
	wait := pauses[min(n, len(pauses)-1)]
	e.paused[d.ID] = pause{until: time.Now().Add(wait), n: n + 1}
	return wait
}

// answers counts what the services answered so far.
func (e *Engine) answers() int { return e.MB.Answers() + e.AcoustID.Answers() + e.Covers.Answers() }

// Process runs one drop. A problem with the drop itself ends up in its state,
// not in the returned error.
func (e *Engine) Process(ctx context.Context, d *store.Drop) error {
	d.State, d.Message = store.DropWorking, ""
	if err := e.setDrop(ctx, d); err != nil {
		return err
	}
	before := e.answers()
	err := e.follow(ctx)
	if err == nil {
		err = e.process(ctx, d)
	}
	if ctx.Err() != nil {
		return ctx.Err() // it continues after the restart
	}
	if errors.Is(err, music.ErrUnreachable) || errors.Is(err, acoustid.ErrKey) {
		wait := e.pause(d, e.answers() > before)
		e.Log.WarnContext(ctx, "drop is paused", slog.Int64("drop", d.ID), slog.Duration("next_try_in", wait), slog.Any("error", err))
		d.State, d.Message = store.DropWaiting, pausedMessage(err)
		return e.setDrop(ctx, d)
	}
	delete(e.paused, d.ID)
	d.State, d.Finished = store.DropDone, time.Now().Unix()
	if err != nil {
		e.Log.ErrorContext(ctx, "drop failed", slog.Int64("drop", d.ID), slog.Any("error", err))
		d.State, d.Message = store.DropFailed, err.Error()
	}
	return e.setDrop(ctx, d)
}

// Retry puts a failed drop back into the queue.
func (e *Engine) Retry(ctx context.Context, id int64) error {
	d, err := e.DB.Drop(ctx, id)
	if err != nil || d == nil || d.State != store.DropFailed {
		return err
	}
	d.State, d.Message = store.DropWaiting, ""
	if err := e.setDrop(ctx, d); err != nil {
		return err
	}
	e.Wake()
	return nil
}

// Again identifies everything in the inbox once more. It helps after an update
// that recognizes more, or once MusicBrainz knows an album. What's still unclear
// comes back as a question. It returns the number of files.
func (e *Engine) Again(ctx context.Context) (int, error) {
	e.mu.Lock()
	n, err := e.DB.Reopen(ctx)
	e.mu.Unlock()
	if err != nil {
		return 0, fmt.Errorf("empty the inbox: %w", err)
	}
	e.Events.Send(Event{Kind: "inbox"})
	e.Wake()
	return n, nil
}

func (e *Engine) setDrop(ctx context.Context, d *store.Drop) error {
	if err := e.DB.SetDrop(ctx, d); err != nil {
		return err
	}
	e.Events.Send(Event{Kind: "drop", Drop: d.ID, State: d.State, Message: d.Message})
	return nil
}

func (e *Engine) process(ctx context.Context, d *store.Drop) error {
	rows, err := e.receive(ctx, d)
	if err != nil {
		return err
	}
	// What was put aside must not count as the better copy of what's left.
	rows = slices.DeleteFunc(rows, func(r *store.File) bool {
		return r.State == store.FileAttic || r.State == store.FileUndone || settledBook(r)
	})
	files, err := e.check(ctx, d, rows)
	if err != nil {
		return err
	}
	if rows, files, err = e.labeledBooks(ctx, d, rows, files); err != nil {
		return err
	}
	m := &match.Matcher{MB: e.MB, Store: e.Store, Name: d.Name, Asked: e.AcoustID.Asks()}
	if m.Hits, err = e.listen(ctx, d, files); err != nil {
		return err
	}
	e.step(d, StepIdentify, 0, len(files))
	ds, err := m.Decide(ctx, files)
	if err != nil {
		return err
	}
	return e.place(ctx, d, rows, ds)
}

func (e *Engine) step(d *store.Drop, step string, done, total int) {
	e.Events.Send(Event{Kind: "step", Drop: d.ID, Step: step, Done: done, Total: total})
}

// pausedMessage names the service that doesn't answer.
func pausedMessage(err error) string {
	if errors.Is(err, acoustid.ErrKey) {
		return "AcoustID doesn't accept sleeve's keys. Since 2027 it needs your personal key too: copy it from acoustid.org/api-key, set SLEEVE_ACOUSTID_USER_KEY and recreate the container. Your files are safe."
	}
	who := "A service on the internet"
	for _, name := range []string{"MusicBrainz", "AcoustID", "Cover Art Archive"} {
		if strings.Contains(err.Error(), name) {
			who = name
			break
		}
	}
	return who + " is overloaded or can't be reached. sleeve tries again by itself, less often the longer it takes; other drops go on."
}
