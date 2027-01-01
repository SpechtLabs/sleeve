package match

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/text"
)

// nameless matches what programs write if they don't know a name.
var nameless = regexp.MustCompile(`(?i)^\W*(unknown|unbekannt|untitled|various|track|titel|titelnummer|audiotrack|spur)\w*(\s+(artists?|interpret(en)?|album|title))?[\W\d]*$`)

// dash separates artist and album in the name of a folder.
var dash = regexp.MustCompile(`\s*[-–—]\s+|\s+[-–—]\s*|[-–—]`)

// reading is one way to understand the name of a folder.
type reading struct{ album, artist string }

// readings splits "Album-Artist" or "Artist - Album" at every dash. Nobody
// knows which one comes first, so MusicBrainz has to say.
func readings(name string) []reading {
	name = strings.TrimSpace(anyBrackets.ReplaceAllString(folderYear.ReplaceAllString(name, ""), ""))
	var out []reading
	for _, at := range dash.FindAllStringIndex(name, 4) {
		a, b := strings.TrimSpace(name[:at[0]]), strings.TrimSpace(name[at[1]:])
		if text.Key(a) != "" && text.Key(b) != "" {
			out = append(out, reading{album: b, artist: a}, reading{album: a, artist: b})
		}
	}
	return out
}

// named finds the album of loose files through the name of the drop. The
// browser sends a folder's files without the folder, so its name is all that
// is left of it. An album is only accepted if most files fit it.
func (m *Matcher) named(ctx context.Context, files []*music.File) (g *Group, rest []*music.File, err error) {
	var mine []*music.File
	numbers := map[int]bool{}
	for _, f := range files {
		if n := trackNo(f); path.Dir(f.Path) == "." && n > 0 && !numbers[n] {
			numbers[n] = true
			mine = append(mine, f)
		} else {
			rest = append(rest, f)
		}
	}
	if len(mine) < pileFiles || len(mine) < len(rest) {
		return nil, files, nil
	}
	for _, r := range readings(m.Name) {
		g := newGroup(m.Name, map[string][]*music.File{"1": mine}, false)
		g.Album, g.Artist = r.album, r.artist
		rs, err := m.Candidates(ctx, g)
		if err != nil {
			return nil, nil, err
		}
		if cs := m.Score(g, rs); len(cs) > 0 && float64(cs[0].OK) >= 0.6*float64(len(mine)) {
			return g, rest, nil
		}
	}
	return nil, files, nil
}

// complete says whether the tags describe a whole album on their own: every
// song has its names, and the tracks count from 1 without a gap.
func (g *Group) complete() bool {
	files := g.Files()
	if g.Loose || len(files) < pileFiles || text.Key(g.Album) == "" || nameless.MatchString(g.Album) {
		return false
	}
	album, discs := text.Key(files[0].Tags.Album), map[int][]int{}
	for _, f := range files {
		t := f.Tags
		if text.Key(t.Album) != album || album == "" || f.Damaged() || f.Error != "" {
			return false
		}
		if t.Track == 0 || text.Key(t.Title) == "" || text.Key(t.Artist) == "" || nameless.MatchString(t.Title) || nameless.MatchString(t.Artist) {
			return false
		}
		discs[max(1, t.Disc)] = append(discs[max(1, t.Disc)], t.Track)
	}
	for disc := 1; disc <= len(discs); disc++ {
		tracks := discs[disc]
		slices.Sort(tracks)
		for i, n := range tracks {
			if n != i+1 {
				return false
			}
		}
		if len(tracks) == 0 {
			return false
		}
	}
	return true
}

// unheard says that AcoustID doesn't know the songs either. If it does, then
// MusicBrainz most likely has the album and only the search missed it, so a
// person should look.
func (m *Matcher) unheard(files []*music.File) bool {
	if !m.Asked {
		return false
	}
	known := 0
	for _, f := range files {
		if f.Fingerprint == "" || slices.ContainsFunc(m.Hits[f.SHA256], func(h acoustid.Hit) bool { return h.Score >= surelyHeard && h.Title != "" }) {
			known++
		}
	}
	return known*5 <= len(files)
}
