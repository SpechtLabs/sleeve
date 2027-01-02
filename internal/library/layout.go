// Package library decides where a finished file lives and what its tags say,
// and moves files there safely.
package library

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/tags"
	"github.com/spechtlabs/sleeve/internal/text"
)

const (
	maxNameSize = 200 // bytes; file systems allow 255
)

var (
	colonBeforeBracket = regexp.MustCompile(`:(\s*(?:[(\[]|$))`)
	slashes            = regexp.MustCompile(`\s*/[/\s]*`)
	spaces             = regexp.MustCompile(`\s+`)
	forbidden          = regexp.MustCompile(`[\\:*<>|\x00-\x1f]`)
	strayUnderscore    = regexp.MustCompile(`^_ | _( \(\d{4}\))?$`)
	guest              = regexp.MustCompile(`(?i)\s+(?:feat\.?|ft\.?|featuring)\s+`)
)

// Text writes a name the way the library does: composed accents, plain
// hyphens, single spaces.
func Text(s string) string {
	return strings.TrimSpace(spaces.ReplaceAllString(strings.ReplaceAll(norm.NFC.String(s), "\u2010", "-"), " "))
}

// Name turns a title into a file name that macOS, Linux, Windows and SMB
// accept.
func Name(s string) string {
	s = colonBeforeBracket.ReplaceAllString(norm.NFC.String(s), "$1")
	s = strings.NewReplacer(": ", " - ", `"`, "'", "?", "").Replace(s)
	s = spaces.ReplaceAllString(slashes.ReplaceAllString(s, "-"), " ")
	s = forbidden.ReplaceAllString(s, "_")
	s = strayUnderscore.ReplaceAllString(s, "$1")
	s = strings.TrimLeft(strings.TrimRight(strings.TrimSpace(s), ". "), ".")
	for len(s) > maxNameSize {
		r := []rune(s)
		s = string(r[:len(r)-1])
	}
	if s = strings.TrimSpace(s); s == "" {
		return "_"
	}
	return s
}

// Folder is the album's folder below the library.
func Folder(t *tags.Set) string {
	if t.Single() {
		return path.Join(Name(t.AlbumArtist), tags.Singles)
	}
	if t.Year == "" {
		return path.Join(Name(t.AlbumArtist), Name(t.Album))
	}
	return path.Join(Name(t.AlbumArtist), Name(fmt.Sprintf("%s (%s)", t.Album, t.Year)))
}

// Path is the place of a file below the library. ext includes the dot.
func Path(t *tags.Set, ext string) string {
	name := Name(t.Title)
	if t.Track > 0 {
		name = fmt.Sprintf("%02d - %s", t.Track, name)
		if t.DiscTotal > 1 {
			name = fmt.Sprintf("%d-%s", t.Disc, name)
		}
	}
	return path.Join(Folder(t), name+strings.ToLower(ext))
}

// AlbumTags are the tags for a file on a release.
func AlbumTags(r *musicbrainz.Release, fit *match.Fit, edition string) *tags.Set {
	albumArtist, ids := match.Artists(r.ArtistCredit)
	x, total := fit.Track, 0
	for i := range r.Media {
		if r.Media[i].Position == fit.Medium {
			total = r.Media[i].TrackCount
		}
	}
	first := r.ReleaseGroup.FirstReleaseDate
	if first == "" {
		first = r.Date
	}
	album := r.Title
	if edition != "" {
		album += " [" + edition + "]"
	}
	credit := x.ArtistCredit
	if len(credit) == 0 {
		credit = r.ArtistCredit
	}
	s := &tags.Set{
		Title: Text(x.Title), AlbumArtist: Text(albumArtist), Album: Text(album),
		Track: x.Position, TrackTotal: total, Disc: fit.Medium, DiscTotal: len(r.Media),
		Year: first[:min(4, len(first))], OriginalDate: first, ReleaseDate: r.Date,
		Recording: x.Recording.ID, ReleaseTrack: x.ID, Release: r.ID, ReleaseGroup: r.ReleaseGroup.ID, AlbumArtistIDs: ids,
	}
	Credit(s, credit)
	CreditAlbum(s, r.ArtistCredit[:len(ids)])
	return s
}

// Credit says who made a song: everybody on their own, and together as it's
// printed. Producers in the credit get a tag of their own.
func Credit(s *tags.Set, credit []musicbrainz.Credit) {
	s.ArtistIDs, s.Artists, s.Producers = nil, nil, nil
	n := len(credit)
	if i := slices.IndexFunc(credit, func(c musicbrainz.Credit) bool { return producedBy.MatchString(c.JoinPhrase) }); i >= 0 {
		n = i + 1
	}
	shown := slices.Clone(credit[:n])
	if n < len(credit) {
		shown[n-1].JoinPhrase = ""
		s.Producers = names(credit[n:])
	}
	s.Artist = Text(musicbrainz.CreditName(shown))
	for _, c := range shown {
		s.ArtistIDs = append(s.ArtistIDs, c.Artist.ID)
	}
	if n > 1 {
		s.Artists = names(shown)
	}
}

// CreditAlbum names the artists of an album on their own if there are several.
func CreditAlbum(s *tags.Set, credit []musicbrainz.Credit) {
	if s.AlbumArtists = nil; len(credit) > 1 {
		s.AlbumArtists = names(credit)
	}
}

var (
	producedBy = regexp.MustCompile(`(?i)\bprod(\.|uce[dr]|uziert|\b)`)
	latin      = regexp.MustCompile(`\p{Latin}`)
)

// names returns the main name of every artist, so that an artist has one name
// on all songs. The credit wins if it only spells the same name another way,
// such as Jay-Z for JAŸ-Z, or if the main name can't be read here.
func names(credit []musicbrainz.Credit) []string {
	out := make([]string, 0, len(credit))
	for _, c := range credit {
		name := c.Artist.Name
		if name == "" || text.Key(name) == text.Key(c.Name) || !latin.MatchString(name) && latin.MatchString(c.Name) {
			name = c.Name
		}
		out = append(out, Text(name))
	}
	return out
}

// SingleTags are the tags for a recording that has no album here. ownYear is
// the year in the file's own tags.
func SingleTags(r *musicbrainz.Recording, ownYear string) *tags.Set {
	s := &tags.Set{Title: Text(r.Title), Album: tags.Singles, Recording: r.ID}
	if len(r.ArtistCredit) > 0 {
		s.AlbumArtist, s.AlbumArtistIDs = Text(r.ArtistCredit[0].Name), []string{r.ArtistCredit[0].Artist.ID}
	}
	Credit(s, r.ArtistCredit)
	s.Year = r.FirstReleaseDate[:min(4, len(r.FirstReleaseDate))]
	if s.Year == "" || ownYear != "" && ownYear < s.Year {
		s.Year = ownYear
	}
	return s
}

// MainArtist cuts the guests off a track artist.
func MainArtist(artist string) string { return guest.Split(artist, 2)[0] }

// SameName reports whether two names would share a folder on a file system
// that ignores case.
func SameName(a, b string) bool { return strings.EqualFold(norm.NFC.String(a), norm.NFC.String(b)) }

// Spelling picks one spelling per artist, so "blink-182" and "Blink 182" end
// up in the same folder.
type Spelling map[string]string

// Use returns the known spelling of an artist, or remembers this one.
func (s Spelling) Use(name string) string {
	k := text.Key(name)
	if k == "" {
		return name
	}
	if known, ok := s[k]; ok {
		return known
	}
	s[k] = name
	return name
}
