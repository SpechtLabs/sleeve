package audio

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/spechtlabs/sleeve/internal/music"
)

// make renders a test tone or noise with ffmpeg.
func render(t *testing.T, name string, args ...string) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("ffmpeg isn't installed")
		}
		t.Skip("ffmpeg isn't installed")
	}
	p := filepath.Join(t.TempDir(), name)
	out, err := exec.Command("ffmpeg", append(append([]string{"-nostdin", "-v", "error"}, args...), p)...).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}
	return p
}

var noise = []string{"-f", "lavfi", "-i", "anoisesrc=r=44100:a=0.3:d=20:s=7", "-ac", "2"}

func check(t *testing.T, p string) *music.File {
	t.Helper()
	f, err := Check(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestCheckFLAC(t *testing.T) {
	f := check(t, render(t, "a.flac", append(slices.Clone(noise), "-sample_fmt", "s16")...))
	if f.Codec != "flac" || f.Bits != 16 || f.Rate != 44100 || f.Channels != 2 || f.Samples != 20*44100 {
		t.Errorf("wrong facts: %+v", f)
	}
	if len(f.Flags) != 0 {
		t.Errorf("a healthy file has flags %v (%s), cut-off %.1f kHz %.1f dB", f.Flags, f.Error, f.CutKHz, f.CutDB)
	}
}

func TestCheckFindsMP3InsideFLAC(t *testing.T) {
	mp3 := render(t, "a.mp3", append(slices.Clone(noise), "-b:a", "128k")...)
	f := check(t, render(t, "b.flac", "-i", mp3, "-sample_fmt", "s16"))
	if !f.Has(music.FlagLossyOrigin) {
		t.Errorf("not noticed: cut-off %.1f kHz %.1f dB", f.CutKHz, f.CutDB)
	}
}

func TestCheckFindsWrongMD5(t *testing.T) {
	p := render(t, "a.flac", append(slices.Clone(noise), "-sample_fmt", "s16")...)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	b[30] ^= 0xff
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if f := check(t, p); !f.Has(music.FlagWrongMD5) || !f.Damaged() {
		t.Errorf("flags %v", f.Flags)
	}
}

func TestCheckFindsHole(t *testing.T) {
	p := render(t, "a.mp3", append(slices.Clone(noise), "-b:a", "320k")...)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	clear(b[len(b)/3 : len(b)/3+200_000])
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if f := check(t, p); !f.Has(music.FlagHole) {
		t.Errorf("flags %v, header %.1f s, audio %.1f s", f.Flags, f.HeaderSecs, f.Duration)
	}
}

func TestNoAudio(t *testing.T) {
	p := filepath.Join(t.TempDir(), "letter.txt")
	if err := os.WriteFile(p, []byte("dear diary"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(context.Background(), p); err == nil {
		t.Error("a text file passed as audio")
	}
}

func TestFingerprint(t *testing.T) {
	if _, err := exec.LookPath("fpcalc"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("fpcalc isn't installed")
		}
		t.Skip("fpcalc isn't installed")
	}
	// Two melodies: a new note every half second, chosen by different rules.
	tune := func(rule string) []string {
		return []string{"-f", "lavfi", "-i", "aevalsrc=0.4*sin(2*PI*t*220*pow(2\\,mod(floor(t*2)*" + rule + "\\,12)/12)):s=44100:d=30", "-sample_fmt", "s16"}
	}
	a := check(t, render(t, "a.flac", tune("5")...))
	b := check(t, render(t, "b.mp3", "-i", a.Disk, "-b:a", "192k"))
	c := check(t, render(t, "c.flac", tune("7+floor(t/3)*4")...))
	for _, f := range []*music.File{a, b, c} {
		if err := Fingerprint(context.Background(), f); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := exec.Command("fpcalc", "-json", a.Disk).Output()
	if err != nil {
		t.Fatal(err)
	}
	var want struct{ Fingerprint string }
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if a.Fingerprint != want.Fingerprint {
		t.Errorf("compressed fingerprint differs from fpcalc's:\n%.60s\n%.60s", a.Fingerprint, want.Fingerprint)
	}
	if s := SameAudio(a.Raw, b.Raw); s < 0.9 {
		t.Errorf("FLAC and its MP3 are only %.2f alike", s)
	}
	if s := SameAudio(a.Raw, c.Raw); s > 0.8 {
		t.Errorf("different audio is %.2f alike", s)
	}
}
