package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spechtlabs/sleeve/internal/store"
)

// Kinds of changes, as the history shows them.
const (
	KindAdded    = "added"
	KindReplaced = "replaced"
	KindFilled   = "filled"
	KindAside    = "aside" // files went to the attic, the library stayed as it was
	KindUndo     = "undo"
	KindRestored = "restored"
	KindEdited   = "edited" // tags, names or covers of songs in the library
	KindNumbered = "ids"    // songs got an ID, which changes nothing that a person sees
)

var (
	errOccupied = errors.New("there is already a file with this name")
	errLater    = errors.New("a later change touched the same files; undo that one first")
	errNoUndo   = errors.New("this change can't be undone")
	errGone     = errors.New("a file isn't where sleeve left it")
)

// apply writes a change down and then carries it out.
func (e *Engine) apply(ctx context.Context, c *store.Change) error {
	for _, m := range c.Moves { // look first, so a clash changes nothing
		if _, err := os.Lstat(m.To); err == nil && !slices.ContainsFunc(c.Moves, func(x store.Move) bool { return strings.EqualFold(x.From, m.To) }) {
			return fmt.Errorf("%s: %w", m.To, errOccupied)
		}
	}
	if err := e.DB.PlanChange(ctx, c); err != nil {
		return err
	}
	// From here on the change has to finish, now or after a restart.
	return e.finish(context.WithoutCancel(ctx), c)
}

// finish carries out a planned change. It can run again after a crash at any
// point: a rename that has already happened has no source anymore.
func (e *Engine) finish(ctx context.Context, c *store.Change) error {
	touched := map[string]bool{}
	for i, m := range c.Moves {
		if e.beforeMove != nil {
			e.beforeMove(i)
		}
		if e.outside(m.To) && exists(m.To) {
			continue // it happened before a crash, and what's at the old place now is the new file
		}
		if _, err := os.Lstat(m.From); os.IsNotExist(err) {
			if _, err := os.Lstat(m.To); err != nil {
				return fmt.Errorf("%s: %w", m.From, errGone)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(m.To), 0o755); err != nil { //nolint:gosec // the media server reads it as another user
			return fmt.Errorf("create folder: %w", err)
		}
		if err := os.Rename(m.From, m.To); err != nil {
			return fmt.Errorf("move file: %w", err)
		}
		touched[filepath.Dir(m.From)], touched[filepath.Dir(m.To)] = true, true
	}
	if e.beforeMove != nil {
		e.beforeMove(len(c.Moves))
	}
	for d := range touched {
		syncDir(d)
	}
	if err := e.DB.FinishChange(ctx, c); err != nil {
		return err
	}
	c.State = store.ChangeDone
	for _, p := range c.Spent {
		if below(p, e.incoming()) || below(p, e.work()) {
			_ = os.Remove(p) // the same audio is in the library; a leftover does no harm
		}
	}
	var dirs []string
	visit := func(dir string) {
		if !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
			e.tidy(dir)
		}
	}
	for _, t := range slices.Concat(c.Added, c.Removed) {
		visit(t.Dir)
	}
	for i := range c.Edits {
		visit(path.Dir(c.Edits[i].From))
		visit(path.Dir(c.Edits[i].To))
	}
	e.tellBooks(ctx, c)
	if len(dirs) > 0 {
		e.Events.Send(Event{Kind: eventLibrary})
		if e.Notify != nil {
			e.Notify.Changed(ctx, dirs)
		}
	}
	return nil
}

func below(p, dir string) bool { return strings.HasPrefix(p, dir+string(filepath.Separator)) }

// outside reports whether a path belongs to sleeve's own folder. Every name
// there is used once, so a file that has arrived there won't move again.
func (e *Engine) outside(p string) bool { return below(p, e.attic()) || below(p, e.work()) }

// tidy removes a library folder that has only its cover left.
func (e *Engine) tidy(dir string) {
	full := e.LibraryPath(dir)
	es, err := os.ReadDir(full)
	if err != nil {
		return
	}
	for _, x := range es {
		if x.Name() != coverFile && x.Name() != ".DS_Store" {
			return
		}
	}
	if os.RemoveAll(full) == nil && path.Dir(dir) != "." {
		_ = os.Remove(filepath.Dir(full)) // works only if the artist has nothing else
	}
}

// toAttic plans the way of a file into the attic.
func (e *Engine) toAttic(c *store.Change, from, was, why, title string, size int64) string {
	rel := path.Join(fmt.Sprintf("%06d", c.DropID), was)
	extension := path.Ext(rel)
	for n := 2; ; n++ {
		_, err := os.Lstat(e.AtticPath(rel))
		if err != nil && !slices.ContainsFunc(c.Attic, func(a store.AtticEntry) bool { return a.Path == rel }) {
			break
		}
		rel = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(path.Join(fmt.Sprintf("%06d", c.DropID), was), extension), n, extension)
	}
	c.Moves = append(c.Moves, store.Move{From: from, To: e.AtticPath(rel), Size: size})
	c.Attic = append(c.Attic, store.AtticEntry{Path: rel, Was: was, Why: why, Title: title, DropID: c.DropID, Size: size})
	return rel
}

// Undo takes a change back: what it added goes to the attic, and what it
// replaced returns to the library.
func (e *Engine) Undo(ctx context.Context, id int64) error {
	if err := e.undo(ctx, id); err != nil {
		return err
	}
	c, err := e.DB.Change(ctx, id)
	if err != nil || c == nil {
		return err
	}
	ids := make([]int64, 0, len(c.Settled))
	for _, s := range c.Settled {
		ids = append(ids, s.ID)
	}
	return e.DB.CancelShares(ctx, ids...)
}

func (e *Engine) undo(ctx context.Context, id int64) error {
	c, err := e.DB.Change(ctx, id)
	if err != nil {
		return err
	}
	if c != nil && c.Kind == KindAside {
		return e.undoAside(ctx, c)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if c, err = e.DB.Change(ctx, id); err != nil { // again, now that nobody else can change it
		return err
	}
	if c == nil || c.State != store.ChangeDone || c.Undone > 0 || c.Kind == KindUndo || c.Kind == KindNumbered {
		return errNoUndo
	}
	if c.Kind == KindEdited {
		return e.undoEdits(ctx, c)
	}
	if c.Kind == KindBook {
		return e.undoBook(ctx, c)
	}
	u := &store.Change{Kind: KindUndo, DropID: c.DropID, Title: c.Title, Dir: c.Dir, Undoes: c.ID}
	for i := range c.Added {
		t := &c.Added[i]
		now, err := e.DB.Track(ctx, t.Path)
		if err != nil {
			return err
		}
		if now == nil || now.File.SHA256 != t.File.SHA256 && (now.File.SampleMD5 != t.File.SampleMD5 || !unchanged(&now.Tags, &t.Tags)) {
			return errLater
		}
		e.toAttic(u, e.LibraryPath(t.Path), t.Path, "undone", t.Tags.Artist+" - "+t.Tags.Title, t.File.Size)
		u.Removed = append(u.Removed, *t)
	}
	for _, a := range c.Attic {
		if !slices.ContainsFunc(c.Removed, func(t store.Track) bool { return t.Path == a.Was }) {
			continue // it never was in the library
		}
		u.Moves = append(u.Moves, store.Move{From: e.AtticPath(a.Path), To: e.LibraryPath(a.Was), Size: a.Size})
		u.Emptied = append(u.Emptied, a)
	}
	for _, m := range u.Moves {
		if _, err := os.Lstat(m.From); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(m.From), errGone)
		}
	}
	u.Added = c.Removed
	for _, s := range c.Settled {
		if s.State == store.FileShelved {
			u.Settled = append(u.Settled, store.Settled{ID: s.ID, State: store.FileUndone, Note: "undone"})
		}
	}
	return e.apply(ctx, u)
}

// EmptyAttic deletes files from the attic for good. Only a person calls this.
func (e *Engine) EmptyAttic(ctx context.Context, paths []string) (freed int64, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	all, err := e.DB.Attic(ctx)
	if err != nil {
		return 0, err
	}
	for _, a := range all { // only paths that the attic knows
		if !slices.Contains(paths, a.Path) {
			continue
		}
		if err := os.Remove(e.AtticPath(a.Path)); err != nil && !os.IsNotExist(err) {
			return freed, fmt.Errorf("delete from the attic: %w", err)
		}
		if err := e.DB.ForgetAttic(ctx, a.Path); err != nil {
			return freed, err
		}
		freed += a.Size
		for d := path.Dir(a.Path); d != "."; d = path.Dir(d) {
			if os.Remove(e.AtticPath(d)) != nil {
				break
			}
		}
	}
	return freed, nil
}

func makeDir(p string) error {
	if err := os.MkdirAll(p, 0o750); err != nil {
		return fmt.Errorf("create folder: %w", err)
	}
	return nil
}

// whyDiscarded marks files that you put aside yourself.
const whyDiscarded = "discarded"

// CanUndo says whether taking a change back would do anything.
func CanUndo(c *store.Change) bool {
	if c.State != store.ChangeDone || c.Undone > 0 || c.Kind == KindUndo || c.Kind == KindNumbered {
		return false
	}
	return c.Kind != KindAside || slices.ContainsFunc(c.Attic, isMusic)
}

func isMusic(a store.AtticEntry) bool { return a.Why != "not-music" }

// undoAside brings files from the attic back to the inbox. They never were in
// the library.
func (e *Engine) undoAside(ctx context.Context, c *store.Change) error {
	if !CanUndo(c) {
		return errNoUndo
	}
	if done, err := e.reopen(ctx, c); done || err != nil {
		return err
	}
	var paths []string
	for _, a := range c.Attic {
		if isMusic(a) {
			paths = append(paths, a.Path)
		}
	}
	back, err := e.Restore(ctx, paths)
	if err != nil {
		return err
	}
	if len(back) == 0 {
		return errGone // you deleted them, or put them back already
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.apply(ctx, &store.Change{Kind: KindUndo, DropID: c.DropID, Title: c.Title, Dir: c.Dir, Undoes: c.ID})
}

// reopen takes back the answer "put it aside": the files return to their drop
// and the question is open again, with everything sleeve knew about it. It
// reports false if there was no question, or if a file has left the attic.
func (e *Engine) reopen(ctx context.Context, c *store.Change) (bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	now, err := e.DB.Change(ctx, c.ID) // nobody else can change it from here on
	if err != nil {
		return false, err
	}
	if now == nil || !CanUndo(now) {
		return false, errNoUndo
	}
	attic, err := e.DB.Attic(ctx)
	if err != nil {
		return false, err
	}
	rows, err := e.DB.FilesOf(ctx, c.DropID)
	if err != nil {
		return false, err
	}
	u := &store.Change{Kind: KindUndo, DropID: c.DropID, Title: c.Title, Dir: c.Dir, Undoes: c.ID, Emptied: c.Attic}
	for _, a := range c.Attic {
		if a.Why != whyDiscarded || !slices.ContainsFunc(attic, func(x store.AtticEntry) bool { return x.Path == a.Path }) {
			return false, nil
		}
		i := slices.IndexFunc(rows, func(r *store.File) bool { return r.State == store.FileAttic && r.Result == a.Path })
		if i < 0 || rows[i].QuestionID == 0 || (u.Reopens > 0 && u.Reopens != rows[i].QuestionID) {
			return false, nil
		}
		u.Reopens = rows[i].QuestionID
		u.Moves = append(u.Moves, store.Move{From: e.AtticPath(a.Path), To: rows[i].Disk, Size: a.Size})
		u.Settled = append(u.Settled, store.Settled{ID: rows[i].ID, State: store.FileAsked})
	}
	q, err := e.DB.Question(ctx, u.Reopens)
	if err != nil || q == nil {
		return false, err
	}
	for i := range u.Settled {
		u.Settled[i].Note = q.Why
	}
	if err := e.apply(ctx, u); err != nil {
		return false, err
	}
	e.Events.Send(Event{Kind: "inbox", Drop: c.DropID})
	return true, nil
}
