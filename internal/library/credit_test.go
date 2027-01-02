package library

import (
	"slices"
	"testing"

	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/tags"
)

func by(id, name, main, join string) musicbrainz.Credit {
	return musicbrainz.Credit{Name: name, JoinPhrase: join, Artist: musicbrainz.Artist{ID: id, Name: main}}
}

func TestCredit(t *testing.T) {
	for name, c := range map[string]struct {
		credit    []musicbrainz.Credit
		artist    string
		artists   []string
		producers []string
		ids       []string
	}{
		"one band with an and": {[]musicbrainz.Credit{by("1", "Bo & the Lanterns", "Bo & the Lanterns", "")}, "Bo & the Lanterns", nil, nil, []string{"1"}},
		"two artists":          {[]musicbrainz.Credit{by("1", "Odile", "Odile Marrow", " & "), by("2", "2late", "2late", "")}, "Odile & 2late", []string{"Odile Marrow", "2late"}, nil, []string{"1", "2"}},
		"a producer":           {[]musicbrainz.Credit{by("1", "Odile Marrow", "Odile Marrow", " prod. "), by("2", "Ada & Co", "Ada & Co", "")}, "Odile Marrow", nil, []string{"Ada & Co"}, []string{"1"}},
		"a guest and two producers": {
			[]musicbrainz.Credit{by("1", "Odile Marrow", "Odile Marrow", " feat. "), by("2", "Bo Lind", "Bo Lind", " prod. by "), by("3", "Ada", "Ada", " & "), by("4", "Kit", "Kit", "")},
			"Odile Marrow feat. Bo Lind", []string{"Odile Marrow", "Bo Lind"}, []string{"Ada", "Kit"}, []string{"1", "2"},
		},
		"a name in another script": {[]musicbrainz.Credit{by("1", "Hoshi", "星", " & "), by("2", "Kit", "Kit", "")}, "Hoshi & Kit", []string{"Hoshi", "Kit"}, nil, []string{"1", "2"}},
		"an ornament":              {[]musicbrainz.Credit{by("1", "Kay-O", "KAŸ-O", " & "), by("2", "Kit", "Kit", "")}, "Kay-O & Kit", []string{"Kay-O", "Kit"}, nil, []string{"1", "2"}},
		"nobody":                   {nil, "", nil, nil, nil},
	} {
		var s tags.Set
		Credit(&s, c.credit)
		if s.Artist != c.artist || !slices.Equal(s.Artists, c.artists) || !slices.Equal(s.Producers, c.producers) || !slices.Equal(s.ArtistIDs, c.ids) {
			t.Errorf("%s: %+v", name, s)
		}
	}
}
