package audio

import (
	"bytes"
	"fmt"
	"os"
)

// SameFrames says whether two MP3 files are the same byte for byte once their
// tags are gone. Some decoders start at another frame when the tag before the
// music changes, so the decoded samples can differ although nobody touched
// the music.
func SameFrames(a, b string) (bool, error) {
	x, err := os.ReadFile(a)
	if err != nil {
		return false, fmt.Errorf("compare the audio: %w", err)
	}
	y, err := os.ReadFile(b)
	if err != nil {
		return false, fmt.Errorf("compare the audio: %w", err)
	}
	x, y = frames(x), frames(y)
	return len(x) > 0 && bytes.Equal(x, y), nil
}

const (
	id3Mark    = "ID3"
	id3Header  = 10
	id3Footer  = 0x10
	id3v1Size  = 128
	apeSize    = 32
	apeHasHead = 0x80
)

// frames cuts the tags off: ID3v2 in front, ID3v1 and APE at the end.
func frames(b []byte) []byte {
	for len(b) > id3Header && string(b[:3]) == id3Mark {
		n := id3Header + (int(b[6])<<21 | int(b[7])<<14 | int(b[8])<<7 | int(b[9]))
		if b[5]&id3Footer != 0 {
			n += id3Header
		}
		if n > len(b) {
			return nil
		}
		b = b[n:]
	}
	if n := len(b); n >= id3v1Size && string(b[n-id3v1Size:n-id3v1Size+3]) == "TAG" {
		b = b[:n-id3v1Size]
	}
	if n := len(b); n >= apeSize && string(b[n-apeSize:n-apeSize+8]) == "APETAGEX" {
		f := b[n-apeSize:]
		size := int(f[12]) | int(f[13])<<8 | int(f[14])<<16 | int(f[15])<<24
		if f[23]&apeHasHead != 0 {
			size += apeSize
		}
		if size > n {
			return nil
		}
		b = b[:n-size]
	}
	return b
}
