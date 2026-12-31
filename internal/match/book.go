package match

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/text"
)

var (
	bookGenre = regexp.MustCompile(`(?i)^(general books|books?( (&|and) spoken.*)?|audio ?books?|audio (theat(re|er)|drama)|speech|h(ö|oe)rb(uch|ücher|uecher).*|h(ö|oe)rspiele?.*|kinderh(ö|oe)rspiele?.*|(101|183|184)|\((101|183|184)\))$`)
	bookWords = regexp.MustCompile(`(?i)(^|[^\pL])(h(ö|oe)rb(uch|ücher|uecher)|h(ö|oe)rspiele?|audio ?books?|(un)?gek(ü|ue)rzte lesung|gelesen von|narrated by|unabridged)([^\pL]|$)`)
	noGenre   = regexp.MustCompile(`(?i)^(other|unknown|misc.*|default|none|genre|\W*|12|\(12\))$`)
	bookTypes = []string{"Audiobook", "Audio drama"}
)

const (
	bookFile    = ".m4b"
	bookSeconds = 5 * 60 // a label on something shorter is a skit
)

// Labeled says by which label a group is an audiobook, or nothing. The labels
// have to agree: one track called "speech" doesn't make an album a book. The
// drop's name counts as well.
func Labeled(g *Group, drop string) string {
	files := g.Files()
	seconds, books, named, other, genre := 0.0, 0, 0, 0, ""
	word, all := "", true // whether every file has such a word in its folder or album
	for _, f := range files {
		seconds += f.Duration
		if strings.EqualFold(path.Ext(f.Path), bookFile) {
			books++
		}
		switch t := strings.TrimSpace(norm.NFC.String(f.Tags.Genre)); {
		case bookGenre.MatchString(t):
			named++
			genre = t
		case !noGenre.MatchString(t):
			other++
		}
		w := bookWord(path.Dir(f.Path), f.Tags.Album)
		word, all = w, all && w != ""
	}
	if !all {
		word = ""
	}
	if word == "" {
		word = bookWord(drop, g.Album, g.Artist)
	}
	switch {
	case len(files) == 0 || seconds < bookSeconds:
		return ""
	case books == len(files):
		return "The files are audiobooks (.m4b)"
	case other > 0:
		return ""
	case named*2 >= len(files):
		return "The genre in the files says audiobook: " + genre
	case word != "":
		return "The names say audiobook: “" + word + "”"
	}
	return ""
}

func bookWord(names ...string) string {
	for _, n := range names {
		if m := bookWords.FindStringSubmatch(norm.NFC.String(n)); m != nil {
			return m[2]
		}
	}
	return ""
}

// IsBook says whether MusicBrainz lists a release as something to listen to
// rather than music.
func IsBook(r *musicbrainz.Release) bool {
	return r != nil && slices.ContainsFunc(r.ReleaseGroup.SecondaryTypes, func(t string) bool { return slices.Contains(bookTypes, t) })
}

// noName is what the browser calls a drop of files that share no folder.
var (
	noName      = regexp.MustCompile(`^Pile of \d+ files$`)
	trackNumber = regexp.MustCompile(`^\s*[\[(]?\d{1,3}(?:[\])]\s*|\s*[-._)]\s*|\s+)(\D.*)$`)
	partNumber  = regexp.MustCompile(`(?i)^(.*\pL.*?)[\s\-_,.([]+(?:part|teil|kapitel|chapter|cd|disc|disk|track)[\s._-]*\d{1,3}(?:\s*(?:of|von|/)\s*\d{1,3})?[\])]*\s*$`)
)

// Nameless says whether a drop has no name of its own, only a placeholder.
func Nameless(drop string) bool { return noName.MatchString(drop) }

// FileTitle is what the name of a file says about its book: the name without
// "Part 2".
func FileTitle(f *music.File) string {
	name := strings.TrimSpace(strings.TrimSuffix(path.Base(f.Path), path.Ext(f.Path)))
	if m := partNumber.FindStringSubmatch(name); m != nil {
		return strings.TrimSpace(m[1])
	}
	return name
}

// Piles groups single files by their folder, for the question whether they're
// one audiobook. As music, they'd be single songs. Without any folder, only
// numbers or the same title hold files together: two books dropped at once
// are two books.
func Piles(files []*music.File, drop string) []*Group {
	var out []*Group
	at := map[string]*Group{}
	for _, f := range files {
		dir := path.Dir(f.Path)
		key := dir
		if title := FileTitle(f); dir == "." && Nameless(drop) && !trackNumber.MatchString(title) {
			key = "./" + text.Key(title)
		}
		if at[key] == nil {
			at[key] = &Group{Key: key, Loose: true}
			out = append(out, at[key])
		}
		at[key].Units = append(at[key].Units, []*music.File{f})
	}
	return out
}

// IsDisc says whether a folder is one disc of something, such as "CD 2".
func IsDisc(folder string) bool { return discFolder.MatchString(folder) }
