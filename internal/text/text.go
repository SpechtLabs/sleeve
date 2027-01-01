// Package text compares names the way people write them: with different
// dashes, accents, brackets and guest credits.
package text

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var (
	brackets = regexp.MustCompile(`[(\[].*?[)\]]`)
	guests   = regexp.MustCompile(`(?i)\s*[(\[]?\b(feat|ft)\b\.?.*`)
	plain    = regexp.MustCompile(`original mix|album version`)

	// "(Somebody's Remix)" or " - Somebody's Remix" at the end of a title.
	mixName   = regexp.MustCompile(`(?i)(?:[(\[]|\s[-–]\s)([^()\[\]]*?)\s*\b(?:remix|rmx|mix|version|edit|dub)\b`)
	mixFiller = regexp.MustCompile(`(?i)\b(?:the|album|original|lp|studio|single|radio|main)\b`)

	versionWords = map[string]*regexp.Regexp{
		"live":         regexp.MustCompile(`\blive\b|unplugged|sessions?\b`),
		"remix":        regexp.MustCompile(`remix|\brefix|\brework|\brmx\b|\bmix\b|mashup|\bdub\b|bootleg|\bvip\b`),
		"demo":         regexp.MustCompile(`\bdemo`),
		"acoustic":     regexp.MustCompile(`acoustic|akustik`),
		"instrumental": regexp.MustCompile(`instrumental`),
		"edit":         regexp.MustCompile(`\bedit\b`),
		"cover":        regexp.MustCompile(`\bcover\b`),
	}
)

// Key reduces a name to its lower-case letters and digits, without accents.
func Key(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(strings.ToLower(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Core is Key without anything in brackets. If nothing else is left, the
// brackets count.
func Core(s string) string {
	if k := Key(brackets.ReplaceAllString(s, "")); k != "" {
		return k
	}
	return Key(s)
}

// WithoutGuests cuts "feat. somebody" off a title or an artist.
func WithoutGuests(s string) string {
	if out := strings.TrimSpace(guests.ReplaceAllString(s, "")); out != "" {
		return out
	}
	return s
}

// Similarity says how alike two names are, from 0 to 1. Two names without a
// single letter or digit aren't alike unless they're equal.
func Similarity(a, b string) float64 {
	a, b = WithoutGuests(a), WithoutGuests(b)
	if Key(a) == "" || Key(b) == "" {
		if strings.TrimSpace(a) == strings.TrimSpace(b) && strings.TrimSpace(a) != "" {
			return 1
		}
		return 0
	}
	return max(ratio([]rune(Core(a)), []rune(Core(b))), ratio([]rune(Key(a)), []rune(Key(b))))
}

// ratio is the share of characters in matching blocks (Ratcliff/Obershelp).
func ratio(a, b []rune) float64 {
	if len(a)+len(b) == 0 {
		return 1
	}
	return 2 * float64(matching(a, b)) / float64(len(a)+len(b))
}

func matching(a, b []rune) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	bestA, bestB, best := 0, 0, 0
	prev := make([]int, len(b)+1)
	for i := range a {
		row := make([]int, len(b)+1)
		for j := range b {
			if a[i] != b[j] {
				continue
			}
			row[j+1] = prev[j] + 1
			if row[j+1] > best {
				best = row[j+1]
				bestA, bestB = i+1-best, j+1-best
			}
		}
		prev = row
	}
	if best == 0 {
		return 0
	}
	return best + matching(a[:bestA], b[:bestB]) + matching(a[bestA+best:], b[bestB+best:])
}

// Versions lists what kind of version a title names: live, remix, demo,
// acoustic and so on. An ordinary studio title gives an empty set.
func Versions(s string) map[string]bool {
	s = plain.ReplaceAllString(strings.ToLower(s), "")
	out := map[string]bool{}
	for name, re := range versionWords {
		if re.MatchString(s) {
			out[name] = true
		}
	}
	return out
}

// SameVersion reports whether two titles name the same kinds of version.
// Kinds listed in ignore don't count.
func SameVersion(a, b string, ignore ...string) bool {
	x, y := Versions(a), Versions(b)
	for _, i := range ignore {
		delete(x, i)
		delete(y, i)
	}
	if len(x) != len(y) {
		return false
	}
	for k := range x {
		if !y[k] {
			return false
		}
	}
	return true
}

const sameMixName = 0.85 // room for a typo, but not for "Extended"

// SameMix reports whether two titles name the same mix. Similarity ignores
// brackets, and to SameVersion one remix is like any other, but a single often
// has the same song in five mixes.
func SameMix(a, b string) bool {
	x, y := mix(a), mix(b)
	return x == y || x != "" && y != "" && ratio([]rune(x), []rune(y)) >= sameMixName
}

func mix(s string) string {
	m := mixName.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return Key(mixFiller.ReplaceAllString(m[1], ""))
}

// Repair undoes a common accident: UTF-8 that a program read as Latin-1, so
// that "ä" became "Ã¤".
func Repair(s string) string {
	raw := make([]byte, 0, len(s))
	for _, r := range norm.NFC.String(s) {
		if r > 0xff {
			return s
		}
		raw = append(raw, byte(r&0xff))
	}
	if out := string(raw); out != s && utf8.Valid(raw) {
		return out
	}
	return s
}
