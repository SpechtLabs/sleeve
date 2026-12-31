package cli

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/sleeve/internal/acousticbrainz"
	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/cover"
	"github.com/spechtlabs/sleeve/internal/engine"
	"github.com/spechtlabs/sleeve/internal/listenbrainz"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
)

// userAgent says which program asks and where to complain about it, as
// MusicBrainz wants. It says nothing about who runs sleeve.
func userAgent(version string) string {
	if version == "" || strings.ContainsAny(version, " ()") {
		version = "dev"
	}
	return "sleeve/" + strings.TrimPrefix(version, "v") + " ( https://github.com/SpechtLabs/sleeve )"
}

// settings are shared by every command that touches the library.
type settings struct {
	library string
	work    string
	data    string
	version string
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
	agent, key := env("SLEEVE_USER_AGENT", userAgent(s.version)), os.Getenv("SLEEVE_ACOUSTID_KEY")
	user, share, err := os.Getenv("SLEEVE_ACOUSTID_USER_KEY"), false, error(nil)
	if v := os.Getenv("SLEEVE_ACOUSTID_SHARE"); v != "" {
		if share, err = strconv.ParseBool(v); err != nil {
			_ = db.Close()
			return nil, nil, humane.New("$SLEEVE_ACOUSTID_SHARE is neither true nor false", "Set it to true to share the matches you make by hand, or leave it out.")
		}
	}
	if share = share && !s.offline; share && (key == "" || user == "") {
		_ = db.Close()
		return nil, nil, humane.New("sharing matches needs both AcoustID keys", "Set $SLEEVE_ACOUSTID_KEY and $SLEEVE_ACOUSTID_USER_KEY, or leave out $SLEEVE_ACOUSTID_SHARE.")
	}
	details := false
	if v := os.Getenv("SLEEVE_DETAILS"); v != "" {
		if details, err = strconv.ParseBool(v); err != nil {
			_ = db.Close()
			return nil, nil, humane.New("$SLEEVE_DETAILS is neither true nor false", "Set it to true to look up genre, tempo and mood, or leave it out.")
		}
	}
	var opts []musicbrainz.Option
	if s.offline {
		key = "" // AcoustID without a key answers from memory
		opts = append(opts, musicbrainz.Offline())
	}
	e, err := engine.New(
		engine.Config{Library: s.library, Work: s.work, Workers: s.workers, Share: share, Details: details && !s.offline},
		db, musicbrainz.New(db, agent, opts...), acoustid.New(db, key, user), cover.New(db, agent, s.offline), log,
	)
	if err != nil {
		_ = db.Close()
		return nil, nil, humane.Wrap(err, "can't use the folders", "The library and the work folder have to be writable and on the same mount.")
	}
	e.Genres, e.Sounds = listenbrainz.New(agent), acousticbrainz.New(agent)
	return e, func() { _ = db.Close() }, nil
}
