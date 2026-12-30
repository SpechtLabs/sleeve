package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/library"
	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
)

// Compared is what a pasted link points to, next to the files.
type Compared struct {
	Release   *candidateInfo `json:"release,omitempty"`
	Recording *recordingInfo `json:"recording,omitempty"`
}

type recordingInfo struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Artist string  `json:"artist"`
	Goes   string  `json:"goes"` // where the song would go
	Off    float64 `json:"off"`  // difference in length, in seconds
}

var mbLink = regexp.MustCompile(`(release|recording)/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`)

// CompareLink shows how the files of a question fit a pasted link. It
// changes nothing.
func (e *Engine) CompareLink(ctx context.Context, question int64, link string) (*Compared, error) {
	m := mbLink.FindStringSubmatch(strings.ToLower(link))
	if m == nil {
		return nil, fmt.Errorf("%w: That isn't a MusicBrainz release or recording link.", ErrAnswer) //nolint:staticcheck // a person reads it
	}
	rows, files, err := e.asked(ctx, question)
	if err != nil {
		return nil, err
	}
	if m[1] == "recording" {
		if len(rows) != 1 {
			return nil, fmt.Errorf("%w: A recording fits one file only. Paste a link to a release.", ErrAnswer) //nolint:staticcheck // a person reads it
		}
		r, err := e.MB.Recording(ctx, m[2])
		if err != nil {
			return nil, notThere(err)
		}
		set := e.spell(ctx, library.SingleTags(r, files[0].Tags.Year()))
		goes := library.Path(set, path.Ext(files[0].Path))
		return &Compared{Recording: &recordingInfo{ID: r.ID, Title: r.Title, Artist: musicbrainz.CreditName(r.ArtistCredit), Goes: goes, Off: float64(r.Length)/1000 - files[0].Duration}}, nil
	}
	r, err := e.MB.Release(ctx, m[2])
	if err != nil {
		return nil, notThere(err)
	}
	mt := &match.Matcher{MB: e.MB, Hits: map[string][]acoustid.Hit{}}
	for _, f := range files {
		if mt.Hits[f.SHA256], err = e.AcoustID.Lookup(ctx, f); err != nil {
			return nil, err
		}
	}
	g := match.MakeGroup(files, r)
	cs := mt.Score(g, []musicbrainz.Release{*r})
	if len(cs) == 0 {
		return nil, fmt.Errorf("%w: This release has fewer discs than your files.", ErrAnswer) //nolint:staticcheck // a person reads it
	}
	info := summary(cs[0], g)
	return &Compared{Release: &info}, nil
}

func notThere(err error) error {
	return fmt.Errorf("%w: MusicBrainz doesn't have this, or doesn't answer right now. Your files stay in the inbox; try again in a minute. (%w)", ErrAnswer, err)
}

func (e *Engine) asked(ctx context.Context, question int64) ([]*store.File, []*music.File, error) {
	rows, err := e.DB.FilesFor(ctx, question)
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("%w: this question is already settled", ErrAnswer)
	}
	files := make([]*music.File, len(rows))
	for i, r := range rows {
		if files[i], err = e.checkOne(ctx, r); err != nil {
			return nil, nil, err
		}
	}
	return rows, files, nil
}

// WaitingFor lists the names in the inbox that a rule would take.
func (e *Engine) WaitingFor(ctx context.Context, pattern string) ([]string, error) {
	out := []string{}
	if len(strings.TrimSpace(pattern)) < minPattern {
		return out, nil
	}
	qs, err := e.DB.OpenQuestions(ctx)
	if err != nil {
		return nil, err
	}
	for _, q := range qs {
		if n := ruleFits(q, pattern); n != "" {
			out = append(out, n)
		}
	}
	return out, nil
}

// minPattern keeps a rule from matching half of the library.
const minPattern = 4

// ruleFits returns the file name of a question that a rule could answer.
func ruleFits(q *store.Question, pattern string) string {
	var body question
	if json.Unmarshal(q.Body, &body) != nil || len(body.Files) != 1 || body.Existing != nil {
		return ""
	}
	n := path.Base(body.Files[0].Path)
	if !strings.Contains(strings.ToLower(n), strings.ToLower(strings.TrimSpace(pattern))) {
		return ""
	}
	return n
}

// applyRule answers the waiting questions that a new rule covers.
func (e *Engine) applyRule(ctx context.Context, r *store.Rule) error {
	qs, err := e.DB.OpenQuestions(ctx)
	if err != nil {
		return err
	}
	for _, q := range qs {
		if ruleFits(q, r.Pattern) == "" {
			continue
		}
		var body question
		if err := json.Unmarshal(q.Body, &body); err != nil {
			return fmt.Errorf("read question: %w", err)
		}
		x := &match.Decision{File: &music.File{Duration: body.Files[0].Duration}, Hits: body.Hits}
		if contradicts(x, r.Artist) {
			continue
		}
		if err := e.Answer(ctx, q.ID, &Answer{Action: "tags", Artist: r.Artist, rule: r}); err != nil {
			return err
		}
		if err := e.DB.UsedRule(ctx, r.ID); err != nil {
			return err
		}
	}
	return nil
}

// Restored says where a file from the attic went.
type Restored struct {
	Path  string `json:"path"`
	Where string `json:"where"` // library or inbox
}

// Restore takes files out of the attic. A song goes back to its old place if
// that's free. Everything else goes to the inbox, where a person decides.
func (e *Engine) Restore(ctx context.Context, paths []string) ([]Restored, error) {
	all, err := e.DB.Attic(ctx)
	if err != nil {
		return nil, err
	}
	out := []Restored{}
	for _, a := range all {
		if !slices.Contains(paths, a.Path) {
			continue
		}
		where, err := e.restore(ctx, a)
		if err != nil {
			return out, err
		}
		out = append(out, Restored{Path: a.Path, Where: where})
	}
	return out, nil
}

func (e *Engine) restore(ctx context.Context, a store.AtticEntry) (string, error) {
	if a.Why == whyCover {
		return "", fmt.Errorf("%w: This is an old cover. Undo the change in the history to bring it back.", ErrAnswer) //nolint:staticcheck // a person reads it
	}
	old, err := e.DB.LastTrack(ctx, a.Was)
	if err != nil {
		return "", err
	}
	if a.Why == "replaced" || a.Why == "undone" {
		e.mu.Lock()
		if old != nil && !e.occupied(ctx, a.Was) {
			defer e.mu.Unlock()
			c := &store.Change{Kind: KindRestored, DropID: a.DropID, Dir: old.Dir, Title: a.Title, Evidence: []string{"You put it back"}, Added: []store.Track{*old}, Emptied: []store.AtticEntry{a}}
			c.Moves = []store.Move{{From: e.AtticPath(a.Path), To: e.LibraryPath(a.Was), Size: a.Size}}
			return "library", e.apply(ctx, c)
		}
		e.mu.Unlock()
	}
	d := &store.Drop{Name: a.Title, Origin: "attic", State: store.DropReceiving, Others: map[string]int{}}
	if err := e.DB.AddDrop(ctx, d); err != nil {
		return "", err
	}
	name := path.Base(a.Was)
	to := filepath.Join(e.DropDir(d.ID), name)
	if err := makeDir(filepath.Dir(to)); err != nil {
		return "", err
	}
	if err := os.Rename(e.AtticPath(a.Path), to); err != nil {
		return "", fmt.Errorf("take from the attic: %w", err)
	}
	if err := e.DB.ForgetAttic(ctx, a.Path); err != nil {
		return "", err
	}
	if err := e.DB.AddFiles(ctx, []*store.File{{DropID: d.ID, Path: name, Disk: to}}); err != nil {
		return "", err
	}
	rows, err := e.DB.FilesOf(ctx, d.ID)
	if err != nil {
		return "", err
	}
	f, err := e.checkOne(ctx, rows[0])
	if err != nil {
		return "", err
	}
	d.State = store.DropDone
	if err := e.setDrop(ctx, d); err != nil {
		return "", err
	}
	return "inbox", e.ask(ctx, d, &question{Why: "restored", Title: a.Title, Suggestion: suggest(f)}, rows, []*music.File{f})
}

// Gap is an album that misses songs.
type Gap struct {
	Dir     string   `json:"dir"`
	Artist  string   `json:"artist"`
	Album   string   `json:"album"`
	Release string   `json:"release"`
	Year    string   `json:"year"`
	Marks   []bool   `json:"marks"` // one per track, true if it's there
	Missing []string `json:"missing"`
	Silent  []string `json:"silent"` // discs that hold no audio to rip, like a DVD
	Hidden  bool     `json:"hidden"`
}

var videoDisc = regexp.MustCompile(`(?i)dvd|blu-?ray|vhs|video|laserdisc|umd`)

// Gaps compares every album with its track list.
func (e *Engine) Gaps(ctx context.Context) (gaps []Gap, unchecked int, err error) {
	all, err := e.DB.AllTracks(ctx)
	if err != nil {
		return nil, 0, err
	}
	hidden, err := e.DB.HiddenGaps(ctx)
	if err != nil {
		return nil, 0, err
	}
	dirs, order := map[string][]*store.Track{}, []string{}
	for _, t := range all {
		if !t.Album || t.Tags.Release == "" {
			continue
		}
		if dirs[t.Dir] == nil {
			order = append(order, t.Dir)
		}
		dirs[t.Dir] = append(dirs[t.Dir], t)
	}
	out := []Gap{}
	for _, dir := range order {
		first := dirs[dir][0].Tags
		r, err := e.MB.Release(ctx, first.Release)
		if err != nil {
			if errors.Is(err, music.ErrUnreachable) {
				return nil, 0, err // what it found so far would look like everything
			}
			if ctx.Err() != nil {
				return nil, 0, ctx.Err()
			}
			unchecked++ // no track list, no gap to see
			continue
		}
		g := Gap{Dir: dir, Artist: first.AlbumArtist, Album: first.Album, Release: r.ID, Year: first.Year, Hidden: hidden[r.ID], Missing: []string{}, Silent: []string{}}
		have := map[[2]int]bool{}
		for _, t := range dirs[dir] {
			have[[2]int{t.Tags.Disc, t.Tags.Track}] = true
		}
		for i := range r.Media {
			m := &r.Media[i]
			disc := false
			for k := range m.Tracks {
				disc = disc || have[[2]int{m.Position, m.Tracks[k].Position}]
			}
			if !disc && videoDisc.MatchString(m.Format) {
				g.Silent = append(g.Silent, m.Format)
				continue
			}
			for k := range m.Tracks {
				ok := have[[2]int{m.Position, m.Tracks[k].Position}]
				g.Marks = append(g.Marks, ok)
				if !ok {
					g.Missing = append(g.Missing, m.Tracks[k].Title)
				}
			}
		}
		if len(g.Missing)+len(g.Silent) > 0 {
			out = append(out, g)
		}
	}
	return out, unchecked, nil
}
