// Package tags reads and writes the tags and covers inside audio files. It
// never touches the audio itself; callers prove that by comparing samples.
package tags

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"go.senan.xyz/taglib"

	"github.com/spechtlabs/sleeve/internal/music"
)

// Set is everything sleeve writes into a finished file. Whatever isn't in the
// set is removed from the file.
type Set struct {
	Title          string   `json:"title"`
	Artist         string   `json:"artist"`
	AlbumArtist    string   `json:"albumartist"`
	Album          string   `json:"album"`
	Genre          string   `json:"genre,omitempty"`
	Year           string   `json:"year,omitempty"`
	OriginalDate   string   `json:"originaldate,omitempty"`
	ReleaseDate    string   `json:"releasedate,omitempty"`
	Recording      string   `json:"recording,omitempty"`
	ReleaseTrack   string   `json:"reltrack,omitempty"`
	Release        string   `json:"release,omitempty"`
	ReleaseGroup   string   `json:"releasegroup,omitempty"`
	ArtistIDs      []string `json:"artistids,omitempty"`
	AlbumArtistIDs []string `json:"albumartistids,omitempty"`
	Track          int      `json:"track,omitempty"`
	TrackTotal     int      `json:"tracktotal,omitempty"`
	Disc           int      `json:"disc,omitempty"`
	DiscTotal      int      `json:"disctotal,omitempty"`
}

// Read returns the tags of a file. A file without tags gives empty ones.
func Read(path string) (music.Tags, error) {
	raw, err := taglib.ReadTags(path)
	if err != nil {
		return music.Tags{}, fmt.Errorf("read tags: %w", err)
	}
	get := func(key string) string {
		if v := raw[key]; len(v) > 0 {
			return strings.TrimSpace(v[0])
		}
		return ""
	}
	return music.Tags{
		Title: get(taglib.Title), Artist: get(taglib.Artist), AlbumArtist: get(taglib.AlbumArtist),
		Album: get(taglib.Album), Date: get(taglib.Date), Genre: get(taglib.Genre),
		Track: number(get(taglib.TrackNumber)), Disc: number(get(taglib.DiscNumber)),
	}, nil
}

// Cover returns the first embedded picture, or nil.
func Cover(path string) []byte {
	img, err := taglib.ReadImage(path)
	if err != nil {
		return nil
	}
	return img
}

// Write replaces all tags and pictures of a file. The cover must be a JPEG
// or nil.
func Write(path, codec string, s *Set, cover []byte) error {
	if codec == "mp3" {
		return writeMP3(path, s, cover)
	}
	if codec == "flac" {
		if err := stripFLACPrefix(path); err != nil {
			return err
		}
	}
	for range 32 { // every picture of the source, however many there are
		p, err := taglib.ReadProperties(path)
		if err != nil {
			return fmt.Errorf("read pictures: %w", err)
		}
		if len(p.Images) == 0 {
			break
		}
		if err := taglib.WriteImageOptions(path, nil, 0, "", "", ""); err != nil {
			return fmt.Errorf("remove picture: %w", err)
		}
	}
	if err := taglib.WriteTags(path, s.fields(codec), taglib.Clear); err != nil {
		return fmt.Errorf("write tags: %w", err)
	}
	if len(cover) == 0 {
		return nil
	}
	if err := taglib.WriteImageOptions(path, cover, 0, "Front Cover", "", "image/jpeg"); err != nil {
		return fmt.Errorf("write cover: %w", err)
	}
	return nil
}

func (s *Set) fields(codec string) map[string][]string {
	out := map[string][]string{}
	put := func(key string, vals ...string) {
		if len(vals) > 0 && vals[0] != "" {
			out[key] = vals
		}
	}
	put(taglib.Title, s.Title)
	put(taglib.Artist, s.Artist)
	put(taglib.AlbumArtist, s.AlbumArtist)
	put(taglib.Album, s.Album)
	put(taglib.Genre, s.Genre)
	put(taglib.Date, s.Year)
	put(taglib.OriginalDate, s.OriginalDate)
	put(taglib.ReleaseDate, s.ReleaseDate)
	put(taglib.MusicBrainzTrackID, s.Recording)
	put(taglib.MusicBrainzReleaseTrackID, s.ReleaseTrack)
	put(taglib.MusicBrainzAlbumID, s.Release)
	put(taglib.MusicBrainzReleaseGroupID, s.ReleaseGroup)
	put(taglib.MusicBrainzArtistID, s.ArtistIDs...)
	put(taglib.MusicBrainzAlbumArtistID, s.AlbumArtistIDs...)
	if codec == "aac" || codec == "alac" { // MP4 keeps number and total in one field
		put(taglib.TrackNumber, pair(s.Track, s.TrackTotal))
		put(taglib.DiscNumber, pair(s.Disc, s.DiscTotal))
		return out
	}
	put(taglib.TrackNumber, positive(s.Track))
	put("TRACKTOTAL", positive(s.TrackTotal))
	put(taglib.DiscNumber, positive(s.Disc))
	put("DISCTOTAL", positive(s.DiscTotal))
	return out
}

func positive(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func pair(n, total int) string {
	if n <= 0 || total <= 0 {
		return positive(n)
	}
	return strconv.Itoa(n) + "/" + strconv.Itoa(total)
}

// number reads "3", "03/12" and "A3".
func number(s string) int {
	s = strings.TrimLeft(s, "ABCDEFGHabcdefgh ")
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	n, err := strconv.Atoi(s[:end])
	if err != nil {
		return 0
	}
	return n
}

// stripFLACPrefix removes an ID3 tag in front of the FLAC data. Some rippers
// put one there, and many players stumble over it.
func stripFLACPrefix(path string) error {
	b, err := os.ReadFile(path) //nolint:gosec // the path comes from our own staging area
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}
	n := id3Length(b)
	if n == 0 || n+4 > len(b) || string(b[n:n+4]) != "fLaC" {
		return nil
	}
	return rewrite(path, b[n:])
}
