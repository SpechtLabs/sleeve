package match

import (
	"cmp"
	"context"
	"errors"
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

// The outcomes. Only Album, Single, Named and Tagged put a file into the library
// without a person.
const (
	Album     Kind = "album"     // belongs to a track of a release
	Single    Kind = "single"    // a known recording without its album
	Named     Kind = "named"     // a song that only its tags and its file name describe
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
	WhyClip        = "clip"         // the song is known, and it's much longer
)

const (
	sameTrackSound = 0.85 // two files on the same album track
	sameSongSound  = 0.93 // two files without a common album
	missingSecs    = 8
	surelyHeard    = 0.9
	clearlyHeard   = 0.93 // enough for a song with a few seconds more or less
	videoSecs      = 45   // a video has an intro or an end that the record lacks
	videoShare     = 0.25
	liveSecs       = 15.0
	albumFiles     = 5       // that many files with one album title are an album, and not single songs
	longestSong    = 15 * 60 // a mix, a show or a book needs a person
)

// Decision is what sleeve decided about one file, and why.
type Decision struct {
	File       *music.File          `json:"-"`
	Group      *Group               `json:"-"`
	Candidate  *Candidate           `json:"-"`
	Fit        *Fit                 `json:"fit,omitempty"`
	Recording  *acoustid.Hit        `json:"recording,omitempty"`
	Kept       *music.File          `json:"-"` // the better copy of a duplicate
	Kind       Kind                 `json:"kind"`
	Why        string               `json:"why,omitempty"`
	Said       Said                 `json:"-"` // names for a song without a recording
	Credit     []musicbrainz.Credit `json:"-"` // who that is, if MusicBrainz knows it
	Evidence   []string             `json:"evidence,omitempty"`
	Hits       []acoustid.Hit       `json:"hits,omitempty"` // near misses, for the inbox
	Candidates []*Candidate         `json:"-"`
	Sure       bool                 `json:"sure,omitempty"` // everything about the album agrees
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
	}
	if err := m.askByName(ctx, files, all); err != nil {
		return nil, err
	}
	for _, g := range groups {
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

// single identifies one file by its recording: sound, artist, title and
// version have to agree. The length may differ by the intro of a video.
func (m *Matcher) single(f *music.File) *Decision {
	said := Read(f)
	name := Clean(stem(f.Path))
	words := text.Key(f.Tags.Artist + " " + f.Tags.Title + " " + name)
	titles := text.Key(name + " " + f.Tags.Title)
	var near []acoustid.Hit
	var best *acoustid.Hit
	gap := math.Inf(1)
	for _, h := range m.Hits[f.SHA256] {
		if h.Title == "" {
			continue
		}
		diff := math.Inf(1)
		if h.Duration > 0 {
			diff = abs(f.Duration - h.Duration)
		}
		called := strings.Contains(titles, text.Core(h.Title)) || alike(said.Title, h.Title, sameTitle)
		agrees := h.Score >= surelyHeard && called && (names(h, words) || said.Artist != "" && playedBy(h.Artists, said.Artist)) &&
			text.SameVersion(name+" "+f.Tags.Title, h.Title, "edit", "cover") && !coverOf(h, name)
		// The sound of a video starts or ends a little later than the record.
		near = append(near, h)
		if agrees && diff < gap && (diff <= sameLengthSecs || h.Score >= clearlyHeard && diff <= min(videoSecs, videoShare*f.Duration)) {
			hit := h
			best, gap = &hit, diff
		}
	}
	if best != nil {
		lengths := "Artist, title and length agree"
		if gap > sameLengthSecs {
			lengths = fmt.Sprintf("Artist and title agree, the length differs by %.0f s", gap)
		}
		return &Decision{File: f, Kind: Single, Recording: best, Said: said, Evidence: []string{fmt.Sprintf("AcoustID is %.0f%% sure", best.Score*100), lengths}}
	}
	slices.SortStableFunc(near, func(a, b acoustid.Hit) int {
		return cmp.Compare(abs(f.Duration-a.Duration), abs(f.Duration-b.Duration))
	})
	d := &Decision{File: f, Kind: Ask, Why: WhyUnknown, Hits: near[:min(3, len(near))], Said: said}
	if len(near) > 0 {
		d.Why = WhyNoReliable
	}
	return d
}

// askByName gives the songs that AcoustID doesn't settle another chance. Their
// names have to be confirmed by MusicBrainz, by the sound or by the tags.
func (m *Matcher) askByName(ctx context.Context, files []*music.File, all map[*music.File]*Decision) error {
	parts := map[string]int{} // how many files call the same album theirs
	for _, f := range files {
		if d := all[f]; d != nil && d.Kind == Ask && !nameless.MatchString(f.Tags.Album) {
			parts[text.Key(f.Tags.Album)]++
		}
	}
	for _, f := range files {
		d := all[f]
		if k := text.Key(f.Tags.Album); k != "" && parts[k] >= albumFiles && !f.Tags.Delivered {
			continue // an album that MusicBrainz doesn't know stays together
		}
		if d == nil || d.Kind != Ask || f.Damaged() || f.Duration == 0 || f.Duration > longestSong {
			continue
		}
		switch d.Why {
		case WhyUnknown, WhyNoReliable:
		case WhyNoCandidate, WhyOddTrack, WhyUncertain: // an album folder stays together, and a person sees all of it
			alone := d.Group.Loose && len(d.Group.Units) == 1 || d.Why == WhyNoCandidate && f.Tags.Delivered
			if !alone || Labeled(d.Group, m.Name) != "" {
				continue
			}
			d.Said = Read(f)
		default:
			continue
		}
		if d.Said.Cover {
			continue // who sings a cover is hard to tell
		}
		if err := m.byName(ctx, f, d); err != nil {
			return err
		}
	}
	return nil
}

func (m *Matcher) byName(ctx context.Context, f *music.File, d *Decision) error {
	var busy error
	ways := append([]Names{d.Said.Names}, d.Said.Others...)
	for _, n := range ways[:min(4, len(ways))] {
		if n.Artist == "" || n.Title == "" || m.otherSong(f, n) {
			continue
		}
		rs, err := m.Songs(ctx, n)
		if err != nil && (m.Store == nil || !errors.Is(err, music.ErrUnreachable)) {
			return err
		}
		if len(rs) == 0 {
			busy = cmp.Or(busy, err)
			found, err := m.listed(ctx, n, f.Duration)
			if err != nil && !errors.Is(err, music.ErrUnreachable) {
				return err
			}
			if len(found) > 0 {
				d.Kind, d.Why, d.Said.Names = Named, "", Names{found[0].Artist, found[0].Title}
				d.Evidence = []string{"Apple's catalog has a song with this artist, title and length"}
				return nil
			}
			continue
		}
		slices.SortStableFunc(rs, func(a, b musicbrainz.Recording) int {
			return cmp.Compare(distance(f, &n, &a), distance(f, &n, &b))
		})
		r := &rs[0]
		if fitsLength(f.Duration, r.Length, false) {
			d.Kind, d.Why = Single, ""
			d.Recording = &acoustid.Hit{ID: r.ID, Title: r.Title, Artists: credited(r.ArtistCredit), Duration: float64(r.Length) / 1000}
			d.Evidence = []string{"MusicBrainz has a song with this artist, title and length"}
			return nil
		}
		if whole := wholeSong(rs); whole != nil && IsClip(f.Duration, float64(whole.Length)/1000) {
			d.Why = WhyClip
			d.Hits = []acoustid.Hit{{ID: whole.ID, Title: whole.Title, Artists: credited(whole.ArtistCredit), Duration: float64(whole.Length) / 1000}}
			return nil
		}
		d.Kind, d.Why = Named, ""
		if i := slices.IndexFunc(rs, func(r musicbrainz.Recording) bool { return text.SameVersion(n.Title, r.Title) }); i >= 0 {
			r = &rs[i] // an edit of another length is another song
		} else {
			r = &musicbrainz.Recording{Title: n.Title, ArtistCredit: r.ArtistCredit}
		}
		d.Said.Names, d.Credit = Names{musicbrainz.CreditName(r.ArtistCredit), n.Title}, r.ArtistCredit
		if text.Key(n.Title) != text.Key(r.Title) && text.Key(text.WithoutGuests(r.Title)) != "" {
			d.Said.Title = r.Title
		}
		d.Evidence = []string{"MusicBrainz knows this artist with this title, in another length"}
		return nil
	}
	if busy != nil {
		return busy // later, MusicBrainz may know more
	}
	if h := m.unnamed(f, d.Said); h != nil {
		d.Kind, d.Why, d.Recording = Single, "", h
		d.Evidence = []string{fmt.Sprintf("AcoustID is %.0f%% sure", h.Score*100), "Title and length agree, and nobody else has such a song"}
		return nil
	}
	if n := d.Said; n.Sure && !m.otherSong(f, n.Names) {
		d.Kind, d.Why = Named, ""
		d.Evidence = []string{"The tags name artist and title, and nothing speaks against them"}
		if f.Tags.Delivered {
			d.Evidence = []string{"No catalog has this song, but its label gave YouTube the names"}
		}
	}
	return nil
}

// clipShare is how much of a song a file has to hold. Shorter versions than
// that are rare, and the teasers that artists put on YouTube are common.
const clipShare = 0.6

// IsClip says whether a file is too short to be the whole song.
func IsClip(seconds, song float64) bool { return seconds > 0 && seconds < clipShare*song }

// wholeSong returns the shortest recording whose length is known.
func wholeSong(rs []musicbrainz.Recording) *musicbrainz.Recording {
	var out *musicbrainz.Recording
	for i := range rs {
		if r := &rs[i]; r.Length > 0 && (out == nil || r.Length < out.Length) {
			out = r
		}
	}
	return out
}

// distance is how far the lengths are apart. A recording that's only on live
// albums has to fit clearly better if the file doesn't say that it's live.
func distance(f *music.File, n *Names, r *musicbrainz.Recording) float64 {
	d := abs(f.Duration - float64(r.Length)/1000)
	studio := func(x musicbrainz.Release) bool { return !slices.Contains(x.ReleaseGroup.SecondaryTypes, "Live") }
	if len(r.Releases) > 0 && !slices.ContainsFunc(r.Releases, studio) && !text.Versions(n.Title)["live"] {
		d += liveSecs
	}
	return d
}

// otherSong says whether the sound is another song by the same artist. Then
// somebody mixed up the names.
func (m *Matcher) otherSong(f *music.File, n Names) bool {
	other := false
	for _, h := range m.Hits[f.SHA256] {
		if h.Score < surelyHeard || h.Title == "" || h.Duration > 0 && abs(h.Duration-f.Duration) > sameLengthSecs || !playedBy(h.Artists, n.Artist) {
			continue
		}
		if alike(h.Title, n.Title, 0.6) || strings.Contains(text.Key(h.Title), text.Core(n.Title)) {
			return false
		}
		other = true
	}
	return other
}

// unnamed finds the performer of a file that names only its title, or that
// names an uploader instead. Every sure hit with this title has to be by the
// same artist.
func (m *Matcher) unnamed(f *music.File, said Said) *acoustid.Hit {
	var best *acoustid.Hit
	titles := append(make([]string, 0, 1+len(said.Others)), said.Title)
	for _, n := range said.Others {
		titles = append(titles, n.Title)
	}
	for _, h := range m.Hits[f.SHA256] {
		if h.Score < surelyHeard || h.Title == "" || len(h.Artists) == 0 || h.Duration == 0 || abs(h.Duration-f.Duration) > sameLengthSecs {
			continue
		}
		if !slices.ContainsFunc(titles, func(t string) bool { return t != "" && titled(t, h.Title) }) {
			continue
		}
		if best != nil && !playedBy(best.Artists, h.Artists[0]) && !playedBy(h.Artists, best.Artists[0]) {
			return nil
		}
		if best == nil || abs(h.Duration-f.Duration) < abs(best.Duration-f.Duration) {
			hit := h
			best = &hit
		}
	}
	if best != nil && said.Sure && best.Score < 0.95 { // it has to outweigh the tags
		return nil
	}
	return best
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
