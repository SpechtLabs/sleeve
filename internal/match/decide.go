package match

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/text"
)

// Kind says what happens to a file.
type Kind string

// The outcomes. Only Album, Single and Tagged put a file into the library
// without a person.
const (
	Album     Kind = "album"     // belongs to a track of a release
	Single    Kind = "single"    // a known recording without its album
	Tagged    Kind = "tagged"    // an album that only its own tags describe
	Duplicate Kind = "duplicate" // a better copy exists in the same drop
	Ask       Kind = "ask"       // a person has to decide
)

// Why a file needs a person. The web page turns these into sentences.
const (
	WhyNoCandidate = "no-candidate" // MusicBrainz has no such album
	WhyUncertain   = "uncertain"    // no release fits well enough
	WhyOddTrack    = "odd-track"    // the album is clear, this track isn't on it
	WhyDamaged     = "damaged"      // audio is missing
	WhySecondFile  = "second-file"  // another file has the same place but sounds different
	WhyUnknown     = "unknown"      // AcoustID doesn't know the recording
	WhyNoReliable  = "no-reliable"  // AcoustID names something that doesn't fit the file
)

const (
	sameTrackSound = 0.85 // two files on the same album track
	sameSongSound  = 0.93 // two files without a common album
	missingSecs    = 8
	surelyHeard    = 0.9
	clearlyHeard   = 0.93 // enough for a song with a few seconds more or less
	looseSecs      = 8
	looseShare     = 0.04 // of the length
)

// Decision is what sleeve decided about one file, and why.
type Decision struct {
	File       *music.File    `json:"-"`
	Group      *Group         `json:"-"`
	Candidate  *Candidate     `json:"-"`
	Fit        *Fit           `json:"fit,omitempty"`
	Recording  *acoustid.Hit  `json:"recording,omitempty"`
	Kept       *music.File    `json:"-"` // the better copy of a duplicate
	Kind       Kind           `json:"kind"`
	Why        string         `json:"why,omitempty"`
	Evidence   []string       `json:"evidence,omitempty"`
	Hits       []acoustid.Hit `json:"hits,omitempty"` // near misses, for the inbox
	Candidates []*Candidate   `json:"-"`
	Sure       bool           `json:"sure,omitempty"` // everything about the album agrees
}

// Decide settles every file of a drop.
func (m *Matcher) Decide(ctx context.Context, files []*music.File) ([]*Decision, error) {
	groups, singles := Groups(files)
	byName, singles, err := m.named(ctx, singles)
	if err != nil {
		return nil, err
	}
	if byName != nil {
		groups = append(groups, byName)
	}
	piled, singles, err := m.pile(ctx, singles)
	if err != nil {
		return nil, err
	}
	groups = append(groups, piled...)
	all := make(map[*music.File]*Decision, len(files))
	byPathName := make(map[string]*music.File, len(files))
	for _, f := range files {
		byPathName[f.Path] = f
	}
	scored := make([][]*Candidate, len(groups))
	if err := m.scoreAll(ctx, groups, scored); err != nil {
		return nil, err
	}
	agree(groups, scored)
	for i, g := range groups {
		m.settle(g, scored[i], all)
	}
	for _, f := range singles {
		all[f] = m.single(f)
	}
	for _, g := range groups {
		m.settleOddOnes(g, all)
		for copied, kept := range g.Copies {
			f := byPathName[copied]
			all[f] = &Decision{File: f, Kind: Duplicate, Kept: byPathName[kept], Evidence: []string{"second copy in the same loose album"}}
		}
	}
	dropDuplicates(files, all)
	out := make([]*Decision, 0, len(files))
	for _, f := range files {
		out = append(out, all[f])
	}
	return out, nil
}

// scoreAll fetches one group after the other, because the service allows one
// request at a time, and scores them in parallel.
func (m *Matcher) scoreAll(ctx context.Context, groups []*Group, scored [][]*Candidate) error {
	slots := make(chan struct{}, runtime.NumCPU())
	var wg sync.WaitGroup
	defer wg.Wait()
	for i, g := range groups {
		rs, err := m.Candidates(ctx, g)
		if err != nil {
			return fmt.Errorf("find %q: %w", g.Album, err)
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			scored[i] = m.Score(g, rs)
		})
	}
	return nil
}

// agree lets the discs of one album end up on one release. Loose files often
// have one album tag per disc, and each would find a release of its own.
func agree(groups []*Group, scored [][]*Candidate) {
	for i, g := range groups {
		if !g.Loose || len(scored[i]) == 0 || scored[i][0].OK == 0 {
			continue
		}
		mine := scored[i][0]
		for k, other := range groups {
			if k == i || !other.Loose || len(scored[k]) == 0 || scored[k][0].OK == 0 {
				continue
			}
			theirs := scored[k][0]
			if theirs.Release.ReleaseGroup.ID != mine.Release.ReleaseGroup.ID || theirs.Release.ID == mine.Release.ID || len(theirs.Release.Media) <= len(mine.Release.Media) {
				continue
			}
			at := slices.IndexFunc(scored[i], func(c *Candidate) bool { return c.Release.ID == theirs.Release.ID && c.OK == mine.OK })
			if at > 0 && !sameDisc(scored[i][at], theirs) {
				c := scored[i][at]
				scored[i] = slices.Insert(slices.Delete(scored[i], at, at+1), 0, c)
				break
			}
		}
	}
}

func sameDisc(a, b *Candidate) bool {
	discs := map[int]bool{}
	for _, fits := range a.Fits {
		for _, f := range fits {
			if f != nil {
				discs[f.Medium] = true
			}
		}
	}
	for _, fits := range b.Fits {
		if slices.ContainsFunc(fits, func(f *Fit) bool { return f != nil && discs[f.Medium] }) {
			return true
		}
	}
	return false
}

func (m *Matcher) settle(g *Group, cs []*Candidate, all map[*music.File]*Decision) {
	files := g.Files()
	if len(cs) == 0 || cs[0].OK == 0 {
		m.unmatched(g, cs, all)
		return
	}
	c := cs[0]
	n := float64(len(files))
	share, heard, layout := float64(c.OK)/n, float64(c.Acoustic)/n, c.TOC == len(g.Units)
	named := layout || text.Similarity(c.Release.Title, anyBrackets.ReplaceAllString(g.Album, "")) >= 0.6
	// Every song by its sound and to the second: then the title may be longer.
	named = named || share == 1 && heard == 1 && len(files) >= 5 && c.Tracks == len(files) && c.Seconds < 0.5
	sure := share == 1 && named && (layout || c.Tracks == len(files) && heard >= 0.7)
	good := sure || share >= 0.6 && named && (heard >= 0.5 || layout || c.Seconds < 1.5)
	evidence := c.evidence(len(files), layout, named)
	for u, unit := range g.Units {
		for i, f := range unit {
			fit := c.Fits[u][i]
			d := &Decision{File: f, Group: g, Candidate: c, Candidates: cs[:min(3, len(cs))], Fit: fit, Kind: Ask, Why: WhyUncertain, Evidence: evidence}
			all[f] = d
			switch {
			case fit != nil && named && cutShort(f, fit):
				d.Why = WhyDamaged
			case good && fit != nil && fit.OK:
				d.Kind, d.Why, d.Sure = Album, "", sure
				if fit.Acoustic {
					d.Evidence = append(slices.Clone(evidence), "AcoustID knows this file as this track")
				}
			case good:
				d.Why = WhyOddTrack
			}
		}
	}
}

// unmatched decides about an album that no release fits. Complete tags are
// enough if nobody else knows the songs.
func (m *Matcher) unmatched(g *Group, cs []*Candidate, all map[*music.File]*Decision) {
	files := g.Files()
	if g.complete() && m.unheard(files) {
		for _, f := range files {
			all[f] = &Decision{File: f, Group: g, Kind: Tagged, Evidence: []string{
				"Neither MusicBrainz nor AcoustID knows this album", "The tags are complete, from the first track to the last",
			}}
		}
		return
	}
	for _, f := range files {
		all[f] = &Decision{File: f, Group: g, Kind: Ask, Why: WhyNoCandidate, Candidates: cs}
		if g.Album == "" || g.Loose && len(files) == 1 {
			if d := m.single(f); d.Kind == Single {
				all[f] = d
			}
		}
	}
}

func cutShort(f *music.File, fit *Fit) bool {
	want := float64(fit.Track.Length) / 1000
	return fit.Titles >= 0.8 && want > 0 && f.Duration < want-missingSecs && !f.Lossless() && (!fit.Acoustic || f.Has(music.FlagHole))
}

func (c *Candidate) evidence(files int, layout, named bool) []string {
	var out []string
	if layout {
		out = append(out, "The disc layout is exactly the same")
	}
	if c.Acoustic > 0 {
		out = append(out, fmt.Sprintf("AcoustID recognizes %d of %d files", c.Acoustic, files))
	}
	out = append(out, fmt.Sprintf("%d of %d tracks fit", c.OK, c.Tracks))
	if c.Seconds < noLength {
		out = append(out, fmt.Sprintf("Lengths differ by %.1f s on average", c.Seconds))
	}
	if named {
		out = append(out, "The album title fits")
	}
	return out
}

// settleOddOnes gives files that don't fit a loose album a second chance as a
// single. Files from an album folder stay with their album and wait.
func (m *Matcher) settleOddOnes(g *Group, all map[*music.File]*Decision) {
	if !g.Loose || len(g.Units[0]) > 1 {
		return
	}
	for _, f := range g.Files() {
		if d := all[f]; d.Kind == Ask && d.Why == WhyOddTrack {
			if s := m.single(f); s.Kind == Single {
				all[f] = s
			}
		}
	}
}

// single identifies one file by its recording: sound, artist, title, version
// and length all have to agree.
func (m *Matcher) single(f *music.File) *Decision {
	name := strings.ReplaceAll(stem(f.Path), "_opus-best", "")
	words := text.Key(f.Tags.Artist + " " + f.Tags.Title + " " + name)
	titles := text.Key(name + " " + f.Tags.Title)
	var near []acoustid.Hit
	var best, loose *acoustid.Hit
	gap, looseGap := math.Inf(1), math.Inf(1)
	for _, h := range m.Hits[f.SHA256] {
		if h.Title == "" {
			continue
		}
		diff := math.Inf(1)
		if h.Duration > 0 {
			diff = abs(f.Duration - h.Duration)
		}
		agrees := h.Score >= surelyHeard && names(h, words) && strings.Contains(titles, text.Core(h.Title)) &&
			text.SameVersion(name, h.Title, "edit", "cover") && !coverOf(h, name)
		if agrees && diff <= sameLengthSecs {
			if diff < gap {
				hit := h
				best, gap = &hit, diff
			}
			continue
		}
		// The sound of a video starts or ends a little later than the record.
		if agrees && h.Score >= clearlyHeard && diff <= min(looseSecs, looseShare*f.Duration) && diff < looseGap {
			hit := h
			loose, looseGap = &hit, diff
		}
		near = append(near, h)
	}
	if best == nil && loose != nil {
		return &Decision{File: f, Kind: Single, Recording: loose, Evidence: []string{
			fmt.Sprintf("AcoustID is %.0f%% sure", loose.Score*100), fmt.Sprintf("Artist and title agree, the length differs by %.0f s", looseGap),
		}}
	}
	if best != nil {
		return &Decision{File: f, Kind: Single, Recording: best, Evidence: []string{
			fmt.Sprintf("AcoustID is %.0f%% sure", best.Score*100), "Artist, title and length agree",
		}}
	}
	slices.SortStableFunc(near, func(a, b acoustid.Hit) int {
		return cmp.Compare(abs(f.Duration-a.Duration), abs(f.Duration-b.Duration))
	})
	d := &Decision{File: f, Kind: Ask, Why: WhyUnknown, Hits: near[:min(3, len(near))]}
	if len(near) > 0 {
		d.Why = WhyNoReliable
	}
	return d
}

func names(h acoustid.Hit, words string) bool {
	return slices.ContainsFunc(h.Artists, func(a string) bool {
		return slices.ContainsFunc(spellings(a), func(s string) bool {
			k := text.Key(s)
			return len([]rune(k)) > 2 && strings.Contains(words, k)
		})
	})
}

// spellings returns an artist the way file names have it: "P!nk" as "Pink",
// and "Somebody & The Band" without the band.
func spellings(artist string) []string {
	out := []string{artist, strings.ReplaceAll(artist, "!", "i")}
	if lead, _, ok := strings.Cut(artist, " & "); ok && len([]rune(text.Key(lead))) >= 8 {
		out = append(out, lead)
	}
	return out
}

// coverOf notices "Famous Band - Song (cover by Somebody)": AcoustID then may
// name the famous band, but the file is somebody else's.
func coverOf(h acoustid.Hit, name string) bool {
	k := text.Key(name)
	if !strings.Contains(k, "cover") || len(h.Artists) == 0 {
		return false
	}
	a := regexp.QuoteMeta(text.Key(h.Artists[0]))
	return !regexp.MustCompile(a + ".*cover|cover.*" + a).MatchString(k)
}

// Better reports whether a is the better copy: intact before damaged, true
// lossless before lossy, then by bitrate.
func Better(a, b *music.File) bool { return quality(a, b) > 0 }

func quality(a, b *music.File) int {
	if d := grade(a) - grade(b); d != 0 {
		return d
	}
	if d := cmp.Compare(weighted(a), weighted(b)); d != 0 && (!a.Lossless() || !b.Lossless()) {
		return d
	}
	if a.Lossless() && b.Lossless() {
		if d := cmp.Or(a.Bits-b.Bits, a.Rate-b.Rate); d != 0 {
			return d
		}
	}
	if d := boolInt(b.Has(music.FlagDecodeWarning)) - boolInt(a.Has(music.FlagDecodeWarning)); d != 0 {
		return d
	}
	return 0
}

// grade puts whole classes of files in order. A lossless file made from an
// MP3 is no better than the MP3 but still beats a damaged file.
func grade(f *music.File) int {
	g := 0
	if !f.Damaged() {
		g += 4
	}
	if f.Lossless() && !f.Has(music.FlagLossyOrigin) {
		g += 2
	}
	return g
}

// weighted compares bitrates across codecs: Opus needs fewer bits than MP3.
func weighted(f *music.File) float64 {
	w := map[string]float64{"opus": 1.6, "vorbis": 1.3, "aac": 1.3}[f.Codec]
	return float64(f.Bitrate) * max(1, w)
}

// tidier breaks ties between equally good copies by their names.
func tidier(a, b *music.File) int {
	return cmp.Or(
		quality(b, a),
		boolInt(copyMark.MatchString(a.Path))-boolInt(copyMark.MatchString(b.Path)),
		len(a.Path)-len(b.Path),
		strings.Compare(a.Path, b.Path),
	)
}

type place struct {
	release     string
	disc, track int
}

func dropDuplicates(files []*music.File, all map[*music.File]*Decision) {
	places, bytes := map[place][]*music.File{}, map[string][]*music.File{}
	for _, f := range files {
		if d := all[f]; d.Kind == Album {
			p := place{d.Candidate.Release.ID, d.Fit.Medium, d.Fit.Track.Position}
			places[p] = append(places[p], f)
		}
		bytes[f.SHA256] = append(bytes[f.SHA256], f)
	}
	mark := func(f, kept *music.File, why string) {
		all[f] = &Decision{File: f, Group: all[f].Group, Kind: Duplicate, Kept: kept, Evidence: []string{why}}
	}
	for _, fs := range places {
		slices.SortFunc(fs, tidier)
		for _, f := range fs[1:] {
			if s := audio.SameAudio(f.Raw, fs[0].Raw); s >= sameTrackSound {
				mark(f, fs[0], fmt.Sprintf("Same track of the same release, sounds %.0f%% alike", s*100))
			} else {
				all[f].Kind, all[f].Why = Ask, WhySecondFile
			}
		}
	}
	for _, fs := range bytes {
		slices.SortFunc(fs, func(a, b *music.File) int {
			return cmp.Or(boolInt(all[a].Kind != Album)-boolInt(all[b].Kind != Album), tidier(a, b))
		})
		for _, f := range fs[1:] {
			if all[f].Kind != Duplicate && (all[f].Group == nil || all[f].Group.Loose) {
				mark(f, fs[0], "The files are identical, byte for byte")
			}
		}
	}
	dropLooseCopies(files, all, mark)
}

// dropLooseCopies finds files without an album whose recording another file
// already has.
func dropLooseCopies(files []*music.File, all map[*music.File]*Decision, mark func(f, kept *music.File, why string)) {
	type pair struct {
		kept *music.File
		like float64
	}
	var loose []*music.File
	for _, f := range files {
		if d := all[f]; d.Kind != Duplicate && d.Kind != Album && (d.Group == nil || d.Group.Loose && len(d.Group.Units[0]) == 1) {
			loose = append(loose, f)
		}
	}
	found := make([][]pair, len(loose))
	slots, wg := make(chan struct{}, runtime.NumCPU()), sync.WaitGroup{}
	for i, f := range loose {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			for _, k := range files {
				if k == f || abs(k.Duration-f.Duration) > sameLengthSecs {
					continue
				}
				if s := audio.SameAudio(f.Raw, k.Raw); s >= sameSongSound {
					found[i] = append(found[i], pair{k, s})
				}
			}
			slices.SortFunc(found[i], func(a, b pair) int { return cmp.Or(cmp.Compare(b.like, a.like), byPath(a.kept, b.kept)) })
		})
	}
	wg.Wait()
	for i, f := range loose {
		for _, p := range found[i] {
			k := all[p.kept]
			keptTitle := stem(p.kept.Path)
			if k.Kind == Album {
				keptTitle = k.Fit.Track.Title
			}
			if k.Kind == Duplicate || grade(p.kept) < grade(f) || !text.SameVersion(stem(f.Path), keptTitle, "edit") {
				continue
			}
			if k.Kind == Album || tidier(p.kept, f) < 0 {
				mark(f, p.kept, fmt.Sprintf("Same recording, sounds %.0f%% alike", p.like*100))
				break
			}
		}
	}
}

// Artists returns the album artist: equal partners together, guests left out.
func Artists(ac []musicbrainz.Credit) (name string, ids []string) {
	if len(ac) == 0 {
		return "", nil
	}
	n := 1
	for n < len(ac) && !guestWords.MatchString(ac[n-1].JoinPhrase) {
		n++
	}
	for i, c := range ac[:n] {
		name += c.Name
		if i < n-1 {
			name += c.JoinPhrase
		}
		ids = append(ids, c.Artist.ID)
	}
	return name, ids
}

var guestWords = regexp.MustCompile(`(?i)feat|with|presents|conduct`)
