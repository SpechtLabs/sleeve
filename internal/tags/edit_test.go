package tags

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"go.senan.xyz/taglib"
)

func sound(t *testing.T, name string, args ...string) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg isn't installed")
	}
	p := filepath.Join(t.TempDir(), name)
	args = append(append([]string{"-nostdin", "-v", "error", "-f", "lavfi", "-i", "sine=d=2:r=48000"}, args...), p)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg can't make this file: %s", out)
	}
	return p
}

// An edit changes what a set stands for and nothing else.
func TestEditLeavesOtherTagsAlone(t *testing.T) {
	img := cover(t)
	for _, k := range []struct{ name, codec string }{{"a.flac", "flac"}, {"a.mp3", "mp3"}, {"a.opus", "opus"}, {"a.m4a", "aac"}} {
		t.Run(k.name, func(t *testing.T) {
			p := sound(t, k.name)
			if err := Write(p, k.codec, full, img); err != nil {
				t.Fatal(err)
			}
			if k.codec == "mp3" {
				b, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				more := []frame{
					{id: "TCOM", body: append([]byte{1}, utf16le("Ida Quill")...)},
					{id: "USLT", body: append([]byte("\x01eng"), twoTexts("", "La la la")...)},
				}
				if err := os.WriteFile(p, append(id3(full, img, more...), bareMP3(b)...), 0o600); err != nil {
					t.Fatal(err)
				}
			} else if err := taglib.WriteTags(p, map[string][]string{taglib.Composer: {"Ida Quill"}, taglib.Lyrics: {"La la la"}}, 0); err != nil {
				t.Fatal(err)
			}

			next := *full
			next.Title, next.Genre, next.Track = "Another name", "", 9
			if err := Edit(p, k.codec, &next, Picture{}); err != nil {
				t.Fatal(err)
			}
			got, err := ReadSet(p)
			if err != nil || !reflect.DeepEqual(got, &next) {
				t.Errorf("tags:\n got %+v\nwant %+v %v", got, &next, err)
			}
			raw, err := taglib.ReadTags(p)
			if err != nil || !reflect.DeepEqual(raw[taglib.Composer], []string{"Ida Quill"}) || !reflect.DeepEqual(raw[taglib.Lyrics], []string{"La la la"}) {
				t.Errorf("composer %q, lyrics %q, %v", raw[taglib.Composer], raw[taglib.Lyrics], err)
			}
			if !bytes.Equal(Cover(p), img) {
				t.Error("the cover changed")
			}
			if has, err := HasPicture(p); err != nil || !has {
				t.Errorf("no picture: %v", err)
			}

			if err := Edit(p, k.codec, &next, Picture{Change: true}); err != nil {
				t.Fatal(err)
			}
			if has, err := HasPicture(p); err != nil || has || Cover(p) != nil {
				t.Errorf("the cover is still there: %v", err)
			}
			if err := Edit(p, k.codec, full, Picture{Change: true, Cover: img}); err != nil {
				t.Fatal(err)
			}
			if got, err := ReadSet(p); err != nil || !reflect.DeepEqual(got, full) || !bytes.Equal(Cover(p), img) {
				t.Errorf("not back to where it was: %+v %v", got, err)
			}
		})
	}
}

// Tags of version 2.4 have other sizes and another encoding.
func TestEditReadsNewerID3(t *testing.T) {
	var body bytes.Buffer
	add := func(id string, flags byte, b string) {
		n := len(b)
		body.WriteString(id)
		body.Write([]byte{byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f), 0, flags})
		body.WriteString(b)
	}
	add("TIT2", 0, "\x03Old")
	add("TCOM", 0, "\x03Zoë\x00Ida")
	add("TXXX", 0, "\x03MusicBrainz Album Id\x00gone")
	add("TXXX", 0, "\x03Farbe\x00Grün")
	add("COMM", 0, "\x03eng\x00Für dich")
	add("TSRC", frameLength, "\x00\x00\x00\x04\x00120")
	add("PRIV", frameOpaque, "secret")
	add("APIC", 0, "\x03image/jpeg\x00\x03\x00picture")
	n := body.Len()
	b := append([]byte{'I', 'D', '3', 4, 0, 0, byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}, body.Bytes()...)
	got := map[string]string{}
	for _, f := range keptFrames(b, true) {
		if f.id == "COMM" {
			f.body = append([]byte{f.body[0]}, f.body[4:]...)
		}
		got[f.id] = id3Texts(f.body)
	}
	want := map[string]string{"TCOM": "Zoë/Ida", "TXXX": "Farbe\x00Grün", "COMM": "\x00Für dich", "TSRC": "120", "APIC": "image/jpeg\x00\x03\x00picture"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
	if len(keptFrames(b, false)) != len(want)-1 {
		t.Error("the picture stayed")
	}
	binary.BigEndian.PutUint32(b[14:], 0x7f7f7f7f) // a size beyond the end
	if left := keptFrames(b, true); len(left) != 0 {
		t.Errorf("a broken tag gave %v", left)
	}
}
