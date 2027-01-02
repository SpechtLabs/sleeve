package tags

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"os"
	"strings"
	"unicode/utf16"

	"go.senan.xyz/taglib"
)

// managed are the tags that a Set stands for, under every name that programs
// use for them. Edit replaces these and keeps all others.
var managed = map[string]bool{
	taglib.Title: true, taglib.Artist: true, taglib.AlbumArtist: true, "ALBUM ARTIST": true, taglib.Album: true, taglib.Genre: true,
	taglib.Date: true, "YEAR": true, taglib.OriginalDate: true, "ORIGINALYEAR": true, taglib.ReleaseDate: true,
	taglib.TrackNumber: true, "TRACKTOTAL": true, "TOTALTRACKS": true, taglib.DiscNumber: true, "DISCTOTAL": true, "TOTALDISCS": true,
	taglib.MusicBrainzTrackID: true, taglib.MusicBrainzReleaseTrackID: true, taglib.MusicBrainzAlbumID: true, taglib.MusicBrainzReleaseGroupID: true,
	taglib.MusicBrainzArtistID: true, taglib.MusicBrainzAlbumArtistID: true, songID: true,
	taglib.BPM: true, mood: true, artists: true, albumArtists: true, producer: true,
}

// Picture says what happens to the pictures of a file.
type Picture struct {
	Cover  []byte // a JPEG, or nil for no picture at all
	Change bool   // false keeps the pictures as they are
}

// Edit changes the tags of a set and leaves every other tag in the file
// alone, such as lyrics, composers and volume levels.
func Edit(path, codec string, s *Set, pic Picture) error {
	switch codec {
	case codecFLAC:
		return editFLAC(path, s, pic.Cover, !pic.Change)
	case "mp3":
		return editMP3(path, s, pic)
	}
	if pic.Change {
		if err := dropPictures(path); err != nil {
			return err
		}
	}
	old, err := taglib.ReadTags(path)
	if err != nil {
		return fmt.Errorf("read tags: %w", err)
	}
	if err := taglib.WriteTags(path, merge(old, s.fields(codec)), taglib.Clear); err != nil {
		return fmt.Errorf("write tags: %w", err)
	}
	if pic.Change {
		return addPicture(path, pic.Cover)
	}
	return nil
}

// HasPicture reports whether a file has a cover inside, without reading its
// audio.
func HasPicture(path string) (bool, error) {
	p, err := taglib.ReadProperties(path)
	if err != nil {
		return false, fmt.Errorf("look for a cover: %w", err)
	}
	return len(p.Images) > 0, nil
}

func merge(old, next map[string][]string) map[string][]string {
	out := map[string][]string{}
	for k, v := range old {
		if !managed[strings.ToUpper(k)] {
			out[k] = v
		}
	}
	maps.Copy(out, next)
	return out
}

func editMP3(path string, s *Set, pic Picture) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}
	kept := keptFrames(b, !pic.Change)
	audio := bytes.Clone(bareMP3(b))
	fixLength(audio)
	return rewrite(path, append(id3(s, pic.Cover, kept...), audio...))
}

// Frames of ID3 that a Set stands for.
var managedFrames = map[string]bool{
	"TIT2": true, "TPE1": true, "TPE2": true, "TALB": true, "TRCK": true, "TPOS": true, "TYER": true, "TDRC": true, "TDAT": true,
	"TORY": true, "TDOR": true, "TDRL": true, "TCON": true, "TBPM": true, "TMOO": true,
}

var managedTexts = map[string]bool{
	"MUSICBRAINZ RELEASE TRACK ID": true, "MUSICBRAINZ ALBUM ID": true, "MUSICBRAINZ RELEASE GROUP ID": true, "MUSICBRAINZ ARTIST ID": true,
	"MUSICBRAINZ ALBUM ARTIST ID": true, songID: true, mood: true, artists: true, albumArtists: true, producer: true,
	"ORIGINALDATE": true, "RELEASEDATE": true, "ORIGINALYEAR": true, "TOTALTRACKS": true, "TOTALDISCS": true,
}

const (
	framePicture    = "APIC"
	frameUserText   = "TXXX"
	frameIdentifier = "UFID"
	musicBrainzUFID = "http://musicbrainz.org\x00"

	id3v23        = 3
	id3v24        = 4
	unsynced      = 0x80 // flag of a tag
	frameUnsynced = 0x02 // flags of a frame in ID3v2.4
	frameLength   = 0x01
	frameOpaque   = 0x0c // compressed or encrypted
)

// frame is one entry of an ID3v2.3 tag.
type frame struct {
	id    string
	flags [2]byte
	body  []byte
}

// keptFrames returns what a tag holds besides the tags of a Set, in the form
// of ID3v2.3. The first tag of a file counts, as it does for players.
func keptFrames(b []byte, pictures bool) []frame {
	end := id3Length(b)
	if end == 0 || end > len(b) || b[3] != id3v23 && b[3] != id3v24 {
		return nil // version 2.2 has other names for everything
	}
	version, whole := b[3], b[5]&unsynced != 0
	b = b[id3HeaderSize:end]
	if whole && version == id3v23 {
		b = resync(b)
	}
	var out []frame
	for len(b) >= id3HeaderSize && b[0] != 0 {
		f := frame{id: string(b[:4]), flags: [2]byte{b[8], b[9]}}
		n := int(binary.BigEndian.Uint32(b[4:]))
		if version == id3v24 {
			n = int(b[4]&0x7f)<<21 | int(b[5]&0x7f)<<14 | int(b[6]&0x7f)<<7 | int(b[7]&0x7f)
		}
		b = b[id3HeaderSize:]
		if n < 0 || n > len(b) {
			break
		}
		f.body, b = b[:n], b[n:]
		if version == id3v24 && !f.to23() || f.managed() || f.id == framePicture && !pictures {
			continue
		}
		out = append(out, f)
	}
	return out
}

func (f *frame) managed() bool {
	switch f.id {
	case frameUserText:
		name, _, _ := strings.Cut(id3Texts(f.body), "\x00")
		return managedTexts[strings.ToUpper(name)]
	case frameIdentifier:
		return bytes.HasPrefix(f.body, []byte(musicBrainzUFID))
	}
	return managedFrames[f.id]
}

// to23 rewrites a frame of ID3v2.4. It reports false for one that can't be
// read.
func (f *frame) to23() bool {
	flags := f.flags[1]
	if flags&frameOpaque != 0 {
		return false
	}
	if flags&frameLength != 0 {
		if len(f.body) < 4 {
			return false
		}
		f.body = f.body[4:]
	}
	if flags&frameUnsynced != 0 {
		f.body = resync(f.body)
	}
	f.flags = [2]byte{}
	if len(f.body) < 2 || f.body[0] < 2 { // Latin 1 and UTF-16 with a mark exist in 2.3 as well
		return true
	}
	switch {
	case f.id == framePicture:
		f.body = append([]byte{0}, f.body[1:]...) // the description is empty or plain, as good as always
	case f.id == "COMM" || f.id == "USLT":
		if len(f.body) < 4 {
			return false
		}
		lang := f.body[1:4]
		name, text, _ := strings.Cut(id3Texts(append([]byte{f.body[0]}, f.body[4:]...)), "\x00")
		f.body = append(append([]byte{1}, lang...), twoTexts(name, text)...)
	case f.id == frameUserText:
		name, text, _ := strings.Cut(id3Texts(f.body), "\x00")
		f.body = append([]byte{1}, twoTexts(name, strings.ReplaceAll(text, "\x00", "/"))...)
	case f.id[0] == 'T':
		f.body = append([]byte{1}, utf16le(strings.ReplaceAll(id3Texts(f.body), "\x00", "/"))...)
	}
	return true
}

func twoTexts(name, text string) []byte {
	return append(append(utf16le(name), 0, 0), utf16le(text)...)
}

// id3Texts decodes every text of a frame. A zero stands between them.
func id3Texts(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	enc, b := b[0], b[1:]
	var s string
	switch enc {
	case 0:
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		s = string(r)
	case 1, 2:
		var order binary.ByteOrder = binary.BigEndian
		u := make([]uint16, 0, len(b)/2)
		for ; len(b) >= 2; b = b[2:] {
			switch c := binary.BigEndian.Uint16(b); c {
			case 0xfffe:
				order = binary.LittleEndian
			case 0xfeff:
				order = binary.BigEndian
			default:
				u = append(u, order.Uint16(b))
			}
		}
		s = string(utf16.Decode(u))
	default:
		s = strings.ToValidUTF8(string(b), "")
	}
	return strings.TrimRight(s, "\x00")
}

// resync takes out the zeros that keep old players from taking a tag for
// audio.
func resync(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte{0xff, 0}, []byte{0xff})
}
