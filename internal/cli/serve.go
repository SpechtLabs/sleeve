package cli

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/sleeve/internal/audiomuse"
	"github.com/spechtlabs/sleeve/internal/engine"
	"github.com/spechtlabs/sleeve/internal/jellyfin"
	"github.com/spechtlabs/sleeve/internal/login"
	"github.com/spechtlabs/sleeve/internal/server"
	"github.com/spechtlabs/sleeve/web"
)

func newServeCommand(version string) *cobra.Command {
	s := &settings{version: version}
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the web page and work on drops",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return serve(cmd, s, version) },
	}
	s.flags(cmd)
	cmd.Flags().String(keyListen, listenDefault, "address of the web page ($SLEEVE_LISTEN)")
	return cmd
}

const listenDefault = "127.0.0.1:8337" // the image listens to everybody

const goodbye = 10 * time.Second

// audience is everybody who hears about new music.
type audience []engine.Notifier

func (a audience) Changed(ctx context.Context, dirs []string) {
	for _, n := range a {
		n.Changed(ctx, dirs)
	}
}

// announce lets the engine tell Jellyfin and AudioMuse what's new, if they're
// there. It returns the AudioMuse client, which has to run, or nil.
func (s *settings) announce(e *engine.Engine, log *slog.Logger) *audiomuse.Client {
	var all audience
	if url, key, path := s.text(keyJellyfin), s.text(keyJellyfinKey), s.text(keyJellyfinPath); url != "" && key != "" {
		if path == "" {
			path = s.text(keyLibrary)
		}
		all = append(all, jellyfin.New(url, key, path, log))
	}
	var listener *audiomuse.Client
	if url, token := s.text(keyAudioMuse), s.text(keyListener); url != "" && token != "" {
		listener = audiomuse.New(url, token, log)
		all = append(all, listener)
	} else if url != "" {
		log.Warn("AudioMuse has an address but no token, so it won't hear about new music. Set $" + variable(keyListener))
	}
	if len(all) > 0 {
		e.Notify = all
	}
	return listener
}

// newLogin returns nothing if no provider is set. One forgotten setting must not
// leave the page open, so it's all of them or an error.
func newLogin(c *config, sessions login.Sessions, log *slog.Logger) (*login.Login, error) {
	cfg := login.Config{
		Issuer: c.text(keyIssuer), ClientID: c.text(keyClientID), ClientSecret: c.text(keyClientProof),
		Groups: c.list(keyGroups), Users: c.list(keyUsers), Origins: c.list(keyOrigins),
	}
	if cfg.Issuer == "" && cfg.ClientID == "" && cfg.ClientSecret == "" && len(cfg.Groups) == 0 {
		return nil, nil //nolint:nilnil // no sign-in is a valid setup
	}
	l, err := login.New(cfg, sessions, log)
	if err != nil {
		return nil, humane.Wrap(err, "can't set up the sign-in",
			"Set oidc.issuer, oidc.client_id and origins in the settings file, and $SLEEVE_OIDC_CLIENT_SECRET.",
			"Say who may come in with oidc.groups or users.")
	}
	return l, nil
}

func giveSongIDs(ctx context.Context, e *engine.Engine, log *slog.Logger) {
	if _, err := e.GiveIDs(ctx); err != nil && ctx.Err() == nil {
		log.WarnContext(ctx, "can't give the songs an ID, so none was changed; the next start tries again", slog.Any("error", err))
	}
}

func serve(cmd *cobra.Command, s *settings, version string) error {
	log := slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil))
	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()
	e, done, err := s.open(cmd, log)
	if err != nil {
		return err
	}
	defer done()
	listen := s.text(keyListen)
	listener := s.announce(e, log)
	giveIDs, err := s.yes(keySongIDs)
	if err != nil {
		return err
	}
	if s.text(keyAcoustID) == "" {
		log.WarnContext(ctx, "no AcoustID key: files without good tags will wait in the inbox. Get a free key and set $SLEEVE_ACOUSTID_KEY")
	} else if s.text(keyAcoustIDUser) == "" {
		log.WarnContext(ctx, "no AcoustID user key: from 2027 on, AcoustID refuses lookups without one. Copy yours from https://acoustid.org/api-key and set $SLEEVE_ACOUSTID_USER_KEY")
	}
	signIn, err := newLogin(s.config, e.DB, log)
	if err != nil {
		return err
	}
	h, err := server.New(server.Config{Users: s.list(keyUsers), Origins: s.list(keyOrigins), Version: version, Login: signIn}, e, web.NewHandler(), log)
	if err != nil {
		return humane.Wrap(err, "can't use the origins", "Write full addresses, such as https://sleeve.example.ts.net.")
	}
	page := &server.Waiting{}
	srv := &http.Server{Addr: listen, Handler: page, ReadHeaderTimeout: goodbye, BaseContext: nil}
	failed := make(chan error, 10)
	go func() { failed <- srv.ListenAndServe() }()
	go func() {
		if err := e.FirstScan(ctx, page.Progress); err != nil {
			if ctx.Err() != nil {
				return // somebody stopped it; the next start continues
			}
			failed <- humane.Wrap(err, "can't read the library", "Check the folder and its permissions.")
			return
		}
		page.Ready(h)
		if listener != nil {
			go listener.Run(ctx)
		}
		go func() { failed <- e.Run(ctx) }()
		if giveIDs {
			go giveSongIDs(ctx, e, log)
		}
		for _, watch := range []func(context.Context) error{e.Watch, e.WatchCovers, e.WatchHomes, e.WatchFiles, e.RunJobs} {
			go func() { failed <- watch(ctx) }()
		}
		go func() {
			if err := e.WatchDetails(ctx); err != nil {
				failed <- err
			}
		}()
		go func() { failed <- e.Backups(ctx, filepath.Join(s.text(keyData), "backup")) }()
		log.InfoContext(ctx, "sleeve is ready", slog.String("address", listen), slog.Int("users", len(s.list(keyUsers))), slog.Bool("sign_in", signIn != nil))
	}()
	select {
	case <-ctx.Done():
		err = nil
	case err = <-failed:
	}
	cancel()
	bye, stop := context.WithTimeout(context.Background(), goodbye)
	defer stop()
	_ = srv.Shutdown(bye) // open event streams end with the process
	if advised, ok := errors.AsType[humane.Error](err); ok {
		return advised
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return humane.Wrap(err, "sleeve stopped", "Look at the message above, then start it again. Interrupted work continues.")
	}
	return nil
}
