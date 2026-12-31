package audio

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/spechtlabs/sleeve/internal/music"
)

func TestSpeech(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg isn't installed")
	}
	for name, c := range map[string]struct {
		sound        string
		talking, all int
	}{
		"words with pauses": {`if(lt(mod(t\,0.6)\,0.3)\,if(lt(mod(t\,0.3)\,0.17)\,0.5*sin(2*PI*t*150)\,0.3*(random(0)-0.5))\,0)`, 2, 2},
		"a tone":            {`0.5*sin(2*PI*t*440)`, 0, 2},
		"a beat":            {`if(lt(mod(t\,0.6)\,0.3)\,0.5*sin(2*PI*t*440)\,0.4*sin(2*PI*t*330))`, 0, 2},
		"silence":           {`0`, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "a.wav")
			if out, err := exec.CommandContext(t.Context(), "ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "aevalsrc='"+c.sound+"':s=16000:d=70", p).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			talking, all, err := Speech(t.Context(), &music.File{Disk: p, Duration: 70})
			if err != nil || talking != c.talking || all != c.all {
				t.Errorf("%d of %d, %v", talking, all, err)
			}
		})
	}
	if _, _, err := Speech(t.Context(), &music.File{Disk: "/nowhere.mp3", Duration: 70}); err == nil {
		t.Error("it heard a file that isn't there")
	}
}
