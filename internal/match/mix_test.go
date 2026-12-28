package match

import (
	"testing"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
)

// A single has one song in several mixes, and AcoustID knows every file as
// every mix. Only the name can tell them apart.
func TestMixesOfOneSong(t *testing.T) {
	med := &musicbrainz.Medium{Position: 1}
	var hits []acoustid.Hit
	for i, name := range []string{"Paper Boats", "Paper Boats (Bully Mix)", "Paper Boats (Harbor 65 Extended Mix)", "Lanterns"} {
		x := musicbrainz.Track{Position: i + 1, Title: name, Length: 260_000}
		x.Recording.ID = name
		med.Tracks = append(med.Tracks, x)
		hits = append(hits, acoustid.Hit{ID: name, Score: 1, Duration: 260})
	}
	for title, want := range map[string]string{
		"Paper Boats":                          "Paper Boats",
		"Paper Boats (The Bully Remix)":        "Paper Boats (Bully Mix)",
		"Paper Boats (Harbor 65 Mix)":          "",
		"Paper Boats (Northern Pines Version)": "",
		"Lanterns (EP Version)":                "Lanterns", // there's only one
	} {
		f := &music.File{SHA256: "x", Duration: 260}
		f.Tags.Title = title
		m := &Matcher{Hits: map[string][]acoustid.Hit{"x": hits}}
		got := ""
		if fit := m.disc([]*music.File{f}, nil, med).fits[0]; fit != nil && fit.OK {
			got = fit.Track.Title
		}
		if got != want {
			t.Errorf("%q became %q, want %q", title, got, want)
		}
	}
}
