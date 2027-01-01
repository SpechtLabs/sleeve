package match

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/spechtlabs/sleeve/internal/itunes"
	"github.com/spechtlabs/sleeve/internal/text"
)

// Catalog is a second opinion next to MusicBrainz.
type Catalog interface {
	Songs(ctx context.Context, artist, title string) ([]itunes.Song, error)
	Released(ctx context.Context, album int64) (string, error)
}

// fewTracks is less than an album has.
const fewTracks = 6

var (
	// "(Deluxe Edition)" or "[2022 Remaster]": the same album to most people.
	storeExtras = regexp.MustCompile(`(?i)\s*[(\[][^()\[\]]*\b(edition|version|remaster(ed)?|deluxe|bonus|expanded|anniversary|explicit)\b[^()\[\]]*[)\]]`)
	storeSingle = regexp.MustCompile(`(?i)\s-\s(single|ep)$`)
	collection  = regexp.MustCompile(`(?i)\b(best of|greatest|hits|collection|anthology|essentials?|singles|playlist|karaoke|tribute|platinum|gold|box|box ?set|complete|original album series)\b`)
)

// listed asks the catalog for a song and returns what fits by artist, title,
// version and length, the best album first.
func (m *Matcher) listed(ctx context.Context, n Names, seconds float64) ([]itunes.Song, error) {
	if m.Store == nil || n.Artist == "" || n.Title == "" {
		return nil, nil
	}
	all, err := m.Store.Songs(ctx, text.WithoutGuests(n.Artist), text.WithoutGuests(n.Title))
	if err != nil {
		return nil, err
	}
	var out []itunes.Song
	for _, wide := range []bool{false, true} {
		for i := range all {
			if s := all[i]; titled(n.Title, s.Title) && playedBy([]string{s.Artist}, n.Artist) && withGuests(n, s.Artist+" "+s.Title) && s.Length > 0 && fitsLength(seconds, s.Length, wide) && (!wide || sameTake(n.Title, s.Title)) {
				out = append(out, s)
			}
		}
		if len(out) > 0 {
			break
		}
	}
	slices.SortStableFunc(out, func(a, b itunes.Song) int {
		return cmp.Or(storeRank(&a)-storeRank(&b), strings.Compare(a.Released, b.Released), a.Tracks-b.Tracks, strings.Compare(a.Album, b.Album))
	})
	return out, nil
}

// storeRank puts the artist's own albums first. The store doesn't say what's a
// compilation, except by name.
func storeRank(s *itunes.Song) int {
	switch {
	case s.AlbumArtist != "" && !playedBy([]string{s.AlbumArtist}, s.Artist):
		return nowhere
	case s.Tracks < fewTracks && text.Key(StoreAlbum(s.Album)) == text.Key(s.Title):
		return nowhere // a single, even if the store doesn't call it that
	case s.Tracks == 0 || strings.HasSuffix(strings.ToLower(s.Album), " - single"), s.Tracks < 3:
		return nowhere
	case collection.MatchString(s.Album) || text.Versions(s.Album)["live"] && !text.Versions(s.Title)["live"]:
		return onCompilation
	case storeSingle.MatchString(s.Album):
		return onEP
	}
	return onAlbum
}

// StoreAlbum is the name of an album without what a store adds to it.
func StoreAlbum(name string) string {
	return strings.TrimSpace(storeExtras.ReplaceAllString(storeSingle.ReplaceAllString(name, ""), ""))
}

// Listed finds the album of a song in the catalog. Only the artist's own
// albums count, because nothing else there can be told from a sampler.
func (m *Matcher) Listed(ctx context.Context, s *Song) (*itunes.Song, error) {
	all, err := m.listed(ctx, s.Names, s.Seconds)
	if err != nil || len(all) == 0 || storeRank(&all[0]) > onEP {
		return nil, err
	}
	l := &all[0]
	l.Released, err = m.Store.Released(ctx, l.AlbumID)
	return l, err
}
