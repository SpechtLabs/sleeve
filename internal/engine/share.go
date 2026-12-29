package engine

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/store"
)

const (
	// shareAfter leaves time to undo an answer. AcoustID has no way to take a
	// match back.
	shareAfter = 24 * time.Hour
	shareBreak = time.Hour // after AcoustID didn't answer
	shareBatch = 20
	shareOff   = 7.0 // seconds that a file and its recording may differ in length
	sameSound  = 0.9 // score from which AcoustID is sure
)

// chosen is a recording that a person chose for a file.
type chosen struct {
	row       *store.File
	file      *music.File
	recording string
	length    int  // of the recording in ms, 0 if unknown
	direct    bool // the person chose the recording itself, not a whole release
}

// Shares says whether matches made by hand go to AcoustID.
func (e *Engine) Shares() bool { return e.cfg.Share }

// share queues matches for AcoustID, except for those that could be wrong and
// those it knows already. The answer itself is done at this point, so a problem
// here is only logged.
func (e *Engine) share(ctx context.Context, cs ...chosen) {
	if !e.cfg.Share {
		return
	}
	for _, c := range cs {
		if !e.worthSharing(ctx, &c) {
			continue
		}
		if err := e.DB.AddShare(ctx, &store.Share{FileID: c.row.ID, SHA256: c.file.SHA256, Recording: c.recording, Due: time.Now().Add(shareAfter).Unix()}); err != nil {
			e.Log.WarnContext(ctx, "can't queue a match for AcoustID", slog.Any("error", err))
		}
	}
}

func (e *Engine) worthSharing(ctx context.Context, c *chosen) bool {
	f := c.file
	if c.recording == "" || f.Fingerprint == "" || f.Damaged() || f.Error != "" {
		return false
	}
	if c.length > 0 && math.Abs(f.Duration-float64(c.length)/1000) > shareOff {
		return false
	}
	hits, err := e.AcoustID.Lookup(ctx, f) // remembered from when the file arrived
	if err != nil {
		return false
	}
	sure := func(h acoustid.Hit) bool { return h.Score >= sameSound }
	if slices.ContainsFunc(hits, func(h acoustid.Hit) bool { return sure(h) && h.ID == c.recording }) {
		return false // it knows
	}
	// Whoever picks a release doesn't look at every song. If AcoustID is sure
	// that one of them is something else, that one stays here.
	return c.direct || !slices.ContainsFunc(hits, sure)
}

// sendShares passes on the matches whose time has come.
func (e *Engine) sendShares(ctx context.Context) error {
	if !e.cfg.Share || time.Now().Before(e.nextShare) {
		return nil
	}
	xs, err := e.DB.TakeShares(ctx, time.Now(), shareBatch)
	if err != nil || len(xs) == 0 {
		return err
	}
	var ids []int64
	var ms []acoustid.Match
	for _, x := range xs {
		f, err := e.DB.Checked(ctx, x.SHA256)
		if err != nil {
			return err
		}
		if f == nil || f.Fingerprint == "" {
			if err := e.DB.SettleShares(ctx, store.ShareRefused, "the fingerprint is gone", x.FileID); err != nil {
				return err
			}
			continue
		}
		ids = append(ids, x.FileID)
		ms = append(ms, acoustid.Match{Fingerprint: f.Fingerprint, Duration: f.Duration, Codec: f.Codec, Bitrate: f.Bitrate, Recording: x.Recording})
	}
	if len(ms) == 0 {
		return nil
	}
	err = e.AcoustID.Submit(ctx, ms)
	switch {
	case err == nil:
		e.Log.InfoContext(ctx, "shared matches with AcoustID", slog.Int("songs", len(ids)))
		defer e.Events.Send(Event{Kind: eventLibrary}) // the history shows it
		return e.DB.SettleShares(ctx, store.ShareSent, "", ids...)
	case ctx.Err() != nil:
		return ctx.Err() // taken again after the restart
	case errors.Is(err, music.ErrUnreachable) || errors.Is(err, acoustid.ErrKey):
		e.nextShare = time.Now().Add(shareBreak)
		e.Log.WarnContext(ctx, "matches for AcoustID wait", slog.Int("songs", len(ids)), slog.Any("error", err))
		return e.DB.SettleShares(ctx, store.ShareWaiting, "", ids...)
	case len(ms) == 1:
		return e.DB.SettleShares(ctx, store.ShareRefused, err.Error(), ids...)
	}
	// It didn't like one of them and doesn't say which.
	for i := range ms {
		if err = e.AcoustID.Submit(ctx, ms[i:i+1]); ctx.Err() != nil {
			return ctx.Err()
		}
		state, note := store.ShareSent, ""
		if errors.Is(err, music.ErrUnreachable) || errors.Is(err, acoustid.ErrKey) {
			e.nextShare = time.Now().Add(shareBreak)
			return e.DB.SettleShares(ctx, store.ShareWaiting, "", ids[i:]...)
		} else if err != nil {
			state, note = store.ShareRefused, err.Error()
		}
		if err := e.DB.SettleShares(ctx, state, note, ids[i]); err != nil {
			return err
		}
	}
	return nil
}
