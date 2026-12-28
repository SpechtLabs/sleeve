package tags

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"

	"go.senan.xyz/taglib"
)

// id3Names maps the frames of ID3v2.2, 2.3 and 2.4 to common names.
var id3Names = map[string]string{
	"TT2": taglib.Title, "TIT2": taglib.Title,
	"TP1": taglib.Artist, "TPE1": taglib.Artist,
	"TP2": taglib.AlbumArtist, "TPE2": taglib.AlbumArtist,
	"TAL": taglib.Album, "TALB": taglib.Album,
	"TRK": taglib.TrackNumber, "TRCK": taglib.TrackNumber,
	"TPA": taglib.DiscNumber, "TPOS": taglib.DiscNumber,
	"TYE": taglib.Date, "TYER": taglib.Date, "TDRC": taglib.Date,
}

// readID3 reads the text frames of an ID3v2 tag. TagLib stops at the first
// empty frame, and some old programs wrote plenty of those.
func readID3(b []byte) map[string][]string {
	out := map[string][]string{}
	end := id3Length(b)
	if end == 0 || end > len(b) {
		return out
	}
	version, head := b[3], 10
	if version == 2 {
		head = 6
	}
	b = b[id3HeaderSize:end]
	for len(b) >= head && b[0] != 0 {
		id, n := "", 0
		switch version {
		case 2:
			id, n = string(b[:3]), int(b[3])<<16|int(b[4])<<8|int(b[5])
		case 3:
			id, n = string(b[:4]), int(binary.BigEndian.Uint32(b[4:]))
		default:
			id, n = string(b[:4]), int(b[4]&0x7f)<<21|int(b[5]&0x7f)<<14|int(b[6]&0x7f)<<7|int(b[7]&0x7f)
		}
		b = b[head:]
		if n < 0 || n > len(b) {
			break
		}
		if name := id3Names[id]; name != "" && out[name] == nil {
			if v := strings.TrimSpace(id3Text(b[:n])); v != "" {
				out[name] = []string{v}
			}
		}
		b = b[n:]
	}
	return out
}

func id3Text(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	enc, b := b[0], b[1:]
	var s string
	switch enc {
	case 0: // Latin 1
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		s = string(r)
	case 1, 2:
		var order binary.ByteOrder = binary.BigEndian
		if enc == 1 && b[0] == 0xff && len(b) > 1 && b[1] == 0xfe {
			order = binary.LittleEndian
		}
		u := make([]uint16, 0, len(b)/2)
		for ; len(b) >= 2; b = b[2:] {
			if c := order.Uint16(b); c != 0xfeff {
				u = append(u, c)
			}
		}
		s = string(utf16.Decode(u))
	default:
		s = strings.ToValidUTF8(string(b), "")
	}
	s, _, _ = strings.Cut(s, "\x00")
	return s
}
