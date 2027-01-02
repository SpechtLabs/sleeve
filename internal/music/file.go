// Package music holds the types that the rest of sleeve talks about.
package music

import (
	"errors"
	"slices"
	"strings"
)

// ErrUnreachable means that a service on the internet doesn't answer. The
// work can go on later.
var ErrUnreachable = errors.New("no answer")

// Tags are the fields sleeve reads from a dropped file. They're hints, never
// proof.
type Tags struct {
	Title       string `json:"title,omitempty"`
	Artist      string `json:"artist,omitempty"`
	AlbumArtist string `json:"albumArtist,omitempty"`
	Album       string `json:"album,omitempty"`
	Date        string `json:"date,omitempty"`
	Genre       string `json:"genre,omitempty"`
	Track       int    `json:"track,omitempty"`
	Disc        int    `json:"disc,omitempty"`
	// Delivered means that the song came to YouTube from its label, and that
	// the names are the label's own.
	Delivered bool `json:"delivered,omitempty"`
}

// Year returns the first four characters of the date, if there are four.
func (t *Tags) Year() string {
	if len(t.Date) < 4 {
		return ""
	}
	return t.Date[:4]
}

// Flags say what's odd about a file.
const (
	FlagDecodeError   = "decode-error"   // some of the audio can't be decoded
	FlagDecodeWarning = "decode-warning" // the decoder skipped something
	FlagHole          = "hole"           // a blank stretch inside the audio data
	FlagWrongLength   = "wrong-length"   // the header's length is wrong, the audio is fine
	FlagLossyOrigin   = "lossy-origin"   // lossless file with the treble cut-off of an MP3
	FlagWrongMD5      = "wrong-md5"      // FLAC whose checksum doesn't match its audio
)

// File is one dropped audio file and everything the check step found out.
type File struct {
	Path        string   `json:"path"` // as dropped, below the root of the drop
	Disk        string   `json:"disk"` // where the file is right now
	SHA256      string   `json:"sha256"`
	SampleMD5   string   `json:"sampleMd5"` // of the decoded samples as signed 32 bit
	Codec       string   `json:"codec"`
	Fingerprint string   `json:"fingerprint,omitempty"`
	Error       string   `json:"error,omitempty"`
	Raw         []uint32 `json:"raw,omitempty"` // fingerprint for comparing files with each other
	Flags       []string `json:"flags,omitempty"`
	Tags        Tags     `json:"tags"`
	Size        int64    `json:"size"`
	Samples     int64    `json:"samples"` // per channel
	Duration    float64  `json:"duration"`
	HeaderSecs  float64  `json:"headerSecs,omitempty"`
	CutKHz      float64  `json:"cutKhz,omitempty"`
	CutDB       float64  `json:"cutDb,omitempty"`
	Rate        int      `json:"rate"`
	Bits        int      `json:"bits,omitempty"`
	Channels    int      `json:"channels"`
	Bitrate     int      `json:"bitrate"` // kbit/s
	HasCover    bool     `json:"hasCover,omitempty"`
}

// Has reports whether the file carries a flag.
func (f *File) Has(flag string) bool {
	return slices.Contains(f.Flags, flag)
}

// Damaged reports whether audio is missing or unreadable.
func (f *File) Damaged() bool {
	return f.Has(FlagDecodeError) || f.Has(FlagHole) || f.Has(FlagWrongMD5)
}

// Lossless reports whether the codec keeps every sample.
func (f *File) Lossless() bool {
	switch f.Codec {
	case "flac", "alac", "ape", "wavpack":
		return true
	}
	return strings.HasPrefix(f.Codec, "pcm_")
}
