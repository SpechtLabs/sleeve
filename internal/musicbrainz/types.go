package musicbrainz

import "strings"

// Release is one pressing of an album.
type Release struct {
	ReleaseGroup   ReleaseGroup `json:"release-group"`
	ID             string       `json:"id"`
	Title          string       `json:"title"`
	Status         string       `json:"status"`
	Disambiguation string       `json:"disambiguation"`
	Date           string       `json:"date"`
	Country        string       `json:"country"`
	ArtistCredit   []Credit     `json:"artist-credit"`
	Media          []Medium     `json:"media"`
	Score          int          `json:"score"`
}

// ReleaseGroup is the album that all its pressings share.
type ReleaseGroup struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	FirstReleaseDate string `json:"first-release-date"`
	PrimaryType      string `json:"primary-type"`
	// SecondaryTypes are words such as Live, Compilation or Remix.
	SecondaryTypes []string `json:"secondary-types"`
}

// Credit is one name in an artist credit, with the words that follow it.
type Credit struct {
	Artist     Artist `json:"artist"`
	Name       string `json:"name"`
	JoinPhrase string `json:"joinphrase"`
}

// Artist is a person or a band.
type Artist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Medium is one disc of a release.
type Medium struct {
	Format     string  `json:"format"`
	Tracks     []Track `json:"tracks"`
	Discs      []Disc  `json:"discs"`
	Position   int     `json:"position"`
	TrackCount int     `json:"track-count"`
}

// Track is a recording at its place on a medium.
type Track struct {
	Recording    Recording `json:"recording"`
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	ArtistCredit []Credit  `json:"artist-credit"`
	Position     int       `json:"position"`
	Length       int       `json:"length"` // ms
}

// Recording is one performance, wherever it was released.
type Recording struct {
	ID               string    `json:"id"`
	Title            string    `json:"title"`
	Disambiguation   string    `json:"disambiguation"`
	FirstReleaseDate string    `json:"first-release-date"`
	ArtistCredit     []Credit  `json:"artist-credit"`
	Releases         []Release `json:"releases"`
	Length           int       `json:"length"` // ms
}

// Disc is the table of contents of a CD, in sectors.
type Disc struct {
	Offsets []int `json:"offsets"`
	Sectors int   `json:"sectors"`
}

// CreditName joins an artist credit the way it's printed.
func CreditName(ac []Credit) string {
	var b strings.Builder
	for _, c := range ac {
		b.WriteString(c.Name)
		b.WriteString(c.JoinPhrase)
	}
	return b.String()
}
