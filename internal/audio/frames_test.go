package audio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSameFrames(t *testing.T) {
	music := "\xff\xfb\xb2\x00" + strings.Repeat("music", 50)
	id3 := func(n int) string {
		return "ID3\x03\x00\x00\x00\x00" + string([]byte{byte(n >> 7), byte(n & 127)}) + strings.Repeat("x", n)
	}
	footer := "ID3\x04\x00\x10\x00\x00\x00\x05" + "abcde" + "3DI\x04\x00\x10\x00\x00\x00\x05"
	v1 := "TAG" + strings.Repeat("y", 125)
	ape := func(flags byte, head string) string {
		return head + "item!" + "APETAGEX\xd0\x07\x00\x00" + "\x25\x00\x00\x00" + "\x01\x00\x00\x00" + "\x00\x00\x00" + string([]byte{flags}) + strings.Repeat("\x00", 8)
	}
	for name, c := range map[string]struct {
		a, b string
		want bool
	}{
		"a smaller tag":       {id3(900) + music, id3(20) + music, true},
		"none at all":         {id3(900) + music + v1, music, true},
		"a footer":            {footer + music, music, true},
		"two in a row":        {id3(5) + id3(200) + music, music, true},
		"APE":                 {music + ape(0, "") + v1, music, true},
		"APE with a header":   {music + ape(0x80, "APETAGEX"+strings.Repeat("h", 24)), music, true},
		"another byte":        {id3(900) + music, id3(20) + strings.Replace(music, "music", "mUsic", 1), false},
		"a byte less":         {id3(900) + music, id3(20) + music[:len(music)-1], false},
		"a tag without music": {id3(900)[:100], id3(900)[:100], false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
			for p, s := range map[string]string{a: c.a, b: c.b} {
				if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := SameFrames(a, b); got != c.want || err != nil {
				t.Errorf("got %v, %v", got, err)
			}
			if _, err := SameFrames(a, filepath.Join(dir, "missing")); err == nil {
				t.Error("a missing file is no error")
			}
		})
	}
}
