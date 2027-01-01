package match

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/text"
)

// Song is a song that has no album yet.
type Song struct {
	Names
	Recording string // on MusicBrainz, if that's known
	Album     string // what its own tags say
	Seconds   float64
}

// Shelf is an album in the library that a song could belong to.
type Shelf struct{ Group, Release string }

// Spot is the place of a song on an album.
type Spot struct {
	Release *musicbrainz.Release
	Fit     *Fit
}

const (
	closeSecs  = 8    // the same song on another release
	wideSecs   = 45   // the same song with the intro of a video
	wideShare  = 0.15 // of the length
	tryAlbums  = 3
	tryEdition = 3
)

// The kinds of albums, the best home first. A compilation is better than no
// album, and a single isn't one.
const (
	onOwnTags = iota // the album that the file's tags name
	onAlbum
	onEP
	onSoundtrack
	onOther
	onCompilation
	nowhere
)

// album is a release group that has a song.
type album struct {
	id, title, date string
	editions        []*musicbrainz.Release
	rank            int
}

// Home finds the album that a song belongs to: the artist's own first album
// with it rather than a compilation. It returns nil if there's none. have
// lists the albums that the library has already, so that the songs of one
// album end up in one folder.
func (m *Matcher) Home(ctx context.Context, s *Song, have []Shelf) (*Spot, error) {
	var all []*album
	if s.Recording != "" {
		rs, err := m.MB.Albums(ctx, s.Recording)
		if err != nil {
			return nil, err
		}
		for i := range rs {
			all = put(all, &rs[i], s, true)
		}
	}
	live := len(all) > 0 && !slices.ContainsFunc(all, func(a *album) bool { return a.rank != onOther })
	if live && !text.Versions(s.Title)["live"] {
		// The sound of a concert and of the record are alike. The length tells.
		r, err := m.MB.Recording(ctx, s.Recording)
		if err != nil {
			return nil, err
		}
		if r.Length > 0 && !fitsLength(s.Seconds, r.Length, false) {
			live, all = false, nil
		}
	}
	if !live && !slices.ContainsFunc(all, func(a *album) bool { return a.rank <= onAlbum }) && s.Artist != "" {
		found, err := m.Songs(ctx, s.Names)
		if err != nil {
			return nil, err
		}
		for _, fits := range []func(r *musicbrainz.Recording) bool{
			func(r *musicbrainz.Recording) bool { return fitsLength(s.Seconds, r.Length, false) },
			func(r *musicbrainz.Recording) bool {
				return fitsLength(s.Seconds, r.Length, true) && sameTake(s.Title, r.Title)
			},
			func(r *musicbrainz.Recording) bool { return r.Length == 0 && text.SameVersion(s.Title, r.Title) }, // nobody knows
		} {
			for i := range found {
				r := &found[i]
				if !fits(r) {
					continue
				}
				for k := range r.Releases {
					all = put(all, &r.Releases[k], s, false)
				}
			}
			if slices.ContainsFunc(all, func(a *album) bool { return a.rank <= onAlbum }) {
				break // or else the record may be a few seconds further away than the best-of
			}
		}
	}
	slices.SortStableFunc(all, func(a, b *album) int {
		return cmp.Or(a.rank-b.rank, strings.Compare(a.date, b.date), strings.Compare(a.id, b.id))
	})
	for _, a := range all[:min(tryAlbums, len(all))] {
		spot, err := m.onAlbum(ctx, a, s, have)
		if spot != nil || err != nil {
			return spot, err
		}
	}
	return nil, nil
}

// Songs asks MusicBrainz for the recordings of a song, by name.
func (m *Matcher) Songs(ctx context.Context, n Names) ([]musicbrainz.Recording, error) {
	title, artist := text.WithoutGuests(n.Title), text.WithoutGuests(n.Artist)
	if len([]rune(text.Key(title))) < 2 || text.Key(artist) == "" {
		return nil, nil
	}
	rs, err := m.MB.SearchRecordings(ctx, `recording:"`+musicbrainz.Escape(title)+`" AND artist:"`+musicbrainz.Escape(artist)+`" AND video:false`)
	if err != nil {
		return nil, err
	}
	if len(rs) == 0 { // a typo, or several artists in one tag
		lead := strings.TrimSpace(partners.Split(artist, 2)[0])
		if text.Key(lead) == "" {
			lead = artist
		}
		if rs, err = m.MB.SearchRecordings(ctx, "recording:("+loosely(title)+") AND artist:("+loosely(lead)+") AND video:false"); err != nil {
			return nil, err
		}
	}
	if len(rs) == musicbrainz.PageSize && !text.Versions(title)["live"] { // a classic with hundreds of concerts
		more, err := m.MB.SearchRecordings(ctx, `recording:"`+musicbrainz.Escape(title)+`" AND artist:"`+musicbrainz.Escape(artist)+`" AND video:false AND primarytype:album AND NOT secondarytype:live AND NOT secondarytype:compilation`)
		if err != nil {
			return nil, err
		}
		rs = append(rs, more...)
	}
	return slices.DeleteFunc(rs, func(r musicbrainz.Recording) bool {
		return !titled(n.Title, r.Title) || !text.SameVersion(n.Title, r.Title+" "+r.Disambiguation, "edit") || !playedBy(credited(r.ArtistCredit), n.Artist) || !withGuests(n, musicbrainz.CreditName(r.ArtistCredit)+" "+r.Title)
	}), nil
}

// loosely writes a name so that the search forgives a typo in every longer
// word. What comes back is compared once more.
func loosely(name string) string {
	words := strings.FieldsFunc(text.Repair(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '’' })
	out := make([]string, 0, len(words))
	for _, w := range words {
		w = musicbrainz.Escape(w)
		if len([]rune(w)) > shortName {
			w += "~1"
		}
		out = append(out, w)
	}
	return strings.Join(out, " AND ")
}

func credited(ac []musicbrainz.Credit) []string {
	out := make([]string, 0, len(ac))
	for _, c := range ac {
		out = append(out, c.Name)
		if c.Artist.Name != c.Name && c.Artist.Name != "" {
			out = append(out, c.Artist.Name)
		}
	}
	return out
}

// fitsLength compares seconds with milliseconds.
func fitsLength(seconds float64, ms int, wide bool) bool {
	off := abs(seconds - float64(ms)/1000)
	if wide {
		return ms > 0 && off <= min(wideSecs, max(closeSecs, wideShare*seconds))
	}
	return ms > 0 && off <= closeSecs
}

// sameTake says whether two songs can be the same recording although their
// lengths differ. A live song of another length is another concert.
func sameTake(a, b string) bool {
	return text.SameVersion(a, b) && !text.Versions(a)["live"]
}

// put adds a release to its album, if it's one where the song could be at
// home. exact means that the release has this very recording.
func put(all []*album, r *musicbrainz.Release, s *Song, exact bool) []*album {
	if r.Status != "" && r.Status != "Official" {
		return all
	}
	rank := rankOf(r, s, exact)
	if rank == nowhere || r.ReleaseGroup.ID == "" {
		return all
	}
	date := cmp.Or(r.ReleaseGroup.FirstReleaseDate, r.Date, "9")
	for _, a := range all {
		if a.id == r.ReleaseGroup.ID {
			a.date, a.rank = min(a.date, date), min(a.rank, rank)
			if !slices.ContainsFunc(a.editions, func(x *musicbrainz.Release) bool { return x.ID == r.ID }) {
				a.editions = append(a.editions, r)
			}
			return all
		}
	}
	return append(all, &album{id: r.ReleaseGroup.ID, title: r.ReleaseGroup.Title, date: date, rank: rank, editions: []*musicbrainz.Release{r}})
}

func rankOf(r *musicbrainz.Release, s *Song, exact bool) int {
	g := &r.ReleaseGroup
	is := func(kind string) bool { return slices.Contains(g.SecondaryTypes, kind) }
	// The search leaves the artist of a release out if it's the song's own.
	own := len(r.ArtistCredit) == 0 || playedBy(credited(r.ArtistCredit)[:1], s.Artist) || playedBy(credited(r.ArtistCredit), s.Artist)
	live := text.Versions(s.Title)["live"]
	switch {
	case is("Audiobook"), is("Audio drama"), is("Spokenword"), is("Interview"), is("DJ-mix"), is("Demo"):
		return nowhere
	case !own: // a sampler, or the music of a series
		return nowhere
	case g.PrimaryType != "Album" && g.PrimaryType != "EP":
		return nowhere
	case s.Album != "" && text.Similarity(g.Title, cleanAlbum(s.Album)) >= 0.9 && (!is("Live") || live || exact):
		return onOwnTags
	case is("Live"):
		if live {
			return onAlbum
		}
		if exact {
			return onOther
		}
		return nowhere
	case is("Compilation"):
		return onCompilation
	case is("Remix"):
		if text.Versions(s.Title)["remix"] {
			return onAlbum
		}
		return nowhere
	case is("Soundtrack"):
		return onSoundtrack
	case g.PrimaryType == "EP":
		return onEP
	}
	return onAlbum
}

// onAlbum finds the song on an edition of an album: on the one that the
// library has, or else on the first plain one.
func (m *Matcher) onAlbum(ctx context.Context, a *album, s *Song, have []Shelf) (*Spot, error) {
	slices.SortStableFunc(a.editions, func(x, y *musicbrainz.Release) int {
		return cmp.Or(
			boolInt(onlyOn(x, isAnalog))-boolInt(onlyOn(y, isAnalog)), boolInt(onlyOn(x, isVideo))-boolInt(onlyOn(y, isVideo)),
			boolInt(x.Disambiguation != "")-boolInt(y.Disambiguation != ""), boolInt(text.Key(x.Title) != text.Key(a.title))-boolInt(text.Key(y.Title) != text.Key(a.title)),
			strings.Compare(cmp.Or(x.Date, "9"), cmp.Or(y.Date, "9")), strings.Compare(x.ID, y.ID),
		)
	})
	var ids []string
	for _, h := range have {
		if h.Group == a.id && !slices.Contains(ids, h.Release) {
			ids = append(ids, h.Release)
		}
	}
	for _, r := range a.editions[:min(tryEdition, len(a.editions))] {
		if !slices.Contains(ids, r.ID) {
			ids = append(ids, r.ID)
		}
	}
	for _, id := range ids {
		r, err := m.MB.Release(ctx, id)
		if errors.Is(err, musicbrainz.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if fit := Locate(r, s); fit != nil {
			return &Spot{Release: r, Fit: fit}, nil
		}
	}
	return nil, nil
}

func isAnalog(format string) bool {
	return strings.Contains(format, "Vinyl") || strings.Contains(format, "Cassette")
}

func onlyOn(r *musicbrainz.Release, kind func(string) bool) bool {
	return len(r.Media) > 0 && !slices.ContainsFunc(r.Media, func(m musicbrainz.Medium) bool { return !kind(m.Format) })
}

// Locate finds a song on a release, by its recording or else by title and
// length.
func Locate(r *musicbrainz.Release, s *Song) *Fit {
	var best *Fit
	for i := range r.Media {
		med := &r.Media[i]
		if isVideo(med.Format) {
			continue
		}
		for k := range med.Tracks {
			t := &med.Tracks[k]
			same := s.Recording != "" && t.Recording.ID == s.Recording
			if !same && (!titled(s.Title, t.Title) || !text.SameVersion(s.Title, t.Title+" "+t.Recording.Disambiguation, "edit") || t.Length > 0 && !fitsLength(s.Seconds, t.Length, true) || !fitsLength(s.Seconds, t.Length, false) && !sameTake(s.Title, t.Title)) {
				continue
			}
			fit := &Fit{Track: t, Medium: med.Position, Titles: text.Similarity(s.Title, t.Title), Seconds: noLength, Acoustic: same, Version: true, OK: true}
			if t.Length > 0 {
				fit.Seconds = abs(s.Seconds - float64(t.Length)/1000)
			}
			if same {
				return fit
			}
			if best == nil || fit.Seconds < best.Seconds {
				best = fit
			}
		}
	}
	return best
}
