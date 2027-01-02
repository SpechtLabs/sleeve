package tags

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"go.senan.xyz/taglib"

	"github.com/spechtlabs/sleeve/internal/audio"
)

func render(t *testing.T, name string, args ...string) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("ffmpeg isn't installed")
		}
		t.Skip("ffmpeg isn't installed")
	}
	p := filepath.Join(t.TempDir(), name)
	args = append([]string{"-nostdin", "-v", "error", "-f", "lavfi", "-i", "sine=440:d=12:r=48000", "-metadata", "comment=remove me", "-metadata", "title=old"}, append(args, p)...)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}
	return p
}

func cover(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 64, 64)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

var full = &Set{
	Title: "Tïtle’s", Artist: "東京 feat. Guest", AlbumArtist: "東京", Album: "Album", Genre: "Rock", Year: "1999",
	OriginalDate: "1999-02-01", ReleaseDate: "2004", Recording: "rec", ID: "SONG1", ReleaseTrack: "rt", Release: "rel", ReleaseGroup: "rg",
	ArtistIDs: []string{"a1", "a2"}, AlbumArtistIDs: []string{"a1"}, Track: 3, TrackTotal: 12, Disc: 1, DiscTotal: 2,
	Moods: []string{"party", "sad"}, BPM: 146, Artists: []string{"東京", "AC/DC"}, AlbumArtists: []string{"東京", "Guest"}, Producers: []string{"Bo Lind", "Ada & Co"},
}

func TestWriteKeepsAudio(t *testing.T) {
	tests := []struct {
		name, codec string
		args        []string
	}{
		{"a.flac", "flac", []string{"-sample_fmt", "s16"}},
		{"a.mp3", "mp3", []string{"-b:a", "128k"}},
		{"a.opus", "opus", []string{"-c:a", "libopus"}},
		{"a.m4a", "aac", []string{"-c:a", "aac"}},
		{"b.m4a", "alac", []string{"-c:a", "alac"}},
	}
	img := cover(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := render(t, tt.name, tt.args...)
			ctx := context.Background()
			before, _, err := audio.SampleMD5(ctx, p, 1)
			if err != nil {
				t.Fatal(err)
			}
			for range 2 { // writing twice gives the same result
				if err := Write(p, tt.codec, full, img); err != nil {
					t.Fatal(err)
				}
			}
			after, _, err := audio.SampleMD5(ctx, p, 1)
			if err != nil {
				t.Fatal(err)
			}
			if before != after {
				t.Error("the audio changed")
			}
			got, err := Read(p)
			if err != nil {
				t.Fatal(err)
			}
			if got.Title != full.Title || got.Artist != full.Artist || got.AlbumArtist != full.AlbumArtist || got.Track != 3 || got.Disc != 1 || got.Year() != "1999" {
				t.Errorf("tags: %+v", got)
			}
			if set, err := ReadSet(p); err != nil || !slices.Equal(set.Artists, full.Artists) || !slices.Equal(set.AlbumArtists, full.AlbumArtists) || !slices.Equal(set.Producers, full.Producers) {
				t.Errorf("artists: %+v, %v", set, err)
			}
			raw, err := taglib.ReadTags(p)
			if err != nil {
				t.Fatal(err)
			}
			if raw["COMMENT"] != nil {
				t.Error("old tags are still there")
			}
			if raw[taglib.MusicBrainzTrackID] == nil || raw[taglib.MusicBrainzAlbumID] == nil {
				t.Errorf("MusicBrainz IDs are missing: %v", raw)
			}
			if !bytes.Equal(Cover(p), img) {
				t.Error("the cover isn't the one written")
			}
		})
	}
}

func TestFLACWithCoverFirst(t *testing.T) {
	p := render(t, "a.flac", "-sample_fmt", "s16")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	pic := pictureBlock(cover(t))
	bad := append([]byte("fLaC"), blockPicture, byte(len(pic)>>16), byte(len(pic)>>8), byte(len(pic)))
	bad = append(append(bad, pic...), b[4:]...)
	if err := os.WriteFile(p, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := Read(p); err != nil || got.Title != "old" {
		t.Errorf("read: %+v, %v", got, err)
	}
	if err := Write(p, "flac", full, nil); err != nil {
		t.Fatal(err)
	}
	if b, err = os.ReadFile(p); err != nil || b[4] != blockStreamInfo {
		t.Errorf("the first block is %d, %v", b[4], err)
	}
	if _, err := taglib.ReadTags(p); err != nil {
		t.Errorf("TagLib still can't read it: %v", err)
	}
	set, err := ReadSet(p)
	if err != nil || set.Title != full.Title || set.TrackTotal != 12 || len(set.ArtistIDs) != 2 {
		t.Errorf("tags: %+v, %v", set, err)
	}
}

func TestReadID3(t *testing.T) {
	b := id3(full, nil)
	empty := []byte("WOAF\x00\x00\x00\x00\x00\x00") // TagLib gives up here
	b = append(b[:id3HeaderSize:id3HeaderSize], append(empty, b[id3HeaderSize:]...)...)
	got := readID3(b)
	if got[taglib.Title][0] != full.Title || got[taglib.Artist][0] != full.Artist || got[taglib.TrackNumber][0] != "3/12" {
		t.Errorf("got %v", got)
	}
	for in, want := range map[string]string{"\x00Caf\xe9": "Café", "\x03Café\x00more": "Café", "\x02\x00A\x00B": "AB", "": ""} {
		if s := id3Text([]byte(in)); s != want {
			t.Errorf("id3Text(%q) = %q, want %q", in, s, want)
		}
	}
}

func TestBareMP3(t *testing.T) {
	sound := bytes.Repeat([]byte{0xff, 0xfb, 0x90, 0x00, 1, 2, 3}, 100)
	ape := make([]byte, 32)
	copy(ape, "APETAGEX")
	binary.LittleEndian.PutUint32(ape[12:], 32+5)
	file := append(id3(&Set{Title: "x"}, nil), id3(&Set{Title: "second tag"}, nil)...)
	file = append(file, sound...)
	file = append(file, "items"...)
	file = append(file, ape...)
	file = append(file, append([]byte("TAG"), make([]byte, 125)...)...)
	if got := bareMP3(file); !bytes.Equal(got, sound) {
		t.Errorf("%d bytes are left, want %d", len(got), len(sound))
	}
}

func TestFixLength(t *testing.T) {
	p := render(t, "a.mp3", "-b:a", "128k")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	b = bytes.Clone(bareMP3(b))
	if fixLength(bytes.Clone(b)) {
		t.Error("changed a correct header")
	}
	_, x := xing(b)
	if x == 0 {
		t.Fatal("no Xing header in the test file")
	}
	want := binary.BigEndian.Uint32(b[x+8:])
	binary.BigEndian.PutUint32(b[x+8:], want/2)
	if !fixLength(b) {
		t.Fatal("a wrong length wasn't noticed")
	}
	if got := binary.BigEndian.Uint32(b[x+8:]); got != want {
		t.Errorf("frame count %d, want %d", got, want)
	}
}

func TestNumber(t *testing.T) {
	for in, want := range map[string]int{"3": 3, "03/12": 3, "A2": 2, "": 0, "x": 0} {
		if got := number(in); got != want {
			t.Errorf("number(%q) = %d, want %d", in, got, want)
		}
	}
}
