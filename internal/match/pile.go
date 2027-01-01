package match

import (
	"context"
	"slices"
	"strings"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/text"
)

const (
	pileFiles = 3   // fewer files than that don't make an album
	pileShare = 0.4 // of the album's tracks have to be in the pile
)

// pile rebuilds albums from files that have lost their folders and tags. It
// asks AcoustID's recordings which albums they are on, and takes the album
// that explains the most files. Then it looks at the rest again.
func (m *Matcher) pile(ctx context.Context, files []*music.File) (groups []*Group, rest []*music.File, err error) {
	if len(files) < pileFiles {
		return nil, files, nil
	}
	on, info := map[string]map[*music.File]bool{}, map[string]*musicbrainz.Release{}
	for _, f := range files {
		hits := m.certain(f)
		for _, h := range hits {
			rs, err := m.MB.Albums(ctx, h.ID)
			if err != nil {
				return nil, nil, err
			}
			for i := range rs {
				id := rs[i].ID
				if on[id] == nil {
					on[id], info[id] = map[*music.File]bool{}, &rs[i]
				}
				on[id][f] = true
			}
		}
	}
	left := map[*music.File]bool{}
	for _, f := range files {
		left[f] = true
	}
	for {
		best, n := "", 0
		for id, fs := range on {
			count := 0
			for f := range fs {
				if left[f] {
					count++
				}
			}
			if count > n || count == n && n > 0 && preferred(info[id], info[best]) {
				best, n = id, count
			}
		}
		if n < pileFiles || float64(n) < pileShare*float64(tracksOn(info[best])) {
			if best == "" || n < pileFiles {
				break
			}
			delete(on, best) // a huge collection, try the next one
			continue
		}
		g := &Group{Key: "pile:" + best, Loose: true, Copies: map[string]string{}, Album: info[best].Title, Artist: musicbrainz.CreditName(info[best].ArtistCredit), Year: info[best].Date[:min(4, len(info[best].Date))]}
		var fs []*music.File
		for f := range on[best] {
			if left[f] {
				fs = append(fs, f)
				delete(left, f)
			}
		}
		slices.SortFunc(fs, byPath)
		g.Units = m.byDisc(ctx, best, g.withoutCopies(fs))
		groups = append(groups, g)
	}
	for _, f := range files {
		if left[f] {
			rest = append(rest, f)
		}
	}
	return groups, rest, nil
}

// certain returns the recordings AcoustID is sure about. One recording per
// title is enough, since the same song often has several entries.
func (m *Matcher) certain(f *music.File) []acoustid.Hit {
	var out []acoustid.Hit
	for _, h := range m.Hits[f.SHA256] {
		if h.Score < surelyHeard || h.Duration > 0 && abs(h.Duration-f.Duration) > sameLengthSecs {
			continue
		}
		if !slices.ContainsFunc(out, func(x acoustid.Hit) bool { return x.ID == h.ID }) {
			out = append(out, h)
		}
		if len(out) == 3 {
			break
		}
	}
	return out
}

// byDisc splits the files of a release into its discs by asking which medium
// has their recordings.
func (m *Matcher) byDisc(ctx context.Context, release string, files []*music.File) [][]*music.File {
	r, err := m.MB.Release(ctx, release)
	if err != nil || len(r.Media) < 2 {
		return [][]*music.File{files}
	}
	units := make([][]*music.File, len(r.Media))
	for _, f := range files {
		heard, at := m.heard(f), 0
		for i := range r.Media {
			if slices.ContainsFunc(r.Media[i].Tracks, func(t musicbrainz.Track) bool { return heard[t.Recording.ID] }) {
				at = i
				break
			}
		}
		units[at] = append(units[at], f)
	}
	return slices.DeleteFunc(units, func(u []*music.File) bool { return len(u) == 0 })
}

func tracksOn(r *musicbrainz.Release) int {
	n := 0
	for i := range r.Media {
		if !isVideo(r.Media[i].Format) {
			n += r.Media[i].TrackCount
		}
	}
	return n
}

// preferred picks between two albums that explain equally many files: studio
// album before collection, then the one with fewer other songs, then the
// older one.
func preferred(a, b *musicbrainz.Release) bool {
	if b == nil {
		return true
	}
	if x, y := len(a.ReleaseGroup.SecondaryTypes), len(b.ReleaseGroup.SecondaryTypes); x != y {
		return x < y
	}
	if x, y := tracksOn(a), tracksOn(b); x != y {
		return x < y
	}
	date := func(r *musicbrainz.Release) string {
		if r.Date == "" {
			return "9"
		}
		return r.Date
	}
	if a.Date != b.Date {
		return date(a) < date(b)
	}
	return a.ID < b.ID
}

// SameRecording says whether two files hold the same recording, by sound and
// length. It's how sleeve finds a song that the library already has.
func SameRecording(a, b *music.File) bool {
	return a.SampleMD5 != "" && a.SampleMD5 == b.SampleMD5 || abs(a.Duration-b.Duration) <= sameLengthSecs && audio.SameAudio(a.Raw, b.Raw) >= sameSongSound
}

// PoorerCopy says whether a may be the sound of a video of b: a little longer
// or shorter, and surely not better. The caller compares the names.
func PoorerCopy(a, b *music.File) bool {
	off := abs(a.Duration - b.Duration)
	if off > videoSecs || off > videoShare*b.Duration {
		return false
	}
	v, sure := Compare(a, b)
	return sure && v <= 0
}

// Compare says which copy is better: above zero for a, below zero for b. The
// second value is false if a person should decide: for a lossless file that
// may come from an MP3, and for two lossy files with different codecs.
func Compare(a, b *music.File) (result int, sure bool) {
	if a.SampleMD5 != "" && a.SampleMD5 == b.SampleMD5 {
		return 0, true
	}
	if a.Damaged() != b.Damaged() {
		return boolInt(b.Damaged()) - boolInt(a.Damaged()), true
	}
	if a.Has(music.FlagLossyOrigin) != b.Has(music.FlagLossyOrigin) {
		other := a
		if a.Has(music.FlagLossyOrigin) {
			other = b
		}
		if other.Lossless() { // real lossless beats a converted MP3
			return quality(a, b), true
		}
		return 0, false
	}
	if !a.Lossless() && !b.Lossless() && a.Codec != b.Codec {
		return 0, false
	}
	return quality(a, b), true
}

// MakeGroup forms a group from files that a person put together.
func MakeGroup(files []*music.File, r *musicbrainz.Release) *Group {
	discs := map[string][]*music.File{}
	for _, f := range files {
		_, disc := albumFolder(dirOf(f.Path))
		discs[disc] = append(discs[disc], f)
	}
	if len(r.Media) < len(discs) {
		discs = map[string][]*music.File{"1": files}
	}
	g := newGroup("answer", discs, false)
	if text.Key(g.Album) == "" {
		g.Album = r.Title
	}
	return g
}

func dirOf(p string) string {
	if before, _, ok := strings.CutLast(p, "/"); ok {
		return before
	}
	return "."
}
