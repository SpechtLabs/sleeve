// Package match finds out which release a group of files is. It collects
// candidates from MusicBrainz, compares them track by track, and says how
// sure it is. It never settles for a guess.
package match

import (
	"cmp"
	"context"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/text"
)

const (
	sectorSamples = 588 // per CD sector at 44.1 kHz
	leadIn        = 150 // sectors before the first track
	keepBest      = 8
	maxOrders     = 2000 // ways to put folders onto discs
	noLength      = 99
)

var (
	volume   = regexp.MustCompile(`(?i)\bvol\b\.?`)
	censored = regexp.MustCompile(`(?i)clean|edited|censored`)
)

// Fit is the place of one file on a candidate release.
type Fit struct {
	Track    *musicbrainz.Track `json:"track"`
	Titles   float64            `json:"titles"`  // how alike the titles are
	Seconds  float64            `json:"seconds"` // difference in length, or 99
	Medium   int                `json:"medium"`
	Acoustic bool               `json:"acoustic"` // AcoustID names this recording
	Version  bool               `json:"version"`  // both studio, or both live, ...
	OK       bool               `json:"ok"`
	OtherMix bool               `json:"otherMix"` // the disc has the song in several mixes, and the file names another one
	Context  bool               `json:"context"`  // accepted because the rest of the album fits
}

// Candidate is a release that a group might be.
type Candidate struct {
	Release  *musicbrainz.Release `json:"release"`
	Artist   string               `json:"artist"`
	Fits     [][]*Fit             `json:"fits"` // by disc and file
	order    []float64
	date     string
	OK       int     `json:"ok"`
	Acoustic int     `json:"acoustic"`
	Tracks   int     `json:"tracks"` // on the discs that were compared
	TOC      int     `json:"toc"`    // discs with exactly the same layout
	Seconds  float64 `json:"seconds"`
}

// Fit returns how a file fits, or nil.
func (c *Candidate) Fit(g *Group, f *music.File) *Fit {
	for u, unit := range g.Units {
		for i, x := range unit {
			if x == f {
				return c.Fits[u][i]
			}
		}
	}
	return nil
}

// Matcher finds candidates.
type Matcher struct {
	MB *musicbrainz.Client
	// Store is asked when MusicBrainz is down or doesn't know a song. It may
	// be nil.
	Store Catalog
	// Hits holds what AcoustID said, by SHA-256.
	Hits map[string][]acoustid.Hit
	// Asked says that AcoustID was asked about every file. Only then does no
	// hit mean that it doesn't know the song.
	Asked bool
	// Name is what the drop is called: mostly the folder it came from.
	Name string
}

// heard returns the recordings that AcoustID is reasonably sure about.
func (m *Matcher) heard(f *music.File) map[string]bool {
	out := map[string]bool{}
	for _, h := range m.Hits[f.SHA256] {
		if h.Score >= 0.8 {
			out[h.ID] = true
		}
	}
	return out
}

// sectors returns the track lengths of an untouched CD rip, or nil.
func sectors(u []*music.File) []int {
	out := make([]int, 0, len(u))
	for i, f := range u {
		if f.Codec != "flac" || f.Rate != 44100 || f.Bits != 16 {
			return nil
		}
		if f.Samples%sectorSamples != 0 && i < len(u)-1 {
			return nil
		}
		out = append(out, int(math.RoundToEven(float64(f.Samples)/sectorSamples)))
	}
	return out
}

func toc(lengths []int) string {
	at := []int{leadIn}
	for _, l := range lengths {
		at = append(at, at[len(at)-1]+l)
	}
	parts := []string{"1", strconv.Itoa(len(lengths)), strconv.Itoa(at[len(at)-1])}
	for _, o := range at[:len(at)-1] {
		parts = append(parts, strconv.Itoa(o))
	}
	return strings.Join(parts, " ")
}

// Candidates collects releases for a group: by disc layout first, then by
// name.
func (m *Matcher) Candidates(ctx context.Context, g *Group) ([]musicbrainz.Release, error) {
	found := newReleases()
	for _, u := range g.Units {
		l := sectors(u)
		if len(l) < 2 {
			continue
		}
		rs, err := m.MB.ByTOC(ctx, toc(l))
		if err != nil {
			return nil, err
		}
		found.add(rs)
		for i := range found.list {
			if g.plausible(&found.list[i], len(l)) {
				return found.list, nil
			}
		}
	}
	groups, err := m.search(ctx, g)
	if err != nil {
		return nil, err
	}
	for _, id := range groups {
		rs, err := m.MB.Pressings(ctx, id)
		if err != nil {
			return nil, err
		}
		found.add(rs)
	}
	return found.list, nil
}

type releases struct {
	at   map[string]int
	list []musicbrainz.Release
}

func newReleases() *releases { return &releases{at: map[string]int{}} }

func (r *releases) add(rs []musicbrainz.Release) {
	for i := range rs {
		if at, ok := r.at[rs[i].ID]; ok {
			r.list[at] = rs[i]
			continue
		}
		r.at[rs[i].ID] = len(r.list)
		r.list = append(r.list, rs[i])
	}
}

// plausible says whether a release found by disc layout also has the right
// name and enough discs.
func (g *Group) plausible(r *musicbrainz.Release, tracks int) bool {
	if text.Similarity(r.Title, cleanAlbum(g.Album)) < 0.6 || len(r.Media) < len(g.Units) {
		return false
	}
	return slices.ContainsFunc(r.Media, func(m musicbrainz.Medium) bool { return len(m.Tracks) == tracks })
}

func (m *Matcher) search(ctx context.Context, g *Group) ([]string, error) {
	album, artist := cleanAlbum(g.Album), g.Artist
	if text.Key(album) == "" {
		return nil, nil
	}
	a, b := musicbrainz.Escape(album), musicbrainz.Escape(artist)
	queries := []string{`release:"` + a + `" AND artist:"` + b + `"`}
	if artist == VariousArtists {
		queries = []string{`release:"` + a + `"`}
	}
	if volume.MatchString(album) {
		queries = append(queries, `release:"`+musicbrainz.Escape(volume.ReplaceAllString(album, "Volume"))+`"`)
	}
	queries = append(queries, "release:("+a+") AND artist:("+b+")")
	for _, q := range queries {
		rs, err := m.MB.Search(ctx, q)
		if err != nil {
			return nil, err
		}
		weight, ids := map[string]float64{}, []string{}
		for i := range rs {
			s := text.Similarity(rs[i].Title, album)
			if s < 0.6 {
				continue
			}
			id := rs[i].ReleaseGroup.ID
			if _, ok := weight[id]; !ok {
				ids = append(ids, id)
			}
			weight[id] += s + float64(rs[i].Score)/200
		}
		if len(ids) > 0 {
			slices.SortStableFunc(ids, func(x, y string) int { return cmp.Compare(weight[y], weight[x]) })
			return ids[:min(3, len(ids))], nil
		}
	}
	return nil, nil
}

// Score compares a group with every release and returns the best first.
func (m *Matcher) Score(g *Group, rs []musicbrainz.Release) []*Candidate {
	var out []*Candidate
	for i := range rs {
		if c := m.candidate(g, &rs[i]); c != nil {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b *Candidate) int {
		if d := slices.Compare(a.order, b.order); d != 0 {
			return d
		}
		return strings.Compare(a.date, b.date)
	})
	return out[:min(keepBest, len(out))]
}

type discFit struct {
	medium *musicbrainz.Medium
	fits   []*Fit
	ok     int
	heard  int
	toc    bool
}

func (m *Matcher) candidate(g *Group, r *musicbrainz.Release) *Candidate {
	if len(r.Media) < len(g.Units) {
		return nil
	}
	table := make([][]*discFit, len(g.Units))
	for u, unit := range g.Units {
		l := sectors(unit)
		for i := range r.Media {
			table[u] = append(table[u], m.disc(unit, l, &r.Media[i]))
		}
	}
	best := bestOrder(table, g)
	if best == nil {
		return nil
	}
	c := &Candidate{Release: r, Artist: musicbrainz.CreditName(r.ArtistCredit), Seconds: noLength}
	sum, n := 0.0, 0
	for _, d := range best {
		c.Fits = append(c.Fits, d.fits)
		c.OK += d.ok
		c.Acoustic += d.heard
		c.Tracks += len(d.medium.Tracks)
		c.TOC += boolInt(d.toc)
		for _, f := range d.fits {
			if f != nil && f.OK && f.Seconds < noLength {
				sum, n = sum+f.Seconds, n+1
			}
		}
	}
	if n > 0 {
		c.Seconds = math.Round(sum/float64(n)*100) / 100
	}
	c.rank(g)
	return c
}

// bestOrder tries which folder is which disc.
func bestOrder(table [][]*discFit, g *Group) []*discFit {
	var best []*discFit
	top, tried := math.Inf(-1), 0
	used, pick := make([]bool, len(table[0])), make([]int, 0, len(table))
	var walk func(u int)
	walk = func(u int) {
		if tried >= maxOrders {
			return
		}
		if u == len(table) {
			tried++
			score, discs := 0.0, make([]*discFit, 0, len(pick))
			for i, k := range pick {
				d := table[i][k]
				if d == nil {
					return
				}
				discs = append(discs, d)
				score += float64(d.ok) - 0.02*math.Abs(float64(len(d.medium.Tracks)-len(g.Units[i]))) - 0.001*math.Abs(float64(k-i))
			}
			if score > top+1e-12 {
				top, best = score, discs
			}
			return
		}
		for k := range used {
			if used[k] {
				continue
			}
			used[k], pick = true, append(pick, k)
			walk(u + 1)
			used[k], pick = false, pick[:len(pick)-1]
		}
	}
	walk(0)
	return best
}

func isVideo(format string) bool {
	return strings.Contains(format, "DVD") || strings.Contains(format, "Blu") || strings.Contains(format, "VHS")
}

// rank prepares the comparison of candidates. Smaller comes first, and every
// value only counts if all earlier ones are equal.
func (c *Candidate) rank(g *Group) {
	r, n := c.Release, len(g.Files())
	flag := func(b bool) float64 { return float64(boolInt(b)) }
	key := []rune(text.Key(g.Artist))
	other := g.Artist != VariousArtists && text.Similarity(c.Artist, g.Artist) < 0.5 && !strings.Contains(text.Key(c.Artist), string(key[:min(5, len(key))]))
	discs, tracks, analog := 0, 0, false
	for i := range r.Media {
		m := &r.Media[i]
		analog = analog || strings.Contains(m.Format, "Vinyl") || strings.Contains(m.Format, "Cassette")
		if !isVideo(m.Format) {
			discs++
			tracks += m.TrackCount
		}
	}
	dist := func(a, b int) float64 { return math.Abs(float64(a - b)) }
	clean := censored.MatchString(r.Disambiguation) && !censored.MatchString(g.Album)
	year := r.Date[:min(4, len(r.Date))]
	c.order = []float64{
		flag(other), -float64(c.OK), -float64(c.TOC), flag(clean), flag(analog), flag(discs != len(g.Units)),
		dist(c.Tracks, n), dist(tracks, n), flag(r.Status != "Official"), math.RoundToEven(c.Seconds), flag(year != g.Year), flag(len(r.Date) != 10),
	}
	if c.date = r.Date; c.date == "" {
		c.date = "9"
	}
}

// disc puts the files of one folder onto the tracks of one medium.
func (m *Matcher) disc(files []*music.File, lengths []int, med *musicbrainz.Medium) *discFit {
	tracks := med.Tracks
	if len(tracks) == 0 {
		return nil
	}
	n := max(len(files), len(tracks))
	cost, fits := make([][]float64, n), make([][]*Fit, len(files))
	for i := range cost {
		cost[i] = make([]float64, n)
		for j := range cost[i] {
			cost[i][j] = 2
		}
	}
	// A single often has one song in several mixes. Elsewhere "(EP Version)"
	// in a title says nothing about which track it is.
	songs := map[string]int{}
	for i := range tracks {
		songs[text.Core(tracks[i].Title)]++
	}
	for i, f := range files {
		t, heard, no := title(f), m.heard(f), trackNo(f)
		fits[i] = make([]*Fit, len(tracks))
		for j := range tracks {
			x := &tracks[j]
			fit := &Fit{Track: x, Medium: med.Position, Titles: text.Similarity(t, x.Title), Seconds: noLength, Acoustic: heard[x.Recording.ID]}
			fit.Version = text.SameVersion(t, x.Title+" "+x.Recording.Disambiguation, "edit")
			fit.OtherMix = t != "" && songs[text.Core(x.Title)] > 1 && !text.SameMix(t, x.Title)
			c := 1.2 - 0.5*fit.Titles - 0.1
			if x.Length > 0 {
				fit.Seconds = abs(f.Duration - float64(x.Length)/1000)
				c += 0.1 - 0.3*max(0, 1-fit.Seconds/10)
			}
			if fit.Acoustic {
				c -= 0.25
			}
			if no == x.Position {
				c -= 0.1
			}
			if !fit.Version {
				c += 0.1
			}
			if fit.OtherMix {
				c += 0.2
			}
			cost[i][j], fits[i][j] = c, fit
		}
	}
	d := &discFit{medium: med, toc: sameTOC(lengths, med), fits: make([]*Fit, len(files))}
	places := assign(cost)
	for i, f := range files {
		if j := places[i]; j < len(tracks) {
			fit := fits[i][j]
			fit.judge(f)
			d.fits[i] = fit
			d.ok += boolInt(fit.OK)
		}
	}
	enough := float64(d.ok) >= 0.6*float64(len(files))
	d.ok = 0
	for _, fit := range d.fits {
		if fit == nil {
			continue
		}
		// An odd title is fine if the disc layout is the same, or if the
		// recording and its length fit into an album that fits as a whole.
		if !fit.OK && (d.toc && fit.Seconds <= 3 || enough && !fit.OtherMix && fit.Acoustic && fit.Seconds <= 1.5) {
			fit.OK, fit.Context = true, true
		}
		d.ok += boolInt(fit.OK)
		d.heard += boolInt(fit.Acoustic)
	}
	return d
}

func (t *Fit) judge(f *music.File) {
	known := t.Seconds < noLength
	switch {
	case t.OtherMix: // mixes of a song share fingerprints, because people send in wrong tags
	case t.Acoustic && (!known || t.Seconds < 12) && (t.Titles >= 0.5 || f.Tags.Title == ""),
		t.Titles >= 0.8 && t.Version && known && t.Seconds <= 4,
		t.Titles >= 0.95 && t.Version && known && t.Seconds <= 6:
		t.OK = true
	}
}

// sameTOC compares track lengths in sectors. The last track may differ,
// because rippers treat the lead-out differently.
func sameTOC(lengths []int, med *musicbrainz.Medium) bool {
	if len(lengths) == 0 || len(lengths) != len(med.Tracks) {
		return false
	}
	for _, d := range med.Discs {
		if len(d.Offsets) != len(lengths) {
			continue
		}
		same := true
		for i := range lengths {
			end := d.Sectors
			if i+1 < len(d.Offsets) {
				end = d.Offsets[i+1]
			}
			if i == len(lengths)-1 && i > 0 {
				break
			}
			diff := lengths[i] - (end - d.Offsets[i])
			same = same && diff >= -1 && diff <= 1
		}
		if same {
			return true
		}
	}
	return false
}
