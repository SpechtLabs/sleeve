// Package tags reads and writes the tags and covers inside audio files. It
// never touches the audio itself; callers prove that by comparing samples.
package tags

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // covers are JPEG
	_ "image/png"  // some sources have PNG
	"os"
	"slices"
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
	ID             string   `json:"songid,omitempty"` // see [Set.Identity]
	ReleaseTrack   string   `json:"reltrack,omitempty"`
	Release        string   `json:"release,omitempty"`
	ReleaseGroup   string   `json:"releasegroup,omitempty"`
	ArtistIDs      []string `json:"artistids,omitempty"`
	AlbumArtistIDs []string `json:"albumartistids,omitempty"`
	// Artists and AlbumArtists name everybody on their own if there are several.
	// The fields without an s keep the credit as it's printed.
	Artists      []string `json:"artists,omitempty"`
	AlbumArtists []string `json:"albumartists,omitempty"`
	Producers    []string `json:"producers,omitempty"`
	Moods        []string `json:"moods,omitempty"`
	BPM          int      `json:"bpm,omitempty"`
	Track        int      `json:"track,omitempty"`
	TrackTotal   int      `json:"tracktotal,omitempty"`
	Disc         int      `json:"disc,omitempty"`
	DiscTotal    int      `json:"disctotal,omitempty"`
}

// songID is the tag with the ID of a Set. Navidrome can recognize songs by it.
const songID = "SLEEVE_ID"

const (
	mood         = "MOOD"
	artists      = "ARTISTS"
	albumArtists = "ALBUMARTISTS"
	producer     = "PRODUCER"
)

// Identity is what a song is known by, whatever its other tags say. Most songs
// have the number of their track on MusicBrainz. The ID is for the rest, and
// for songs that lose this number: they keep it as their ID.
func (s *Set) Identity() string {
	if s.ID != "" {
		return s.ID
	}
	return s.ReleaseTrack
}

// Keep gives the set the identity that the song had before.
func (s *Set) Keep(identity string) {
	if s.ID = identity; s.ID == s.ReleaseTrack {
		s.ID = ""
	}
}

// Singles is the album name of songs without an album. Media servers show them
// together under it.
const Singles = "Singles"

// Single reports whether the song has no album.
func (s *Set) Single() bool { return s.Track == 0 && s.Album == Singles }

// Read returns the tags of a file. A file without tags gives empty ones.
func Read(path string) (music.Tags, error) {
	raw, err := fields(path)
	if err != nil {
		return music.Tags{}, err
	}
	get := func(key string) string {
		if v := raw[key]; len(v) > 0 {
			return strings.TrimSpace(v[0])
		}
		return ""
	}
	// What YouTube writes into the description of a label's song. Downloaders
	// put it into one of these tags.
	delivered := slices.ContainsFunc([]string{"COMMENT", "DESCRIPTION", "SYNOPSIS"}, func(key string) bool { return strings.HasPrefix(get(key), "Provided to YouTube by ") })
	return music.Tags{
		Delivered: delivered,
		Title:     get(taglib.Title), Artist: get(taglib.Artist), AlbumArtist: get(taglib.AlbumArtist),
		Album: get(taglib.Album), Date: get(taglib.Date), Genre: get(taglib.Genre),
		Track: number(get(taglib.TrackNumber)), Disc: number(get(taglib.DiscNumber)),
	}, nil
}

// fields reads all tags as they are.
func fields(path string) (map[string][]string, error) {
	if b := wholeFLAC(path); b != nil {
		out, _, err := readFLAC(b)
		return out, err
	}
	raw, err := taglib.ReadTags(path)
	if err != nil {
		return nil, fmt.Errorf("read tags: %w", err)
	}
	if len(raw) == 0 {
		if b, err := os.ReadFile(path); err == nil {
			return readID3(b), nil
		}
	}
	return raw, nil
}

// wholeFLAC returns the content of a FLAC file, and nil for all others.
func wholeFLAC(path string) []byte {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	if n := id3Length(b); n+4 > len(b) || string(b[n:n+4]) != "fLaC" {
		return nil
	}
	return b
}

// jpegSize returns 0, 0 for anything that isn't an image.
func jpegSize(img []byte) (width, height int) {
	c, _, err := image.DecodeConfig(bytes.NewReader(img))
	if err != nil {
		return 0, 0
	}
	return c.Width, c.Height
}

// ReadSet returns the tags of a finished file.
func ReadSet(path string) (*Set, error) {
	raw, err := fields(path)
	if err != nil {
		return nil, err
	}
	get := func(key string) string {
		if v := raw[key]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	count := func(key, total string) (n, of int) {
		n, of = number(get(key)), number(get(total))
		if _, rest, ok := strings.Cut(get(key), "/"); ok {
			of = number(rest)
		}
		return n, of
	}
	list := func(key string) []string {
		if v := raw[key]; len(v) == 1 {
			return strings.Split(v[0], "/")
		}
		return raw[key]
	}
	s := &Set{
		Title: get(taglib.Title), Artist: get(taglib.Artist), AlbumArtist: get(taglib.AlbumArtist), Album: get(taglib.Album), Genre: get(taglib.Genre),
		Year: get(taglib.Date), OriginalDate: get(taglib.OriginalDate), ReleaseDate: get(taglib.ReleaseDate), Recording: get(taglib.MusicBrainzTrackID),
		ID: get(songID), ReleaseTrack: get(taglib.MusicBrainzReleaseTrackID), Release: get(taglib.MusicBrainzAlbumID), ReleaseGroup: get(taglib.MusicBrainzReleaseGroupID),
		ArtistIDs: list(taglib.MusicBrainzArtistID), AlbumArtistIDs: list(taglib.MusicBrainzAlbumArtistID),
	}
	s.Track, s.TrackTotal = count(taglib.TrackNumber, "TRACKTOTAL")
	s.Disc, s.DiscTotal = count(taglib.DiscNumber, "DISCTOTAL")
	for _, d := range raw[taglib.OriginalDate] { // ID3v2.3 has a field for the year only, and sleeve adds one for the date
		if len(d) > len(s.OriginalDate) {
			s.OriginalDate = d
		}
	}
	s.BPM, s.Moods = number(get(taglib.BPM)), raw[mood]
	s.Artists, s.AlbumArtists = raw[artists], raw[albumArtists]
	for _, p := range raw[producer] { // ID3 has two places for them
		if !slices.Contains(s.Producers, p) {
			s.Producers = append(s.Producers, p)
		}
	}
	s.Year = s.Year[:min(4, len(s.Year))]
	return s, nil
}

// Cover returns the front cover inside a file, or nil.
func Cover(path string) []byte {
	if b := wholeFLAC(path); b != nil {
		_, img, err := readFLAC(b)
		if err != nil {
			return nil
		}
		return img
	}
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
	if codec == codecFLAC {
		return writeFLAC(path, s, cover)
	}
	if err := dropPictures(path); err != nil {
		return err
	}
	if err := taglib.WriteTags(path, s.fields(codec), taglib.Clear); err != nil {
		return fmt.Errorf("write tags: %w", err)
	}
	return addPicture(path, cover)
}

func dropPictures(path string) error {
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
	return nil
}

func addPicture(path string, cover []byte) error {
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
	put(taglib.BPM, positive(s.BPM))
	put(mood, s.Moods...)
	put(artists, s.Artists...)
	put(albumArtists, s.AlbumArtists...)
	put(producer, s.Producers...)
	put(taglib.MusicBrainzTrackID, s.Recording)
	put(songID, s.ID)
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
