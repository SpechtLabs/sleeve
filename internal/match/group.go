package match

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/text"
)

// VariousArtists is the album artist of a sampler.
const VariousArtists = "Various Artists"

const (
	sameSound      = 0.9 // fingerprints of two copies of one recording
	sameLengthSecs = 3
	manyAlbums     = 3
)

var (
	discFolder   = regexp.MustCompile(`(?i)^(cd|disc|disk)[ _-]*(\d+)\b.*$|^bonus dis[ck]$`)
	formatFolder = regexp.MustCompile(`(?i)^(flac|mp3|opus|lossless|m4a|aac)$`)
	copyMark     = regexp.MustCompile(`\(\d\)\.|-1\.`)
	leadNumber   = regexp.MustCompile(`^\D{0,2}(\d+)`)
	trackPrefix  = regexp.MustCompile(`^[\W\d_]+`)
	folderYear   = regexp.MustCompile(`^\(?(19|20)\d\d\)?\s*[-._]?\s*|\s*[(\[](19|20)\d\d[)\]].*$`)
	albumExtras  = regexp.MustCompile(`(?i)[(\[](cd ?\d|disc \w+|.*edition.*|.*bonus.*|limited.*|.*version.*|unmixed|mixed)[)\]]|\s*-\s*(maxi-)?single$|\bcd ?\d$|\bEP$`)
	anyBrackets  = regexp.MustCompile(`[(\[].*`)
)

// Group is a set of files that seem to belong to one album.
type Group struct {
	// Copies maps the path of a second copy to the file kept instead.
	Copies map[string]string
	Key    string
	Album  string
	Artist string
	Year   string
	// Units are the discs, each in track order.
	Units [][]*music.File
	// Loose groups come from album tags, not from a folder.
	Loose bool
}

// Files returns the files of all discs.
func (g *Group) Files() []*music.File { return slices.Concat(g.Units...) }

// title is the title tag, or else the file name without its number.
func title(f *music.File) string {
	if f.Tags.Title != "" {
		return f.Tags.Title
	}
	return trackPrefix.ReplaceAllString(stem(f.Path), "")
}

func stem(p string) string {
	b := path.Base(p)
	return strings.TrimSuffix(b, path.Ext(b))
}

func trackNo(f *music.File) int {
	if f.Tags.Track > 0 {
		return f.Tags.Track
	}
	if m := leadNumber.FindStringSubmatch(path.Base(f.Path)); m != nil {
		n, err := strconv.Atoi(m[1])
		if err == nil && n < 1000 {
			return n
		}
	}
	return 0
}

// Groups sorts files into albums: by folder if a folder holds one album, by
// album tag otherwise. Files without either come back as singles.
func Groups(files []*music.File) (groups []*Group, singles []*music.File) {
	dirs := map[string][]*music.File{}
	for _, f := range files {
		dirs[path.Dir(f.Path)] = append(dirs[path.Dir(f.Path)], f)
	}
	units, loose := map[string]map[string][]*music.File{}, map[string]map[string][]*music.File{}
	put := func(m map[string]map[string][]*music.File, key, disc string, f *music.File) {
		if m[key] == nil {
			m[key] = map[string][]*music.File{}
		}
		m[key][disc] = append(m[key][disc], f)
	}
	for dir, fs := range dirs {
		key, disc := albumFolder(dir)
		if mixed(dir, fs) {
			for _, f := range fs {
				if a := text.Key(f.Tags.Album); a != "" {
					put(loose, a, "1", f)
				} else {
					singles = append(singles, f)
				}
			}
			continue
		}
		for _, f := range fs {
			put(units, key, disc, f)
		}
	}
	for key, discs := range units {
		groups = append(groups, newGroup(key, discs, false))
	}
	for key, discs := range loose {
		groups = append(groups, newGroup(key, discs, true))
	}
	slices.SortFunc(groups, func(a, b *Group) int { return strings.Compare(a.Key, b.Key) })
	slices.SortFunc(singles, byPath)
	return groups, singles
}

func byPath(a, b *music.File) int { return strings.Compare(a.Path, b.Path) }

func albumFolder(dir string) (key, disc string) {
	base := path.Base(dir)
	if formatFolder.MatchString(base) && path.Dir(dir) != "." {
		return path.Dir(dir), "1"
	}
	if discFolder.MatchString(base) && path.Dir(dir) != "." {
		return path.Dir(dir), base
	}
	return dir, "1"
}

// mixed says whether a folder is just a pile: the top of the drop, or a folder
// whose files name many albums or none.
func mixed(dir string, fs []*music.File) bool {
	if dir == "." {
		return !oneAlbum(fs)
	}
	albums, untagged := map[string]int{}, 0
	most := 0
	for _, f := range fs {
		k := text.Key(cleanAlbum(f.Tags.Album))
		if k == "" {
			untagged++
			continue
		}
		albums[k]++
		most = max(most, albums[k])
	}
	if untagged == len(fs) {
		numbered := 0
		for _, f := range fs {
			if trackNo(f) > 0 {
				numbered++
			}
		}
		return numbered*2 < len(fs)
	}
	return len(albums) >= manyAlbums && most*2 < len(fs)
}

// oneAlbum recognizes the files of one album dropped without their folder.
func oneAlbum(fs []*music.File) bool {
	if len(fs) < manyAlbums {
		return false
	}
	first := text.Key(cleanAlbum(fs[0].Tags.Album))
	for _, f := range fs {
		if text.Key(cleanAlbum(f.Tags.Album)) != first {
			return false
		}
	}
	return first != ""
}

func newGroup(key string, discs map[string][]*music.File, loose bool) *Group {
	g := &Group{Key: key, Loose: loose, Copies: map[string]string{}}
	names := make([]string, 0, len(discs))
	for name := range discs {
		names = append(names, name)
	}
	slices.Sort(names)
	albums, artists, years := map[string]int{}, map[string]int{}, map[string]int{}
	n := 0
	for _, name := range names {
		fs := discs[name]
		if loose {
			fs = g.withoutCopies(fs)
		}
		slices.SortFunc(fs, func(a, b *music.File) int {
			if d := trackNo(a) - trackNo(b); d != 0 {
				return d
			}
			return byPath(a, b)
		})
		for _, f := range fs {
			n++
			albums[f.Tags.Album]++
			years[f.Tags.Year()]++
			if f.Tags.AlbumArtist != "" {
				artists[f.Tags.AlbumArtist]++
			} else {
				artists[f.Tags.Artist]++
			}
		}
		g.Units = append(g.Units, fs)
	}
	var share int
	g.Album, _ = common(albums)
	g.Year, _ = common(years)
	if g.Artist, share = common(artists); share*2 <= n {
		g.Artist = VariousArtists
	}
	if g.Album == "" && !loose {
		g.Album, g.Artist = fromFolder(key, g.Artist)
	}
	return g
}

// fromFolder reads "Artist - 1999 - Album (Year) [FLAC]" and its relatives.
func fromFolder(dir, artist string) (album, by string) {
	name := folderYear.ReplaceAllString(path.Base(dir), "")
	name = strings.TrimSpace(anyBrackets.ReplaceAllString(name, ""))
	parts := strings.Split(name, " - ")
	album = strings.TrimSpace(parts[len(parts)-1])
	if artist != "" && artist != VariousArtists {
		return album, artist
	}
	if len(parts) > 1 {
		return album, strings.TrimSpace(parts[0])
	}
	if up := path.Dir(dir); up != "." {
		return album, strings.TrimSpace(anyBrackets.ReplaceAllString(strings.Split(path.Base(up), " - ")[0], ""))
	}
	return album, VariousArtists
}

// common returns the most frequent name and how often it occurs.
func common(m map[string]int) (string, int) {
	best, n := "", 0
	for k, c := range m {
		if c > n || c == n && k < best {
			best, n = k, c
		}
	}
	return best, n
}

// withoutCopies keeps the best file of every recording.
func (g *Group) withoutCopies(fs []*music.File) []*music.File {
	fs = slices.Clone(fs)
	slices.SortFunc(fs, func(a, b *music.File) int {
		switch {
		case a.Damaged() != b.Damaged():
			return boolInt(a.Damaged()) - boolInt(b.Damaged())
		case a.Bitrate != b.Bitrate:
			return b.Bitrate - a.Bitrate
		case copyMark.MatchString(a.Path) != copyMark.MatchString(b.Path):
			return boolInt(copyMark.MatchString(a.Path)) - boolInt(copyMark.MatchString(b.Path))
		case len(a.Path) != len(b.Path):
			return len(a.Path) - len(b.Path)
		}
		return byPath(a, b)
	})
	var keep []*music.File
next:
	for _, f := range fs {
		for _, k := range keep {
			if abs(k.Duration-f.Duration) <= sameLengthSecs && text.Similarity(title(k), title(f)) >= 0.6 && (k.SHA256 == f.SHA256 || audio.SameAudio(k.Raw, f.Raw) >= sameSound) {
				g.Copies[f.Path] = k.Path
				continue next
			}
		}
		keep = append(keep, f)
	}
	return keep
}

func cleanAlbum(s string) string {
	s = albumExtras.ReplaceAllString(s, "")
	return strings.TrimSpace(strings.NewReplacer("<", "", ">", "").Replace(s))
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
