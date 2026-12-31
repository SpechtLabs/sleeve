package text

import (
	"math"
	"testing"
)

func TestKey(t *testing.T) {
	for in, want := range map[string]string{
		"blink\u2010182": "blink182", "Don’t Stop!": "dontstop", "Björk": "bjork", "…": "", "東京": "東京",
	} {
		if got := Key(in); got != want {
			t.Errorf("Key(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSimilarity(t *testing.T) {
	tests := []struct {
		a, b string
		want float64
	}{
		{"Song (feat. Someone)", "Song", 1},
		{"The Song", "The Song (2009 remaster)", 1},
		{"abcd", "bcde", 0.75},
		{"東京", "大阪", 0},
		{"...", "!!!", 0},
		{"", "", 0},
		{"Alpha", "Omega", 0.2},
	}
	for _, tt := range tests {
		if got := Similarity(tt.a, tt.b); math.Abs(got-tt.want) > 0.001 {
			t.Errorf("Similarity(%q, %q) = %.3f, want %.3f", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestSameVersion(t *testing.T) {
	tests := []struct {
		a, b   string
		ignore []string
		want   bool
	}{
		{a: "Song", b: "Song (live in Oslo)", want: false},
		{a: "Song (Live)", b: "Song (live in Oslo)", want: true},
		{a: "Song (Original Mix)", b: "Song", want: true},
		{a: "Song (Radio Edit)", b: "Song", ignore: []string{"edit"}, want: true},
		{a: "Alive", b: "Alive", want: true},
	}
	for _, tt := range tests {
		if got := SameVersion(tt.a, tt.b, tt.ignore...); got != tt.want {
			t.Errorf("SameVersion(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestSameMix(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"Song", "Song", true},
		{"Song", "Song (Album Version)", true},
		{"Song", "Song (Radio Edit)", true}, // the length tells these apart
		{"Song (The K.M.F.D.M. Mix)", "Song (KMFDM remix)", true},
		{"Song - Harbor Lights Remix", "Song (Harbor Light mix)", true},
		{"Song", "Song (Bully Mix)", false},
		{"Song (The Harbor Lights Version)", "Song", false},
		{"Song (Harbor 65 Mix)", "Song (Harbor 65 Extended Mix)", false},
		{"Song (Bully Mix)", "Song (Harbor Lights Mix)", false},
		{"Remix My Heart", "Remix My Heart", true},
	}
	for _, tt := range tests {
		if got := SameMix(tt.a, tt.b); got != tt.want {
			t.Errorf("SameMix(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
		if got := SameMix(tt.b, tt.a); got != tt.want {
			t.Errorf("SameMix(%q, %q) = %v, want %v", tt.b, tt.a, got, tt.want)
		}
	}
}

func TestRepair(t *testing.T) {
	for in, want := range map[string]string{
		"PhÃ¤nomen der SchrÃ¤ge": "Phänomen der Schräge", "Phänomen": "Phänomen", "Plain": "Plain", "東京": "東京", "café": "café",
	} {
		if got := Repair(in); got != want {
			t.Errorf("Repair(%q) = %q, want %q", in, got, want)
		}
	}
}
