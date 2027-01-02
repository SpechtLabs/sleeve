package match

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/text"
)

// Names is who plays what.
type Names struct {
	Artist string `json:"artist"`
	Title  string `json:"title"`
}

const (
	sameArtist = 0.85 // room for a typo, but not for another band
	sameTitle  = 0.85
	shortName  = 4 // letters; anything shorter has to be equal
)

var (
	// What video sites and uploaders put around a title.
	noiseBrackets = regexp.MustCompile(`(?i)\s*[(\[{]\s*(official|offiziell\w*|lyrics?|audio|music|musik|video|hd|hq|4k|with lyrics|prod\b|free)[^()\[\]{}]*[)\]}]`)
	videoBrackets = regexp.MustCompile(`(?i)\s*[(\[{][^()\[\]{}]*(music ?video|musikvideo|lyrics? video)[^()\[\]{}]*[)\]}]`)
	videoWords    = regexp.MustCompile(`(?i)\s*(official |offizielles )?(music ?video|musikvideo|lyrics? video)`)
	noiseTail     = regexp.MustCompile(`(?i)[\s+_|~-]+(with lyrics|lyrics?( video)?|official( \w+)? (video|audio)|music ?video|musikvideo|hq|hd|free download)\b.*$`)
	ripTail       = regexp.MustCompile(`(?i)_opus-best$`)
	trackLead     = regexp.MustCompile(`^\d{1,3}\s*[-._]\s*`)
	ornaments     = regexp.MustCompile(`[♪♫♬★☆]+`)
	looseEnds     = regexp.MustCompile(`^[\s\-–—_|:+]+|[\s\-–—_|:+]+$`)
	quoted        = regexp.MustCompile(`^(.{2,}?)\s+['"„“‘](.{2,}?)['"“”’]\s*$`)
	byArtist      = regexp.MustCompile(`(?i)^(.{2,}?)\s+(?:by|von)\s+(.{2,})$`)
	wideDash      = regexp.MustCompile(`\s+[-–—]\s*|\s*[-–—]\s+|\s{3,}|:\s+`)
	narrowDash    = regexp.MustCompile(`[-–—]`)
	anyCover      = regexp.MustCompile(`(?i)\bcover(ed|s)?\b|\bplay-?through\b|\bin the style of\b|\bkaraoke\b|\btribute\b|\bnightcore\b`)
)

// Clean takes off a name what an uploader added to it.
func Clean(s string) string {
	s = ornaments.ReplaceAllString(text.Repair(s), " ")
	s = ripTail.ReplaceAllString(s, "")
	s = noiseBrackets.ReplaceAllString(s, "")
	s = videoBrackets.ReplaceAllStringFunc(s, func(note string) string {
		if len(text.Versions(note)) == 0 {
			return ""
		}
		return videoWords.ReplaceAllString(note, "") // "(Live Music Video)" is still live
	})
	// A cut inside brackets would leave half a note behind.
	if cut := noiseTail.ReplaceAllString(s, ""); text.Key(cut) != "" && strings.Count(cut, "(") == strings.Count(cut, ")") {
		s = cut
	}
	return strings.Join(strings.Fields(looseEnds.ReplaceAllString(s, "")), " ")
}

// Said is what the tags and the name of a file say about it.
type Said struct {
	// Names is the best way to understand them.
	Names
	// Others are more ways, if nothing says which part is the artist.
	Others []Names
	// Sure means that the tags name both, or that the artist's tag says how to
	// read the rest. Otherwise somebody else has to confirm the names.
	Sure bool
	// Cover means that it's a cover, where the famous name isn't the performer.
	Cover bool
}

// Read finds artist and title in the tags and in the file name.
func Read(f *music.File) Said {
	name := Clean(trackLead.ReplaceAllString(stem(f.Path), ""))
	artist, title := Clean(f.Tags.Artist), Clean(f.Tags.Title)
	if f.Tags.Delivered && text.Key(f.Tags.Artist) != "" && text.Key(f.Tags.Title) != "" { // nobody else touched these
		return Said{Names: Names{strings.TrimSpace(f.Tags.Artist), strings.TrimSpace(f.Tags.Title)}, Sure: true}
	}
	out := Said{Cover: anyCover.MatchString(stem(f.Path)) || anyCover.MatchString(f.Tags.Title)}
	if nameless.MatchString(artist) {
		artist = ""
	}
	if nameless.MatchString(title) {
		title = ""
	}
	if artist != "" {
		for _, s := range []string{title, name} {
			if rest := without(artist, s); rest != "" {
				out.Names, out.Sure = Names{artist, rest}, true
				return out
			}
		}
		switch {
		case title != "":
			out.Names, out.Sure = Names{artist, title}, true
		case !nameless.MatchString(name):
			out.Names = Names{artist, name}
		}
		return out
	}
	for _, s := range []string{tabbed(f.Tags.Title, title), name} {
		out.Others = append(out.Others, pairs(s)...)
	}
	switch {
	case len(out.Others) > 0:
		out.Names, out.Others = out.Others[0], out.Others[1:]
	case title != "":
		out.Title = title
	case !nameless.MatchString(name):
		out.Title = name
	}
	return out
}

// tabbed keeps a wide gap that Clean would close: some programs write
// "Artist   Title".
func tabbed(raw, clean string) string {
	if at := strings.Index(raw, "   "); at > 0 {
		return Clean(raw[:at]) + " - " + Clean(raw[at:])
	}
	return clean
}

// without returns the other part of "Artist - Title" or "Title - Artist".
func without(artist, s string) string {
	for _, p := range pairs(s) {
		if alike(p.Artist, artist, sameArtist) {
			return p.Title
		}
	}
	return ""
}

// pairs splits a name in every way that makes sense, the likeliest first.
func pairs(s string) []Names {
	var out []Names
	add := func(artist, title string) {
		if artist, title = Clean(trackLead.ReplaceAllString(artist, "")), Clean(trackLead.ReplaceAllString(Clean(title), "")); text.Key(artist) != "" && text.Key(title) != "" {
			out = append(out, Names{artist, title})
		}
	}
	dashes := wideDash.FindAllStringIndex(s, 3)
	if dashes == nil {
		dashes = narrowDash.FindAllStringIndex(s, 2)
	}
	for _, at := range dashes {
		add(s[:at[0]], s[at[1]:])
		add(s[at[1]:], s[:at[0]])
	}
	if m := quoted.FindStringSubmatch(s); m != nil {
		add(m[1], m[2])
	}
	if m := byArtist.FindStringSubmatch(s); m != nil {
		add(m[2], m[1])
	}
	return out
}

var article = regexp.MustCompile(`(?i)^the\s+`)

// alike compares two names and forgives a typo, unless they're very short.
func alike(a, b string, least float64) bool {
	for _, x := range spellings(a) {
		for _, y := range spellings(b) {
			x, y := article.ReplaceAllString(x, ""), article.ReplaceAllString(y, "") // many people leave it out
			k, l := text.Key(x), text.Key(y)
			if k == l && k != "" || min(len([]rune(k)), len([]rune(l))) > shortName && text.Similarity(x, y) >= least {
				return true
			}
		}
	}
	return false
}

// titled says whether two titles name the same song in the same version.
func titled(a, b string) bool {
	return alike(a, b, sameTitle) && text.SameVersion(a, b, "edit")
}

// withGuests says whether a song has the guests that the file names. With a
// guest, it's usually another recording.
func withGuests(n Names, credit string) bool {
	credit = text.Key(credit)
	for _, s := range []string{n.Artist, n.Title} {
		named, there := false, false
		for _, w := range strings.FieldsFunc(strings.TrimPrefix(s, text.WithoutGuests(s)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			if w = text.Key(w); len([]rune(w)) <= shortName || w == "feat" || w == "featuring" {
				continue
			}
			named = true
			there = there || strings.Contains(credit, w)
		}
		if named && !there {
			return false
		}
	}
	return true
}

// playedBy says whether one of the artists is the one that the file names, or
// one of several.
func playedBy(artists []string, artist string) bool {
	lead := strings.TrimSpace(partners.Split(text.WithoutGuests(artist), 2)[0])
	for _, a := range artists {
		if alike(a, artist, sameArtist) || lead != "" && alike(a, lead, sameArtist) {
			return true
		}
	}
	return alike(strings.Join(artists, " "), artist, sameArtist)
}

var partners = regexp.MustCompile(`(?i)\s*(?:,|&|\+|/|\bund\b|\band\b|\bvs\.?\s|\bx\b)\s*`)
