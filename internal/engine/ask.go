package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/library"
	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

// question is everything the inbox needs to show one case.
type question struct {
	Why        string          `json:"-"`
	Title      string          `json:"-"`
	Suggestion Suggestion      `json:"suggestion"`
	Existing   *existing       `json:"existing,omitempty"`
	Files      []askedFile     `json:"files"`
	Candidates []candidateInfo `json:"candidates"`
	Hits       []acoustid.Hit  `json:"hits,omitempty"`
	// Book says why this may be an audiobook.
	Book string `json:"book,omitempty"`
	id   int64
}

type askedFile struct {
	Path     string     `json:"path"`
	Codec    string     `json:"codec"`
	Error    string     `json:"error,omitempty"`
	Flags    []string   `json:"flags,omitempty"`
	Tags     music.Tags `json:"tags"`
	Guess    Suggestion `json:"guess"`
	ID       int64      `json:"id"`
	Duration float64    `json:"duration"`
	Bitrate  int        `json:"bitrate"`
	Bits     int        `json:"bits,omitempty"`
	Rate     int        `json:"rate"`
}

type candidateInfo struct {
	Release        string         `json:"release"`
	Title          string         `json:"title"`
	Artist         string         `json:"artist"`
	Date           string         `json:"date"`
	Country        string         `json:"country"`
	Format         string         `json:"format"`
	Disambiguation string         `json:"disambiguation,omitempty"`
	Rows           []candidateRow `json:"rows"`
	OK             int            `json:"ok"`
	Tracks         int            `json:"tracks"`
	Layout         bool           `json:"layout"` // the disc layout is the same
}

type candidateRow struct {
	Title    string  `json:"title,omitempty"`
	File     string  `json:"file,omitempty"` // path of the dropped file
	Seconds  float64 `json:"seconds"`        // length of the track, 0 if unknown
	Off      float64 `json:"off"`            // difference in length
	Disc     int     `json:"disc,omitempty"`
	Track    int     `json:"track,omitempty"`
	OK       bool    `json:"ok"`
	Acoustic bool    `json:"acoustic"`
	Names    bool    `json:"names"` // the titles agree
}

type existing struct {
	Dir    string      `json:"dir"`
	Tracks []knownSong `json:"tracks"`
}

type knownSong struct {
	Title    string  `json:"title"`
	Codec    string  `json:"codec"`
	Disc     int     `json:"disc"`
	Track    int     `json:"track"`
	Bitrate  int     `json:"bitrate"`
	Bits     int     `json:"bits,omitempty"`
	Rate     int     `json:"rate"`
	Duration float64 `json:"duration"`
}

// summaries turns candidates into rows: first every track of the release with
// its file, then the files that found no place.
func summaries(cs []*match.Candidate, g *match.Group) []candidateInfo {
	out := []candidateInfo{}
	if g == nil {
		return out
	}
	for _, c := range cs[:min(3, len(cs))] {
		out = append(out, summary(c, g))
	}
	return out
}

func summary(c *match.Candidate, g *match.Group) candidateInfo {
	r := c.Release
	info := candidateInfo{Release: r.ID, Title: r.Title, Artist: c.Artist, Date: r.Date, Country: r.Country, Disambiguation: r.Disambiguation, OK: c.OK, Layout: c.TOC == len(g.Units)}
	type at struct {
		fit  *match.Fit
		file *music.File
	}
	places := map[string]at{}
	var homeless []string
	for u, unit := range g.Units {
		for i, f := range unit {
			fit := c.Fits[u][i]
			if fit == nil {
				homeless = append(homeless, f.Path)
				continue
			}
			places[fit.Track.ID] = at{fit, f}
		}
	}
	formats := []string{}
	for i := range r.Media {
		m := &r.Media[i]
		if m.Format != "" && !slices.Contains(formats, m.Format) {
			formats = append(formats, m.Format)
		}
		for k := range m.Tracks {
			t := &m.Tracks[k]
			row := candidateRow{Title: t.Title, Disc: m.Position, Track: t.Position, Seconds: float64(t.Length) / 1000}
			if p, ok := places[t.ID]; ok {
				row.File, row.Off, row.OK, row.Acoustic, row.Names = p.file.Path, p.fit.Seconds, p.fit.OK, p.fit.Acoustic, p.fit.Titles >= 0.8
			}
			info.Rows = append(info.Rows, row)
			info.Tracks++
		}
	}
	for _, p := range homeless {
		info.Rows = append(info.Rows, candidateRow{File: p})
	}
	info.Format = strings.Join(formats, " + ")
	return info
}

// alreadyAsked drops the second copy of files that wait in the inbox already.
func (e *Engine) alreadyAsked(ctx context.Context, rows []*store.File) (bool, error) {
	for _, r := range rows {
		if twin, err := e.DB.IsAsked(ctx, r.SHA256, r.ID); err != nil || !twin {
			return false, err
		}
	}
	for _, r := range rows {
		r.State, r.Note = store.FileKnown, "waiting"
	}
	if err := e.DB.SetFiles(ctx, rows...); err != nil {
		return false, err
	}
	for _, r := range rows {
		_ = os.Remove(r.Disk) // the same bytes wait in the other drop
	}
	return true, nil
}

func (e *Engine) ask(ctx context.Context, d *store.Drop, q *question, rows []*store.File, files []*music.File) error {
	if done, err := e.alreadyAsked(ctx, rows); done || err != nil {
		return err
	}
	for i, f := range files {
		q.Files = append(q.Files, askedFile{
			ID: rows[i].ID, Path: rows[i].Path, Codec: f.Codec, Error: f.Error, Flags: f.Flags, Tags: f.Tags, Guess: suggest(f),
			Duration: f.Duration, Bitrate: f.Bitrate, Bits: f.Bits, Rate: f.Rate,
		})
	}
	if q.Candidates == nil {
		q.Candidates = []candidateInfo{}
	}
	body, err := json.Marshal(q)
	if err != nil {
		return fmt.Errorf("write question: %w", err)
	}
	stored := &store.Question{DropID: d.ID, Why: q.Why, Title: q.Title, Body: body}
	if err := e.DB.Ask(ctx, stored, rows); err != nil {
		return err
	}
	q.id = stored.ID
	e.Events.Send(Event{Kind: "inbox", Drop: d.ID})
	return nil
}

// askGroup asks about the files of one album that have no place yet.
func (e *Engine) askGroup(ctx context.Context, d *store.Drop, g *match.Group, ds []*match.Decision, row map[*music.File]*store.File, hints map[*music.File]string) error {
	known := 0
	for _, x := range ds {
		ts, err := e.DB.TracksWith(ctx, x.File.SampleMD5)
		if err != nil {
			return err
		}
		if len(ts) > 0 {
			known++
		}
	}
	if known == len(ds) { // answered before, in an earlier drop
		for _, x := range ds {
			if err := e.stray(ctx, d, row[x.File], x, nil, ""); err != nil {
				return err
			}
		}
		return nil
	}
	rows, files := make([]*store.File, 0, len(ds)), make([]*music.File, 0, len(ds))
	why := ds[0].Why
	for _, x := range ds {
		rows, files = append(rows, row[x.File]), append(files, x.File)
		if x.Why == match.WhyDamaged {
			why = x.Why
		}
	}
	q := &question{Why: why, Book: hints[ds[0].File], Title: strings.TrimPrefix(g.Artist+" - "+g.Album, " - "), Candidates: summaries(ds[0].Candidates, g), Suggestion: Suggestion{Artist: g.Artist, Album: g.Album, Year: g.Year}}
	if c := ds[0].Candidate; c != nil && why != match.WhyUncertain {
		if r := c.Release; r != nil {
			if err := e.showExisting(ctx, q, r); err != nil {
				return err
			}
		}
	}
	return e.ask(ctx, d, q, rows, files)
}

// showExisting adds the album in the library, for songs that could join it.
func (e *Engine) showExisting(ctx context.Context, q *question, r *musicbrainz.Release) error {
	ts, err := e.DB.TracksOfGroup(ctx, r.ReleaseGroup.ID)
	if err != nil {
		return err
	}
	ts = slices.DeleteFunc(ts, func(t *store.Track) bool { return t.Tags.Release != r.ID || !t.Album })
	if len(ts) > 0 {
		q.Existing = songs(ts[0].Dir, ts)
	}
	return nil
}

func songs(dir string, ts []*store.Track) *existing {
	x := &existing{Dir: dir}
	for _, t := range ts {
		x.Tracks = append(x.Tracks, knownSong{Title: t.Tags.Title, Codec: t.File.Codec, Disc: t.Tags.Disc, Track: t.Tags.Track, Bitrate: t.File.Bitrate, Bits: t.File.Bits, Rate: t.File.Rate, Duration: t.File.Duration})
	}
	return x
}

// askReplace asks whether a copy that isn't clearly better should win.
func (e *Engine) askReplace(ctx context.Context, d *store.Drop, r *musicbrainz.Release, dir string, old []*store.Track, items []*item) error {
	rows, files := make([]*store.File, 0, len(items)), make([]*music.File, 0, len(items))
	c := candidateInfo{Release: r.ID, Title: r.Title, Artist: musicbrainz.CreditName(r.ArtistCredit), Date: r.Date, Country: r.Country, Disambiguation: r.Disambiguation, OK: len(items), Tracks: len(items)}
	for _, it := range items {
		rows, files = append(rows, it.row), append(files, it.file)
		c.Rows = append(c.Rows, candidateRow{Title: it.fit.Track.Title, File: it.row.Path, Seconds: float64(it.fit.Track.Length) / 1000, Off: it.fit.Seconds, Disc: it.fit.Medium, Track: it.fit.Track.Position, OK: true, Acoustic: it.fit.Acoustic, Names: true})
	}
	return e.ask(ctx, d, &question{Why: WhyReplace, Title: old[0].Tags.AlbumArtist + " - " + old[0].Tags.Album, Existing: songs(dir, old), Candidates: []candidateInfo{c}}, rows, files)
}

// Answer is a person's decision about a question, or about some of its files.
type Answer struct {
	// Action is one of release, recording, tags, bonus, book, replace,
	// keep-both or discard.
	Action    string `json:"action"`
	Release   string `json:"release,omitempty"`
	Recording string `json:"recording,omitempty"`
	Artist    string `json:"artist,omitempty"`
	Title     string `json:"title,omitempty"`
	Album     string `json:"album,omitempty"`
	Year      string `json:"year,omitempty"`
	// Pattern turns the answer into a rule for file names with these words.
	Pattern string  `json:"pattern,omitempty"`
	Files   []int64 `json:"files,omitempty"` // empty means all
	rule    *store.Rule
}

// ErrAnswer means that an answer makes no sense. Its text says why.
var ErrAnswer = errors.New("that answer doesn't work")

// Answer carries out a decision.
func (e *Engine) Answer(ctx context.Context, id int64, a *Answer) error {
	q, err := e.DB.Question(ctx, id)
	if err != nil {
		return err
	}
	if q == nil || q.State != "open" {
		return fmt.Errorf("%w: this question is already settled", ErrAnswer)
	}
	d, err := e.DB.Drop(ctx, q.DropID)
	if err != nil {
		return err
	}
	rows, files, err := e.asked(ctx, id)
	if err != nil {
		return err
	}
	if len(a.Files) > 0 {
		for i, row := range slices.Backward(rows) {
			if !slices.Contains(a.Files, row.ID) {
				rows, files = slices.Delete(rows, i, i+1), slices.Delete(files, i, i+1)
			}
		}
		if len(rows) == 0 {
			return fmt.Errorf("%w: these files are already settled", ErrAnswer)
		}
	}
	if a.Action != "replace" && a.Action != keepBoth { // those don't change what the music is
		ids := make([]int64, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		if err := e.DB.CancelShares(ctx, ids...); err != nil {
			return err
		}
	}
	if err := e.answer(ctx, d, q, a, rows, files); err != nil {
		return err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return fmt.Errorf("keep the answer: %w", err)
	}
	left, err := e.DB.FilesFor(ctx, id)
	if err != nil {
		return err
	}
	if len(left) == 0 {
		if err := e.DB.Answered(ctx, id, string(raw)); err != nil {
			return err
		}
		e.mu.Lock()
		err = e.leftovers(ctx, d)
		e.mu.Unlock()
	}
	e.Events.Send(Event{Kind: "inbox", Drop: d.ID})
	if err != nil || a.rule != nil || a.Action != "tags" || strings.TrimSpace(a.Pattern) == "" || a.Artist == "" {
		return err
	}
	return e.learn(ctx, a)
}

// learn turns an answer into a rule and lets it answer what else is waiting.
func (e *Engine) learn(ctx context.Context, a *Answer) error {
	pattern := strings.TrimSpace(a.Pattern)
	if len(pattern) < minPattern {
		return fmt.Errorf("%w: a rule needs at least %d letters", ErrAnswer, minPattern)
	}
	if err := e.DB.AddRule(ctx, pattern, library.Text(a.Artist)); err != nil {
		return err
	}
	rules, err := e.DB.Rules(ctx)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if r.Pattern == pattern {
			return e.applyRule(ctx, r)
		}
	}
	return nil
}

func (e *Engine) answer(ctx context.Context, d *store.Drop, q *store.Question, a *Answer, rows []*store.File, files []*music.File) error {
	switch a.Action {
	case "release":
		return e.answerRelease(ctx, d, a, rows, files)
	case "recording":
		if len(files) != 1 {
			return fmt.Errorf("%w: a recording fits one file only", ErrAnswer)
		}
		r, err := e.MB.Recording(ctx, a.Recording)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrAnswer, err)
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		it := &item{row: rows[0], file: files[0], set: library.SingleTags(r, files[0].Tags.Year()), evidence: []string{"You chose the recording"}}
		done, err := e.fillsGap(ctx, d, it, r)
		if !done && err == nil {
			err = e.shelveSong(ctx, d, it)
		}
		if err == nil {
			e.share(ctx, chosen{row: rows[0], file: files[0], recording: r.ID, length: r.Length, direct: true})
		}
		return err
	case "tags":
		return e.answerTags(ctx, d, a, rows, files)
	case "book":
		return e.answerBook(ctx, d, q, rows, files)
	case "bonus":
		return e.answerBonus(ctx, d, q, a, rows, files)
	case "replace", keepBoth:
		return e.answerReplace(ctx, d, q, a, rows, files)
	case "discard":
		e.mu.Lock()
		defer e.mu.Unlock()
		c := &store.Change{Kind: KindAside, DropID: d.ID, Title: q.Title, Evidence: []string{"You put it aside"}}
		for i, r := range rows {
			rel := e.toAttic(c, r.Disk, r.Path, whyDiscarded, nameOf(files[i]), files[i].Size)
			c.Settled = append(c.Settled, store.Settled{ID: r.ID, State: store.FileAttic, Note: whyDiscarded, Result: rel})
		}
		return e.apply(ctx, c)
	}
	return fmt.Errorf("%w: unknown action %q", ErrAnswer, a.Action)
}

// onRelease fits files onto a release that a person chose.
func (e *Engine) onRelease(ctx context.Context, id string, rows []*store.File, files []*music.File) ([]*item, error) {
	r, err := e.MB.Release(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAnswer, err)
	}
	m := &match.Matcher{MB: e.MB, Hits: map[string][]acoustid.Hit{}}
	for _, f := range files {
		if m.Hits[f.SHA256], err = e.AcoustID.Lookup(ctx, f); err != nil {
			return nil, err
		}
	}
	g := match.MakeGroup(files, r)
	cs := m.Score(g, []musicbrainz.Release{*r})
	if len(cs) == 0 {
		return nil, fmt.Errorf("%w: this release has fewer discs than you dropped", ErrAnswer)
	}
	var items []*item
	for i, f := range files {
		if fit := cs[0].Fit(g, f); fit != nil {
			items = append(items, &item{row: rows[i], file: f, release: r, fit: fit, evidence: []string{"You chose the release"}})
		}
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%w: none of the files fits", ErrAnswer)
	}
	return items, nil
}

// keepBoth is the answer that leaves the library's copy where it is.
const keepBoth = "keep-both"

func (e *Engine) answerRelease(ctx context.Context, d *store.Drop, a *Answer, rows []*store.File, files []*music.File) error {
	items, err := e.onRelease(ctx, a.Release, rows, files)
	if err != nil {
		return err
	}
	if err := e.album(ctx, d, items); err != nil {
		return err
	}
	for _, it := range items {
		if t := it.fit.Track; it.fit.OK { // not if only the length speaks for it
			e.share(ctx, chosen{row: it.row, file: it.file, recording: t.Recording.ID, length: t.Length})
		}
	}
	return nil
}

func (e *Engine) answerReplace(ctx context.Context, d *store.Drop, q *store.Question, a *Answer, rows []*store.File, files []*music.File) error {
	var body question
	if err := json.Unmarshal(q.Body, &body); err != nil {
		return fmt.Errorf("read question: %w", err)
	}
	if body.Existing == nil || len(body.Candidates) == 0 {
		return fmt.Errorf("%w: there's nothing to replace", ErrAnswer)
	}
	items, err := e.onRelease(ctx, body.Candidates[0].Release, rows, files)
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if a.Action == keepBoth {
		return e.newAlbum(ctx, d, items)
	}
	old, err := e.DB.TracksIn(ctx, body.Existing.Dir)
	if err != nil {
		return err
	}
	if len(old) == 0 {
		return e.newAlbum(ctx, d, items)
	}
	return e.replace(ctx, d, old, items)
}

// answerTags files music under names that a person typed or confirmed.
func (e *Engine) answerTags(ctx context.Context, d *store.Drop, a *Answer, rows []*store.File, files []*music.File) error {
	pick := func(first, second string) string {
		if s := library.Text(first); s != "" {
			return s
		}
		return library.Text(second)
	}
	items := make([]*item, 0, len(rows))
	for i, f := range files {
		g := suggest(f)
		set := &tags.Set{Title: pick(g.Title, path.Base(f.Path)), Artist: pick(a.Artist, g.Artist), Year: pick(a.Year, f.Tags.Year()), Album: "Singles"}
		if len(files) == 1 {
			set.Title = pick(a.Title, set.Title)
		}
		if a.Album != "" && len(files) > 1 {
			set.Artist = pick(f.Tags.Artist, a.Artist) // a sampler has many artists
		}
		if set.Artist == "" {
			set.Artist = "Unknown Artist"
		}
		set.AlbumArtist = library.MainArtist(set.Artist)
		why := "You confirmed the names"
		if a.rule != nil {
			why = "Your rule: “" + a.rule.Pattern + "” is by " + a.rule.Artist
		}
		items = append(items, &item{row: rows[i], file: f, set: set, evidence: []string{why}})
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if a.Album == "" {
		for _, it := range items {
			if err := e.shelveSong(ctx, d, it); err != nil {
				return err
			}
		}
		return nil
	}
	return e.albumByTags(ctx, d, a, items)
}

// albumByTags shelves an album that MusicBrainz doesn't have. The caller holds
// the lock.
func (e *Engine) albumByTags(ctx context.Context, d *store.Drop, a *Answer, items []*item) error {
	number(items, a)
	for _, it := range items {
		it.set = e.spell(ctx, it.set)
	}
	dir := library.Folder(items[0].set)
	old, err := e.DB.TracksIn(ctx, dir)
	if err != nil {
		return err
	}
	if len(old) > 0 {
		return fmt.Errorf("%w: %s is already in the library", ErrAnswer, dir)
	}
	return e.shelve(ctx, &store.Change{Kind: KindAdded, DropID: d.ID, Evidence: items[0].evidence}, items, nil)
}

// tagged files an album under its own tags. If the library has an album of
// that name already, a person decides.
func (e *Engine) tagged(ctx context.Context, d *store.Drop, g *match.Group, ds []*match.Decision, row map[*music.File]*store.File, hints map[*music.File]string) error {
	items := make([]*item, 0, len(ds))
	for _, x := range ds {
		t := x.File.Tags
		set := &tags.Set{Title: library.Text(t.Title), Artist: library.Text(t.Artist), Year: t.Year()}
		items = append(items, &item{row: row[x.File], file: x.File, set: set, evidence: x.Evidence})
	}
	e.mu.Lock()
	err := e.albumByTags(ctx, d, &Answer{Album: g.Album, Artist: g.Artist}, items)
	e.mu.Unlock()
	if errors.Is(err, ErrAnswer) {
		for _, x := range ds {
			x.Why = match.WhyNoCandidate
		}
		return e.askGroup(ctx, d, g, ds, row, hints)
	}
	return e.orAsk(ctx, d, items, err)
}

// number turns loose tags into an album: one artist, discs and track numbers
// without collisions.
func number(items []*item, a *Answer) {
	used, last, discs := map[[2]int]bool{}, map[int]int{}, 1
	for _, it := range items {
		discs = max(discs, it.file.Tags.Disc, discOf(it.row.Path))
	}
	for _, it := range items {
		s, t := it.set, it.file.Tags
		s.Album, s.AlbumArtist = library.Text(a.Album), library.Text(a.Artist)
		if s.AlbumArtist == "" {
			s.AlbumArtist = match.VariousArtists
		}
		s.Disc, s.DiscTotal, s.Track = max(1, t.Disc, discOf(it.row.Path)), discs, t.Track
		for s.Track == 0 || used[[2]int{s.Disc, s.Track}] {
			s.Track = max(s.Track, last[s.Disc]) + 1
		}
		used[[2]int{s.Disc, s.Track}] = true
		last[s.Disc] = max(last[s.Disc], s.Track)
	}
	for _, it := range items {
		it.set.TrackTotal = last[it.set.Disc]
	}
}

func discOf(p string) int {
	for part := range strings.SplitSeq(path.Dir(p), "/") {
		if m := discDir.FindStringSubmatch(part); m != nil {
			if n, err := strconv.Atoi(m[2]); err == nil && n > 0 && n < 100 {
				return n
			}
		}
	}
	return 0
}

// answerBonus adds songs behind the last track of an album that's already in
// the library.
func (e *Engine) answerBonus(ctx context.Context, d *store.Drop, q *store.Question, a *Answer, rows []*store.File, files []*music.File) error {
	var body question
	if err := json.Unmarshal(q.Body, &body); err != nil {
		return fmt.Errorf("read question: %w", err)
	}
	if body.Existing == nil {
		return fmt.Errorf("%w: there's no album to join", ErrAnswer)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	old, err := e.DB.TracksIn(ctx, body.Existing.Dir)
	if err != nil {
		return err
	}
	if len(old) == 0 {
		return fmt.Errorf("%w: the album isn't in the library anymore", ErrAnswer)
	}
	last := old[0].Tags
	for _, t := range old {
		if t.Tags.Disc > last.Disc || t.Tags.Disc == last.Disc && max(t.Tags.Track, t.Tags.TrackTotal) > max(last.Track, last.TrackTotal) {
			last = t.Tags
		}
	}
	at := max(last.Track, last.TrackTotal)
	items := make([]*item, 0, len(rows))
	for i, f := range files {
		g, set := suggest(f), last
		set.Track = at + i + 1
		set.Title, set.Artist = library.Text(g.Title), last.AlbumArtist
		set.ArtistIDs, set.Artists, set.Producers = last.AlbumArtistIDs, last.AlbumArtists, nil
		if len(files) == 1 && a.Title != "" {
			set.Title = library.Text(a.Title)
		}
		set.Recording, set.ReleaseTrack = "", ""
		items = append(items, &item{row: rows[i], file: f, set: &set, evidence: []string{"You added it to the album as a bonus track"}})
	}
	for _, it := range items {
		it.set.TrackTotal = at + len(items)
	}
	return e.shelve(ctx, &store.Change{Kind: KindFilled, DropID: d.ID, Evidence: items[0].evidence}, items, old)
}
