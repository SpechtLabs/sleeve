package cli

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/cover"
	"github.com/spechtlabs/sleeve/internal/engine"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
)

// neutralAgent says what kind of program asks, and nothing about who runs it.
// MusicBrainz would like a contact; whoever runs sleeve can add one with
// $SLEEVE_USER_AGENT.
const neutralAgent = "music-library-sorter/1.0 (personal use)"

// settings are shared by every command that touches the library.
type settings struct {
	library string
	work    string
	data    string
	workers int
	offline bool
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func (s *settings) flags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVar(&s.library, "library", env("SLEEVE_LIBRARY", ""), "the music folder that Jellyfin reads ($SLEEVE_LIBRARY)")
	f.StringVar(&s.work, "work", env("SLEEVE_WORK", ""), "sleeve's own folder, on the same mount as the library ($SLEEVE_WORK)")
	f.StringVar(&s.data, "data", env("SLEEVE_DATA", ""), "folder for the database ($SLEEVE_DATA)")
	f.IntVar(&s.workers, "workers", max(1, runtime.NumCPU()/2), "files to check at the same time")
	f.BoolVar(&s.offline, "offline", false, "use remembered answers only and send nothing over the network")
}

// open starts the engine. The returned function closes the database.
func (s *settings) open(ctx context.Context, log *slog.Logger) (*engine.Engine, func(), error) {
	for _, x := range []struct{ value, flag, variable string }{{s.library, "--library", "SLEEVE_LIBRARY"}, {s.work, "--work", "SLEEVE_WORK"}, {s.data, "--data", "SLEEVE_DATA"}} {
		if x.value == "" {
			return nil, nil, humane.New("a folder is missing", "Set "+x.flag+" or $"+x.variable+".")
		}
	}
	if err := os.MkdirAll(s.data, 0o750); err != nil {
		return nil, nil, humane.Wrap(err, "can't create the data folder", "Check that "+s.data+" is writable.")
	}
	db, err := store.Open(ctx, filepath.Join(s.data, "sleeve.db"))
	if err != nil {
		return nil, nil, humane.Wrap(err, "can't open the database", "Check that "+s.data+" is writable and on a local disk.")
	}
	agent, key := env("SLEEVE_USER_AGENT", neutralAgent), os.Getenv("SLEEVE_ACOUSTID_KEY")
	var opts []musicbrainz.Option
	if s.offline {
		key = "" // AcoustID without a key answers from memory
		opts = append(opts, musicbrainz.Offline())
	}
	e, err := engine.New(
		engine.Config{Library: s.library, Work: s.work, Workers: s.workers},
		db, musicbrainz.New(db, agent, opts...), acoustid.New(db, key), cover.New(db, agent, s.offline), log,
	)
	if err != nil {
		_ = db.Close()
		return nil, nil, humane.Wrap(err, "can't use the folders", "The library and the work folder have to be writable and on the same mount.")
	}
	return e, func() { _ = db.Close() }, nil
}
