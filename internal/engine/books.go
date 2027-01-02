package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/library"
	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/store"
)

// KindBook means that an audiobook went to the folder for audiobooks.
const KindBook = "book"

// How much of an album has to sound like talking. Of 200 albums of music, the
// most talkative one reaches 0.32; audiobooks begin at 0.76. Radio plays with
// much music are in between.
const (
	surelyTalk = 0.6
	maybeTalk  = 0.4
	bookLength = 20 * 60 // seconds; below that it's too little to judge by ear
	bookFiles  = 24      // to listen to, spread over the whole book
)

var nobody = regexp.MustCompile(`(?i)^\W*(unknown|unbekannt|various|verschiedene|diverse)\b.*$`)

// Books says whether audiobooks have a folder of their own.
func (e *Engine) Books() bool { return e.cfg.Books != "" }

// BookPath returns the full path of a file of an audiobook.
func (e *Engine) BookPath(rel string) string {
	return filepath.Join(e.cfg.Books, filepath.FromSlash(rel))
}

// prepareBooks checks the folder for audiobooks. Inside the library, the
// books would count as music.
func (e *Engine) prepareBooks() error {
	if !e.Books() {
		return nil
	}
	e.cfg.Books = filepath.Clean(e.cfg.Books)
	for _, other := range []string{e.cfg.Library, e.cfg.Work} {
		if o := filepath.Clean(other); e.cfg.Books == o || below(e.cfg.Books, o) || below(o, e.cfg.Books) {
			return fmt.Errorf("the folder for audiobooks and %s can't be inside each other", other)
		}
	}
	if err := os.MkdirAll(e.cfg.Books, 0o755); err != nil { //nolint:gosec // the media server reads it as another user
		return fmt.Errorf("create folder: %w", err)
	}
	return e.tryRename(e.cfg.Books)
}

// book is a set of files that sleeve takes for an audiobook.
type book struct {
	group *match.Group
	why   string // what speaks for it
	rows  []*store.File
	files []*music.File
}

// labeledBooks takes the audiobooks out of a drop that say so themselves.
// Nobody has to look those up.
func (e *Engine) labeledBooks(ctx context.Context, d *store.Drop, rows []*store.File, files []*music.File) ([]*store.File, []*music.File, error) {
	if !e.Books() {
		return rows, files, nil
	}
	taken, err := e.DB.TakenBack(ctx, d.ID, KindBook)
	if err != nil {
		return nil, nil, err
	}
	row := map[*music.File]*store.File{}
	var fresh []*music.File
	for i, f := range files {
		row[f] = rows[i]
		if rows[i].State == store.FileNew && !taken[rows[i].ID] {
			fresh = append(fresh, f)
		}
	}
	groups, singles := match.Groups(fresh)
	groups = append(groups, match.Piles(singles, d.Name)...)
	for _, g := range groups {
		why := match.Labeled(g, d.Name)
		if why == "" {
			continue
		}
		b := &book{group: g, why: why}
		for _, f := range fresh { // with the second copies, which a group leaves out
			if _, copied := g.Copies[f.Path]; copied || slices.Contains(g.Files(), f) {
				b.rows, b.files = append(b.rows, row[f]), append(b.files, f)
			}
		}
		if slices.ContainsFunc(b.files, (*music.File).Damaged) {
			continue // it comes up again below, as a question
		}
		if err := e.takeBook(ctx, d, b, nil); err != nil {
			return nil, nil, err
		}
	}
	rows = slices.DeleteFunc(slices.Clone(rows), settledBook)
	files = slices.DeleteFunc(slices.Clone(files), func(f *music.File) bool { return settledBook(row[f]) })
	return rows, files, nil
}

func settledBook(r *store.File) bool { return r.State == store.FileBook || r.Note == noteBook }

// noteBook marks files of an audiobook that's there already.
const noteBook = "book"

// hiddenBooks finds audiobooks without a label among the albums that nobody
// knows, and those that MusicBrainz lists as such. It returns hints for the
// questions about the rest.
func (e *Engine) hiddenBooks(ctx context.Context, d *store.Drop, ds []*match.Decision, row map[*music.File]*store.File) (map[*music.File]string, error) {
	hints := map[*music.File]string{}
	if !e.Books() {
		return hints, nil
	}
	taken, err := e.DB.TakenBack(ctx, d.ID, KindBook)
	if err != nil {
		return nil, err
	}
	groups := map[*match.Group][]*match.Decision{}
	of := map[*music.File]*match.Decision{}
	var loose []*music.File
	for _, x := range ds {
		if row[x.File].State != store.FileNew || taken[row[x.File].ID] {
			continue
		}
		if x.Group == nil || x.Group.Loose && len(x.Group.Files()) == 1 {
			if x.Kind == match.Ask || x.Kind == match.Named {
				loose, of[x.File] = append(loose, x.File), x
			}
			continue
		}
		groups[x.Group] = append(groups[x.Group], x)
	}
	piles := map[*match.Group]bool{} // held together by nothing but their folder
	for _, g := range match.Piles(loose, d.Name) {
		piles[g] = len(g.Files()) > 1
		for _, f := range g.Files() {
			groups[g] = append(groups[g], of[f])
		}
	}
	for _, g := range sortedGroups(groups) {
		xs := groups[g]
		b := &book{group: g}
		for _, x := range xs {
			b.rows, b.files = append(b.rows, row[x.File]), append(b.files, x.File)
		}
		sure, why, err := e.soundsLikeBook(ctx, g, xs, b.files, piles[g])
		if err != nil {
			return nil, err
		}
		switch {
		case sure && !slices.ContainsFunc(b.files, (*music.File).Damaged):
			b.why = why
			if err := e.takeBook(ctx, d, b, summaries(xs[0].Candidates, g)); err != nil {
				return nil, err
			}
		case why != "" && !piles[g]: // a pile has a question for each file
			for _, x := range xs {
				hints[x.File] = why
				if x.Kind == match.Named && x.File.Tags.Delivered { // labels deliver books as well, so somebody should listen
					x.Kind, x.Why = match.Ask, match.WhyNoCandidate
				}
			}
		}
	}
	return hints, nil
}

// soundsLikeBook judges an album that carries no label. Something that
// MusicBrainz knows as music is music, however much they talk on it.
func (e *Engine) soundsLikeBook(ctx context.Context, g *match.Group, xs []*match.Decision, files []*music.File, pile bool) (sure bool, why string, err error) {
	if why := match.Labeled(g, ""); why != "" {
		return true, why, nil // damaged, or it would be gone
	}
	x := xs[0]
	if i := slices.IndexFunc(xs, func(x *match.Decision) bool { return x.Kind == match.Album }); i >= 0 {
		if match.IsBook(xs[i].Candidate.Release) {
			return true, "MusicBrainz lists it as an audiobook", nil
		}
		return false, "", nil
	}
	if !slices.ContainsFunc(xs, func(x *match.Decision) bool {
		return x.Kind == match.Tagged || x.Kind == match.Ask || x.Kind == match.Named && x.File.Tags.Delivered
	}) {
		return false, "", nil
	}
	share, err := e.talking(ctx, files, pile)
	if err != nil || share < maybeTalk {
		return false, "", err
	}
	why = fmt.Sprintf("About %.0f%% of it sounds like talking", 100*share)
	if len(x.Candidates) > 0 && match.IsBook(x.Candidates[0].Release) {
		return true, why + ", and MusicBrainz has an audiobook like it", nil
	}
	known := slices.ContainsFunc(xs, func(x *match.Decision) bool {
		return x.Kind == match.Ask && x.Why != match.WhyNoCandidate && x.Why != match.WhyUnknown
	})
	return share >= surelyTalk && !known, why, nil
}

// talking is the share of samples that sound like speech, or 0 if there's too
// little to judge. Nothing but the folder holds a pile together, so there it
// listens to every file, and a single song among them is enough for a 0.
func (e *Engine) talking(ctx context.Context, files []*music.File, pile bool) (float64, error) {
	seconds := 0.0
	for _, f := range files {
		seconds += f.Duration
	}
	if seconds < bookLength {
		return 0, nil
	}
	yes, all := 0, 0
	step := max(1, float64(len(files))/bookFiles)
	if pile {
		step = 1
	}
	for at := 0.0; int(at) < len(files); at += step {
		y, n, err := audio.Speech(ctx, files[int(at)])
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if pile && y == 0 {
			return 0, nil
		}
		if err == nil { // a file that can't be read says nothing
			yes, all = yes+y, all+n
		}
	}
	if all == 0 {
		return 0, nil
	}
	return float64(yes) / float64(all), nil
}

// takeBook moves an audiobook that sleeve recognized. The question goes first
// and is answered right away: that way, undoing the move opens it again.
func (e *Engine) takeBook(ctx context.Context, d *store.Drop, b *book, candidates []candidateInfo) error {
	q := &question{
		Why: match.WhyNoCandidate, Title: bookTitle(d, b.group, b.files), Book: b.why, Candidates: candidates,
		Suggestion: Suggestion{Artist: b.group.Artist, Album: b.group.Album, Year: b.group.Year},
	}
	if err := e.ask(ctx, d, q, b.rows, b.files); err != nil || q.id == 0 {
		return err // without a number, the same files wait in another drop
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.shelveBook(ctx, d, &store.Change{Title: q.Title, Answers: q.id, Evidence: []string{b.why}}, b.rows, b.files)
}

func bookTitle(d *store.Drop, g *match.Group, files []*music.File) string {
	switch {
	case g.Album == "" || match.IsDisc(g.Album):
		return dropName(d, files)
	case g.Artist == "" || nobody.MatchString(g.Artist):
		return g.Album
	}
	return g.Artist + " - " + g.Album
}

// dropName is the name of the drop, or that of its first file if the drop has
// none: "Pile of 2 files" is no title.
func dropName(d *store.Drop, files []*music.File) string {
	if match.Nameless(d.Name) {
		return match.FileTitle(files[0])
	}
	return strings.TrimSuffix(d.Name, path.Ext(files[0].Path))
}

// shelveBook moves files to the audiobooks as they are: no new tags, no new
// names. The change comes with its title and evidence. The caller holds the
// lock.
func (e *Engine) shelveBook(ctx context.Context, d *store.Drop, c *store.Change, rows []*store.File, files []*music.File) error {
	if !e.Books() {
		return fmt.Errorf("%w: There's no folder for audiobooks. Set books in sleeve.yaml.", ErrAnswer) //nolint:staticcheck // a person reads it
	}
	there, err := e.sameBytes(rows, files)
	if err != nil {
		return err
	}
	dir, inside := bookFolder(d, files)
	pictures := bookPictures(e.DropDir(d.ID), files)
	dir = e.freeFolder(dir, func(dir string) bool {
		for i := range files {
			if there[i] == "" && exists(e.BookPath(path.Join(dir, inside[i]))) {
				return false
			}
		}
		return true
	})
	c.Kind, c.DropID, c.Dir = KindBook, d.ID, dir
	for i, r := range rows {
		if there[i] != "" {
			c.Spent = append(c.Spent, r.Disk)
			c.Settled = append(c.Settled, store.Settled{ID: r.ID, State: store.FileKnown, Note: noteBook, Result: there[i]})
			continue
		}
		rel := path.Join(dir, inside[i])
		c.Moves = append(c.Moves, store.Move{From: r.Disk, To: e.BookPath(rel), Size: files[i].Size})
		c.Settled = append(c.Settled, store.Settled{ID: r.ID, State: store.FileBook, Result: rel})
		c.Books++
	}
	if c.Books == 0 {
		c.Kind, c.Dir, c.Evidence = KindAside, "", append(c.Evidence, "Exactly these files are among your audiobooks already")
	} else {
		for _, p := range pictures {
			if to := e.BookPath(path.Join(dir, filepath.Base(p))); !exists(to) && !slices.ContainsFunc(c.Moves, func(m store.Move) bool { return strings.EqualFold(m.To, to) }) {
				c.Moves = append(c.Moves, store.Move{From: p, To: to})
			}
		}
	}
	if err := e.apply(ctx, c); err != nil {
		return err
	}
	for i, r := range rows {
		r.State, r.Note, r.Result = c.Settled[i].State, c.Settled[i].Note, c.Settled[i].Result
	}
	return nil
}

// bookFolder names the folder of an audiobook, and the place of every file in
// it. Author and title come from the tags if all files agree, or else from the
// folder that was dropped, or else from the first file's name.
func bookFolder(d *store.Drop, files []*music.File) (dir string, inside []string) {
	common := path.Dir(files[0].Path)
	for _, f := range files {
		for common != "." && !strings.HasPrefix(f.Path, common+"/") {
			common = path.Dir(common)
		}
	}
	if match.IsDisc(path.Base(common)) { // the other discs may follow
		common = path.Dir(common)
	}
	for _, f := range files {
		inside = append(inside, strings.TrimPrefix(f.Path, common+"/"))
	}
	agreed := func(of func(*music.Tags) string) string {
		first := library.Text(of(&files[0].Tags))
		for _, f := range files {
			if !library.SameName(library.Text(of(&f.Tags)), first) {
				return ""
			}
		}
		return first
	}
	title := agreed(func(t *music.Tags) string { return t.Album })
	if title == "" {
		if common != "." {
			return common, inside
		}
		return library.Name(dropName(d, files)), inside
	}
	author := agreed(func(t *music.Tags) string { return t.AlbumArtist })
	if author == "" {
		author = agreed(func(t *music.Tags) string { return t.Artist })
	}
	if author == "" || nobody.MatchString(author) {
		return library.Name(title), inside
	}
	return path.Join(library.Name(author), library.Name(title)), inside
}

// freeFolder spells a folder the way it's there already, and picks another
// name if other files are in the way.
func (e *Engine) freeFolder(dir string, fits func(string) bool) string {
	spelled := "."
	for part := range strings.SplitSeq(dir, "/") {
		if es, err := os.ReadDir(e.BookPath(spelled)); err == nil {
			for _, x := range es {
				if x.IsDir() && library.SameName(x.Name(), part) {
					part = x.Name()
					break
				}
			}
		}
		spelled = path.Join(spelled, part)
	}
	free := spelled
	for n := 2; !fits(free); n++ {
		free = fmt.Sprintf("%s (%d)", spelled, n)
	}
	return free
}

var pictureFile = regexp.MustCompile(`(?i)\.(jpe?g|png|webp)$`)

// bookPictures are the images next to the files, unless something else is in
// that folder too.
func bookPictures(root string, files []*music.File) []string {
	own, dirs := map[string]bool{}, []string{}
	for _, f := range files {
		own[f.Disk] = true
		if d := filepath.Dir(f.Disk); !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	var out []string
	for _, d := range dirs {
		if below(d, root) || d == root {
			out = append(out, picturesIn(d, own)...)
		}
	}
	return out
}

// picturesIn returns the images of a folder, or none if it has music of
// another album: whose picture would it be?
func picturesIn(dir string, own map[string]bool) []string {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, x := range es {
		p := filepath.Join(dir, x.Name())
		switch {
		case !x.Type().IsRegular() || ignored(x.Name()) || own[p]:
		case pictureFile.MatchString(x.Name()):
			out = append(out, p)
		case !notMusic[strings.ToLower(filepath.Ext(p))]:
			return nil
		}
	}
	return out
}

// sameBytes looks for files that are among the audiobooks already, wherever
// they are. It returns the path of each, or nothing.
func (e *Engine) sameBytes(rows []*store.File, files []*music.File) ([]string, error) {
	sizes := map[int64][]int{}
	for i, f := range files {
		sizes[f.Size] = append(sizes[f.Size], i)
	}
	out := make([]string, len(files))
	err := filepath.WalkDir(e.cfg.Books, func(p string, de fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ignored(de.Name()) && p != e.cfg.Books {
			if de.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		st, err := de.Info()
		if err != nil || !st.Mode().IsRegular() || len(sizes[st.Size()]) == 0 {
			return nil //nolint:nilerr // it's gone, so it's no copy
		}
		sum, err := audio.Hash(p)
		if err != nil {
			return err
		}
		for _, i := range sizes[st.Size()] {
			if rel, err := filepath.Rel(e.cfg.Books, p); err == nil && out[i] == "" && rows[i].SHA256 == sum {
				out[i] = filepath.ToSlash(rel)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the audiobooks: %w", err)
	}
	return out, nil
}

// undoBook returns an audiobook to its drop and opens the question about it.
// The caller holds the lock.
func (e *Engine) undoBook(ctx context.Context, c *store.Change) error {
	rows, err := e.DB.FilesOf(ctx, c.DropID)
	if err != nil {
		return err
	}
	u := &store.Change{Kind: KindUndo, DropID: c.DropID, Title: c.Title, Undoes: c.ID}
	for _, s := range c.Settled {
		if s.State != store.FileBook {
			continue
		}
		i := slices.IndexFunc(rows, func(r *store.File) bool { return r.ID == s.ID })
		if i < 0 || rows[i].State != store.FileBook || rows[i].QuestionID == 0 {
			return errLater
		}
		u.Reopens = rows[i].QuestionID
		u.Settled = append(u.Settled, store.Settled{ID: s.ID, State: store.FileAsked})
	}
	q, err := e.DB.Question(ctx, u.Reopens)
	if err != nil {
		return err
	}
	if q == nil {
		return errNoUndo
	}
	for i := range u.Settled {
		u.Settled[i].Note = q.Why
	}
	for _, m := range c.Moves {
		if !exists(m.To) {
			if pictureFile.MatchString(m.To) {
				continue
			}
			return fmt.Errorf("%s: %w", filepath.Base(m.To), errGone)
		}
		u.Moves = append(u.Moves, store.Move{From: m.To, To: m.From, Size: m.Size})
	}
	if err := e.apply(ctx, u); err != nil {
		return err
	}
	for _, m := range c.Moves {
		for d := filepath.Dir(m.To); below(d, e.cfg.Books); d = filepath.Dir(d) {
			if os.Remove(d) != nil { // works only if it's empty
				break
			}
		}
	}
	e.tellBooks(ctx, c)
	e.Events.Send(Event{Kind: "inbox", Drop: c.DropID})
	return nil
}

// tellBooks lets the media server know. It knows the library, and the books
// are somewhere next to it.
func (e *Engine) tellBooks(ctx context.Context, c *store.Change) {
	if e.Notify == nil || c.Kind != KindBook {
		return
	}
	if rel, err := filepath.Rel(e.cfg.Library, e.BookPath(c.Dir)); err == nil {
		e.Notify.Changed(ctx, []string{filepath.ToSlash(rel)})
	}
}

// answerBook is the answer "it's an audiobook".
func (e *Engine) answerBook(ctx context.Context, d *store.Drop, q *store.Question, rows []*store.File, files []*music.File) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	err := e.shelveBook(ctx, d, &store.Change{Title: q.Title, Evidence: []string{"You said it's an audiobook"}}, rows, files)
	if errors.Is(err, errOccupied) {
		return fmt.Errorf("%w: %w", ErrAnswer, err)
	}
	return err
}
