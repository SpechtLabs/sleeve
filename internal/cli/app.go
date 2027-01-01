package cli

import (
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/sleeve/internal/acousticbrainz"
	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/cover"
	"github.com/spechtlabs/sleeve/internal/engine"
	"github.com/spechtlabs/sleeve/internal/itunes"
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
	*config
	version string
	offline bool
}

func (s *settings) flags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.String("config", "", "file with the settings ($SLEEVE_CONFIG, or else "+configFile+")")
	f.String(keyLibrary, "", "the music folder that Jellyfin reads ($SLEEVE_LIBRARY)")
	f.String(keyWork, "", "sleeve's own folder, on the same mount as the library ($SLEEVE_WORK)")
	f.String(keyData, "", "folder for the database ($SLEEVE_DATA)")
	f.Int(keyWorkers, max(1, runtime.NumCPU()/2), "files to check at the same time ($SLEEVE_WORKERS)")
	f.BoolVar(&s.offline, "offline", false, "use remembered answers only and send nothing over the network")
}

// open reads the settings and starts the engine. The returned function closes
// the database.
func (s *settings) open(cmd *cobra.Command, log *slog.Logger) (*engine.Engine, func(), error) {
	c, err := loadConfig(cmd)
	if err != nil {
		return nil, nil, err
	}
	s.config = c
	c.overruled(log)
	for _, key := range []string{keyLibrary, keyWork, keyData} {
		if c.text(key) == "" {
			return nil, nil, humane.New("a folder is missing: "+key, "Set it in the settings file, with --"+key+" or with $"+variable(key)+".")
		}
	}
	share, err := c.yes(keyShare)
	if err != nil {
		return nil, nil, err
	}
	details, err := c.yes(keyDetails)
	if err != nil {
		return nil, nil, err
	}
	workers, err := c.workers()
	if err != nil {
		return nil, nil, err
	}
	shop, err := c.shop()
	if err != nil {
		return nil, nil, err
	}
	key, user := c.text(keyAcoustID), c.text(keyAcoustIDUser)
	if share = share && !s.offline; share && (key == "" || user == "") {
		return nil, nil, humane.New("sharing matches needs both AcoustID keys", "Set $SLEEVE_ACOUSTID_KEY and $SLEEVE_ACOUSTID_USER_KEY, or switch off "+keyShare+" in "+c.origin(keyShare)+".")
	}
	agent, data := c.text(keyUserAgent), c.text(keyData)
	if agent == "" {
		agent = userAgent(s.version)
	}
	if err := os.MkdirAll(data, 0o750); err != nil {
		return nil, nil, humane.Wrap(err, "can't create the data folder", "Check that "+data+" is writable.")
	}
	db, err := store.Open(cmd.Context(), filepath.Join(data, "sleeve.db"))
	if err != nil {
		return nil, nil, humane.Wrap(err, "can't open the database", "Check that "+data+" is writable and on a local disk.")
	}
	var opts []musicbrainz.Option
	if s.offline {
		key = "" // AcoustID without a key answers from memory
		opts = append(opts, musicbrainz.Offline())
	}
	e, err := engine.New(
		engine.Config{Library: c.text(keyLibrary), Books: c.text(keyBooks), Work: c.text(keyWork), Workers: workers, Share: share, Details: details && !s.offline},
		db, musicbrainz.New(db, agent, opts...), acoustid.New(db, key, user), cover.New(db, agent, s.offline), log,
	)
	if err != nil {
		_ = db.Close()
		return nil, nil, humane.Wrap(err, "can't use the folders", "The library, the work folder and the folder for audiobooks have to be writable and on the same mount. None may be inside another.")
	}
	e.Genres, e.Sounds = listenbrainz.New(agent), acousticbrainz.New(agent)
	if shop != "" && !s.offline {
		e.Store = itunes.New(db, shop)
	}
	return e, func() { _ = db.Close() }, nil
}
