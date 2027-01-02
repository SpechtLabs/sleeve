package tags

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode/utf16"
)

const (
	id3HeaderSize = 10
	id3v1Size     = 128
	apeFooterSize = 32
	apeHasHeader  = 1 << 31
	padding       = 1024 // room for a player that changes a tag
)

// writeMP3 puts one ID3v2.3 tag in front of the audio and removes every other
// tag. Version 2.3 is the one that all players read.
func writeMP3(path string, s *Set, cover []byte) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}
	audio := bytes.Clone(bareMP3(b))
	fixLength(audio)
	return rewrite(path, append(id3(s, cover), audio...))
}

func rewrite(path string, b []byte) error {
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	return nil
}

// bareMP3 returns the part between the tags at the start and at the end.
func bareMP3(b []byte) []byte {
	for n := id3Length(b); n > 0 && n <= len(b); n = id3Length(b) {
		b = b[n:]
	}
	b = dropAPEFront(b)
	for {
		before := len(b)
		if len(b) >= id3v1Size && string(b[len(b)-id3v1Size:][:3]) == "TAG" {
			b = b[:len(b)-id3v1Size]
		}
		b = dropAPEBack(b)
		if len(b) == before {
			return b
		}
	}
}

func id3Length(b []byte) int {
	if len(b) < id3HeaderSize || string(b[:3]) != "ID3" || b[3] == 0xff {
		return 0
	}
	n := id3HeaderSize + (int(b[6]&0x7f)<<21 | int(b[7]&0x7f)<<14 | int(b[8]&0x7f)<<7 | int(b[9]&0x7f))
	if b[5]&0x10 != 0 { // footer
		n += id3HeaderSize
	}
	return n
}

func dropAPEFront(b []byte) []byte {
	if len(b) < apeFooterSize || string(b[:8]) != "APETAGEX" {
		return b
	}
	n := apeFooterSize + int(binary.LittleEndian.Uint32(b[12:]))
	if n > len(b) {
		return b
	}
	return b[n:]
}

func dropAPEBack(b []byte) []byte {
	if len(b) < apeFooterSize {
		return b
	}
	foot := b[len(b)-apeFooterSize:]
	if string(foot[:8]) != "APETAGEX" {
		return b
	}
	n := int(binary.LittleEndian.Uint32(foot[12:])) // items and footer
	if binary.LittleEndian.Uint32(foot[20:])&apeHasHeader != 0 {
		n += apeFooterSize
	}
	if n < apeFooterSize || n > len(b) {
		return b
	}
	return b[:len(b)-n]
}

// id3 makes a tag from a set, a cover and frames that go in as they are.
func id3(s *Set, cover []byte, more ...frame) []byte {
	var frames bytes.Buffer
	put := func(f frame) {
		frames.WriteString(f.id)
		var size [4]byte
		binary.BigEndian.PutUint32(size[:], uint32(len(f.body)))
		frames.Write(size[:])
		frames.Write(f.flags[:])
		frames.Write(f.body)
	}
	frame := func(id string, body []byte) { put(frame{id: id, body: body}) }
	text := func(id, v string) {
		if v != "" {
			frame(id, append([]byte{1}, utf16le(v)...))
		}
	}
	extra := func(desc, v string) {
		if v != "" {
			body := append([]byte{1}, utf16le(desc)...)
			body = append(body, 0, 0)
			frame(frameUserText, append(body, utf16le(v)...))
		}
	}
	text("TIT2", s.Title)
	text("TPE1", s.Artist)
	text("TPE2", s.AlbumArtist)
	text("TALB", s.Album)
	text("TRCK", pair(s.Track, s.TrackTotal))
	text("TPOS", pair(s.Disc, s.DiscTotal))
	text("TYER", s.Year)
	if len(s.OriginalDate) >= 4 {
		text("TORY", s.OriginalDate[:4])
	}
	text("TCON", s.Genre)
	text("TBPM", positive(s.BPM))
	for _, x := range []struct {
		name string
		all  []string
	}{{mood, s.Moods}, {artists, s.Artists}, {albumArtists, s.AlbumArtists}, {producer, s.Producers}} {
		for _, v := range x.all { // ID3v2.3 has no lists, and one of these per value is what programs read
			extra(x.name, v)
		}
	}
	if s.Recording != "" {
		frame(frameIdentifier, append([]byte(musicBrainzUFID), s.Recording...))
	}
	extra("MusicBrainz Release Track Id", s.ReleaseTrack)
	extra("MusicBrainz Album Id", s.Release)
	extra("MusicBrainz Release Group Id", s.ReleaseGroup)
	extra("MusicBrainz Artist Id", strings.Join(s.ArtistIDs, "/"))
	extra("MusicBrainz Album Artist Id", strings.Join(s.AlbumArtistIDs, "/"))
	extra(songID, s.ID)
	extra("ORIGINALDATE", s.OriginalDate)
	extra("RELEASEDATE", s.ReleaseDate)
	if len(cover) > 0 {
		frame(framePicture, append([]byte("\x00image/jpeg\x00\x03\x00"), cover...))
	}
	for _, f := range more {
		put(f)
	}
	n := frames.Len() + padding
	out := make([]byte, 0, id3HeaderSize+n)
	out = append(out, 'I', 'D', '3', 3, 0, 0, byte(n>>21&0x7f), byte(n>>14&0x7f), byte(n>>7&0x7f), byte(n&0x7f))
	out = append(out, frames.Bytes()...)
	return append(out, make([]byte, padding)...)
}

func utf16le(s string) []byte {
	out := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

var (
	bitrates1  = [...]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}
	bitrates2  = [...]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}
	rates      = [...]int{44100, 48000, 32000}
	rateDivide = map[byte]int{3: 1, 2: 2, 0: 4}
)

// layer3 returns the length of the frame at the start of b and the size of
// its side information, or zeros.
func layer3(b []byte) (length, side int) {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe6 != 0xe2 {
		return 0, 0
	}
	version, rate, freq := b[1]>>3&3, int(b[2]>>4), int(b[2]>>2&3)
	if version == 1 || rate == 0 || rate == 15 || freq == 3 {
		return 0, 0
	}
	hz, mono := rates[freq]/rateDivide[version], b[3]>>6 == 3
	kbit, factor := bitrates2[rate], 72
	side = 17
	if mono {
		side = 9
	}
	if version == 3 {
		kbit, factor = bitrates1[rate], 144
		if side = 32; mono {
			side = 17
		}
	}
	return factor*kbit*1000/hz + int(b[2]>>1&1), side
}

// fixLength corrects a Xing header whose frame count doesn't match the frames
// that are really there. Players would show a wrong length and stop early.
// It returns whether it changed something.
func fixLength(b []byte) bool {
	start, x := xing(b)
	if x == 0 {
		return false
	}
	var pos []int
	end := start
	for n, _ := layer3(b[end:]); n > 0 && end < len(b); n, _ = layer3(b[end:]) {
		pos = append(pos, end)
		if end += n; end >= len(b) {
			end = len(b)
			break
		}
	}
	flags, n, p := binary.BigEndian.Uint32(b[x+4:]), len(pos)-1, x+8
	if flags&1 == 0 || n < 1 || absInt(int(binary.BigEndian.Uint32(b[p:]))-n) <= 2 {
		return false
	}
	size := end - start
	binary.BigEndian.PutUint32(b[p:], uint32(n))
	p += 4
	if flags&2 != 0 {
		binary.BigEndian.PutUint32(b[p:], uint32(size))
		p += 4
	}
	if flags&4 != 0 {
		for k := range 100 {
			b[p+k] = byte(min(255, (pos[1+n*k/100]-start)*256/size))
		}
		p += 100
	}
	if flags&8 != 0 {
		p += 4
	}
	first, _ := layer3(b[start:])
	if p+36 <= start+first && slices.Contains([]string{"LAME", "Lavf", "Lavc", "GOGO"}, string(b[p:p+4])) {
		binary.BigEndian.PutUint32(b[p+28:], uint32(size))
		binary.BigEndian.PutUint16(b[p+34:], crc16(b[start:p+34]))
	}
	return true
}

// xing finds the first frame and the Xing or Info header in it. The second
// value is 0 if there is none.
func xing(b []byte) (start, tag int) {
	for i := 0; i+4 < len(b); i++ {
		n, side := layer3(b[i:])
		if n == 0 || i+n >= len(b) {
			continue
		}
		if next, _ := layer3(b[i+n:]); next == 0 {
			continue
		}
		x := i + 4 + side
		if i+n >= x+120 && (string(b[x:x+4]) == "Xing" || string(b[x:x+4]) == "Info") {
			return i, x
		}
		return i, 0
	}
	return 0, 0
}

func crc16(b []byte) uint16 {
	c := uint16(0)
	for _, x := range b {
		c ^= uint16(x)
		for range 8 {
			if c&1 != 0 {
				c = c>>1 ^ 0xA001
			} else {
				c >>= 1
			}
		}
	}
	return c
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
