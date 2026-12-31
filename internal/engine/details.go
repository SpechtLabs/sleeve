package engine

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/spechtlabs/sleeve/internal/acousticbrainz"
	"github.com/spechtlabs/sleeve/internal/listenbrainz"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

const (
	genreKey = "listenbrainz/"
	soundKey = "acousticbrainz/"

	// sureMood is how sure AcousticBrainz has to be of a mood. At 0.8 it still
	// calls Master of Puppets relaxed.
	sureMood = 0.9
	sureSad  = 0.8 // it's never surer of this one, and right

	enough    = 2  // votes that make a genre more than one person's opinion
	slowest   = 40 // songs outside of these were measured wrong
	fastest   = 220
	quickLook = 10 * time.Second // how long a drop waits for a genre
	tellEvery = 10               // requests between two updates of the page
)

// detailPauses are the breaks while a service doesn't answer.
var detailPauses = []time.Duration{5 * time.Minute, 30 * time.Minute, 2 * time.Hour}

// opposites can't both be true. If the archive says so, it doesn't know.
var opposites = [][2]string{{"aggressive", "relaxed"}, {"happy", "sad"}}

// Details is what sleeve found out about a song and what its file doesn't say.
type Details struct {
	Genre string   `json:"genre,omitempty"`
	Moods []string `json:"moods,omitempty"`
	BPM   int      `json:"bpm,omitempty"`
}

func (d *Details) empty() bool { return d.Genre == "" && d.BPM == 0 && len(d.Moods) == 0 }

// Lookup counts the songs whose details sleeve has looked up.
type Lookup struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// memory is everything that the services said so far, by recording.
type memory struct {
	genres map[string]listenbrainz.Genres
	sounds map[string]acousticbrainz.Sound
}

func (e *Engine) remembered(ctx context.Context) (*memory, error) {
	m := &memory{genres: map[string]listenbrainz.Genres{}, sounds: map[string]acousticbrainz.Sound{}}
	genres, err := e.DB.Answers(ctx, genreKey)
	if err != nil {
		return nil, err
	}
	for id, body := range genres {
		var g listenbrainz.Genres
		if json.Unmarshal(body, &g) == nil { // it's asked for again if it can't be read
			m.genres[id] = g
		}
	}
	sounds, err := e.DB.Answers(ctx, soundKey)
	if err != nil {
		return nil, err
	}
	for id, body := range sounds {
		var s acousticbrainz.Sound
		if json.Unmarshal(body, &s) == nil {
			m.sounds[id] = s
		}
	}
	return m, nil
}

// details returns what each song of the library lacks and sleeve knows.
func (e *Engine) details(ctx context.Context, all []*store.Track) (map[string]*Details, error) {
	if !e.cfg.Details {
		return nil, nil
	}
	m, err := e.remembered(ctx)
	if err != nil {
		return nil, err
	}
	spelled, mates := spellings(all), map[string]string{}
	for dir, count := range genresByAlbum(all) {
		mates[dir] = commonest(count)
	}
	out := map[string]*Details{}
	for _, t := range all {
		if d := m.missing(&t.Tags, mates[t.Dir], spelled); !d.empty() {
			out[t.Path] = d
		}
	}
	return out, nil
}

// missing says what a song could get. A tag that it has is never touched, and
// an album stays with the genre that its other songs have.
func (m *memory) missing(s *tags.Set, mates string, spelled map[string]string) *Details {
	d := &Details{}
	if s.Genre == "" {
		if d.Genre = mates; d.Genre == "" {
			d.Genre = writeGenre(genreOf(m.genres[s.Recording]), spelled)
		}
	}
	sound := m.sounds[s.Recording]
	if s.BPM == 0 && sound.BPM >= slowest && sound.BPM <= fastest {
		d.BPM = int(math.Round(sound.BPM))
	}
	if len(s.Moods) == 0 {
		d.Moods = moodsOf(sound.Moods)
	}
	return d
}

func (d *Details) into(s *tags.Set) {
	if d.Genre != "" {
		s.Genre = d.Genre
	}
	if d.BPM != 0 {
		s.BPM = d.BPM
	}
	if len(d.Moods) > 0 {
		s.Moods = d.Moods
	}
}

func moodsOf(sure map[string]float64) []string {
	var out []string
	for mood, p := range sure {
		if p >= sureMood || mood == "sad" && p >= sureSad {
			out = append(out, mood)
		}
	}
	for _, pair := range opposites {
		if slices.Contains(out, pair[0]) && slices.Contains(out, pair[1]) {
			out = slices.DeleteFunc(out, func(m string) bool { return m == pair[0] || m == pair[1] })
		}
	}
	// It hears a beat as dancing, and finds joy in the saddest songs.
	aggressive := slices.Contains(out, "aggressive")
	out = slices.DeleteFunc(out, func(m string) bool {
		return m == "happy" || aggressive && (m == "danceable" || m == "party")
	})
	slices.Sort(out)
	return out
}

// genreOf picks one genre. Albums get far more votes than songs, and one genre
// for a whole album is what people expect.
func genreOf(g listenbrainz.Genres) string {
	lists := [][]listenbrainz.Genre{g.Album, g.Song, g.Artist}
	for _, least := range []int{enough, 1} {
		for _, list := range lists {
			var best listenbrainz.Genre
			for _, x := range list {
				if x.Votes < least || x.Name == "non-music" {
					continue
				}
				// Of two equals, the longer name says more: "alternative rock" over "rock".
				if x.Votes > best.Votes || x.Votes == best.Votes && (len(x.Name) > len(best.Name) || len(x.Name) == len(best.Name) && x.Name < best.Name) {
					best = x
				}
			}
			if best.Name != "" {
				return best.Name
			}
		}
	}
	return ""
}

func genresByAlbum(all []*store.Track) map[string]map[string]int {
	out := map[string]map[string]int{}
	for _, t := range all {
		if t.Tags.Genre == "" || t.Tags.Single() {
			continue
		}
		if out[t.Dir] == nil {
			out[t.Dir] = map[string]int{}
		}
		out[t.Dir][t.Tags.Genre]++
	}
	return out
}

// spellings returns how the library writes its genres.
func spellings(all []*store.Track) map[string]string {
	count := map[string]map[string]int{}
	for _, t := range all {
		if g := t.Tags.Genre; g != "" {
			k := plainGenre(g)
			if count[k] == nil {
				count[k] = map[string]int{}
			}
			count[k][g]++
		}
	}
	out := make(map[string]string, len(count))
	for k, c := range count {
		out[k] = commonest(c)
	}
	return out
}

func plainGenre(g string) string {
	return strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(g))
}

// shortGenres are written in capitals.
var shortGenres = []string{"aor", "ebm", "edm", "idm", "r&b", "uk"}

// writeGenre writes a genre the way the library does, or else with capitals.
func writeGenre(genre string, known map[string]string) string {
	if g := known[plainGenre(genre)]; g != "" {
		return g
	}
	words := strings.Fields(genre)
	for i, w := range words {
		if slices.Contains(shortGenres, w) {
			words[i] = strings.ToUpper(w)
			continue
		}
		r, n := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[n:]
	}
	return strings.Join(words, " ")
}

// WriteDetails writes what sleeve found out into the files of these songs. Tags
// that a song has stay as they are.
func (e *Engine) WriteDetails(ctx context.Context, songs []string) (*Effect, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	all, err := e.DB.Library(ctx)
	if err != nil {
		return nil, err
	}
	found, err := e.details(ctx, all)
	if err != nil {
		return nil, err
	}
	want := make(map[string]bool, len(songs))
	for _, p := range songs {
		want[p] = true
	}
	var rs []*rewrite
	for _, t := range all {
		if d := found[t.Path]; d != nil && want[t.Path] {
			set := t.Tags
			d.into(&set)
			rs = append(rs, &rewrite{track: t, set: &set, to: t.Path})
		}
	}
	return e.edit(ctx, rs, nil, nil, false)
}

// detailsFor completes songs on their way into the library. It asks only for a
// genre, because that's quick; the rest has to be known already.
func (e *Engine) detailsFor(ctx context.Context, items []*item) error {
	if !e.cfg.Details {
		return nil
	}
	var ask []string
	for _, it := range items {
		if id := it.set.Recording; it.set.Genre == "" && id != "" && !slices.Contains(ask, id) {
			if _, ok, err := e.DB.Answer(ctx, genreKey+id); err != nil {
				return err
			} else if !ok {
				ask = append(ask, id)
			}
		}
	}
	quick, stop := context.WithTimeout(ctx, quickLook)
	defer stop()
	for batch := range slices.Chunk(ask, listenbrainz.Batch) {
		if err := e.askGenres(quick, batch); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			e.Log.InfoContext(ctx, "no genre for now", slog.Any("error", err))
			break // the songs go in without one, and it's looked up later
		}
	}
	all, err := e.DB.Library(ctx)
	if err != nil {
		return err
	}
	m, err := e.remembered(ctx)
	if err != nil {
		return err
	}
	spelled := spellings(all)
	album := map[string]int{}
	for _, it := range items {
		d := m.missing(it.set, "", spelled)
		if d.Genre != "" {
			album[d.Genre]++
		}
		d.into(it.set)
	}
	if !items[0].set.Single() && len(album) > 1 { // one genre for an album
		for _, it := range items {
			if album[it.set.Genre] > 0 {
				it.set.Genre = commonest(album)
			}
		}
	}
	return nil
}

func (e *Engine) askGenres(ctx context.Context, ids []string) error {
	got, err := e.Genres.Genres(ctx, ids)
	if err != nil {
		return err
	}
	return remember(ctx, e.DB, genreKey, got)
}

func (e *Engine) askSounds(ctx context.Context, ids []string) error {
	got, err := e.Sounds.Sounds(ctx, ids)
	if err != nil {
		return err
	}
	return remember(ctx, e.DB, soundKey, got)
}

func remember[T any](ctx context.Context, db *store.Store, prefix string, got map[string]T) error {
	for id, x := range got {
		body, err := json.Marshal(x)
		if err != nil {
			return err
		}
		if err := db.SaveAnswer(ctx, prefix+id, body); err != nil {
			return err
		}
	}
	return nil
}

// Lookup says how far sleeve is with looking up details, or nothing if it
// doesn't do that.
func (e *Engine) Lookup() *Lookup { return e.lookup.Load() }

// WatchDetails looks up the details of every song, once. It takes its time:
// nobody waits for it, and no file changes.
func (e *Engine) WatchDetails(ctx context.Context) error {
	if !e.cfg.Details {
		return nil
	}
	events, stop := e.Events.Listen()
	defer stop()
	for fails := 0; ; {
		err := e.lookUp(ctx)
		if ctx.Err() != nil {
			return nil
		}
		var again <-chan time.Time
		if err != nil {
			wait := detailPauses[min(fails, len(detailPauses)-1)]
			fails++
			again = time.After(wait)
			e.Log.WarnContext(ctx, "looking up genre, tempo and mood is paused", slog.Duration("next_try_in", wait), slog.Any("error", err))
			if !errors.Is(err, music.ErrUnreachable) {
				e.Log.ErrorContext(ctx, "looking up genre, tempo and mood failed", slog.Any("error", err))
			}
		} else {
			fails = 0
		}
		for waiting := true; waiting; {
			select {
			case <-ctx.Done():
				return nil
			case <-again:
				waiting = false
			case x := <-events:
				waiting = err != nil || x.Kind != eventLibrary // while a service is down, new songs don't help
			}
		}
	}
}

// lookUp asks for everything that isn't known yet. If one service is down, the
// other one still answers.
func (e *Engine) lookUp(ctx context.Context) error {
	all, err := e.DB.Library(ctx)
	if err != nil {
		return err
	}
	m, err := e.remembered(ctx)
	if err != nil {
		return err
	}
	seen := map[string]bool{"": true}
	var genres, sounds []string
	for _, t := range all {
		id := t.Tags.Recording
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, ok := m.genres[id]; !ok {
			genres = append(genres, id)
		}
		if _, ok := m.sounds[id]; !ok {
			sounds = append(sounds, id)
		}
	}
	total := len(seen) - 1
	e.lookup.Store(&Lookup{Done: total - len(sounds), Total: total})
	if len(genres)+len(sounds) == 0 {
		return nil
	}
	var errs []error
	n := 0
	tell := func(done int) {
		e.lookup.Store(&Lookup{Done: done, Total: total})
		if n++; n%tellEvery == 0 {
			e.Events.Send(Event{Kind: eventDetails})
		}
	}
	for batch := range slices.Chunk(genres, listenbrainz.Batch) {
		if err := e.askGenres(ctx, batch); err != nil {
			errs = append(errs, err)
			break
		}
	}
	done := total - len(sounds)
	for batch := range slices.Chunk(sounds, acousticbrainz.Batch) {
		if err := e.askSounds(ctx, batch); err != nil {
			errs = append(errs, err)
			break
		}
		done += len(batch)
		tell(done)
	}
	e.Events.Send(Event{Kind: eventDetails})
	if err := errors.Join(errs...); err != nil {
		return err
	}
	e.Log.InfoContext(ctx, "looked up genre, tempo and mood", slog.Int("songs", total))
	return nil
}

func commonest(count map[string]int) string {
	best := ""
	for v, n := range count {
		if n > count[best] || n == count[best] && (best == "" || v < best) {
			best = v
		}
	}
	return best
}
