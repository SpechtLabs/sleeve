package engine

import (
	"context"
	"crypto/rand"
	"log/slog"
	"path"

	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

// newID returns an ID for a song that MusicBrainz has no number for.
func newID() string { return rand.Text() }

// unchanged compares tags without the ID, which can come later.
func unchanged(a, b *tags.Set) bool {
	x, y := *a, *b
	x.ID, y.ID = "", ""
	return sameTags(&x, &y)
}

// GiveIDs writes an ID into every song that has nothing to be known by. Names
// and all other tags stay, so a media server that reads the songs again before
// anybody renames them can follow them from then on. It returns how many songs
// got one.
func (e *Engine) GiveIDs(ctx context.Context) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	all, err := e.DB.Library(ctx)
	if err != nil {
		return 0, err
	}
	var rs []*rewrite
	for _, t := range all {
		if t.Tags.Identity() != "" || path.Ext(t.Path) == ".wma" { // WMA has no place for it
			continue
		}
		set := t.Tags
		set.ID = newID()
		rs = append(rs, &rewrite{track: t, set: &set, to: t.Path})
	}
	if len(rs) == 0 {
		return 0, nil
	}
	c := &store.Change{
		Kind: KindNumbered, Title: titleOf(rs), Dir: path.Dir(rs[0].to),
		Evidence: []string{"Got a permanent ID, so that Navidrome keeps them in playlists when you rename them"},
	}
	if err := e.rewrite(ctx, c, rs); err != nil {
		return 0, err
	}
	e.Log.InfoContext(ctx, "gave songs a permanent ID", slog.Int("songs", len(rs)))
	return len(rs), nil
}
