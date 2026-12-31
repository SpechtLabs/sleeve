package cli

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/sleeve/internal/jellyfin"
	"github.com/spechtlabs/sleeve/internal/login"
	"github.com/spechtlabs/sleeve/internal/server"
	"github.com/spechtlabs/sleeve/web"
)

func newServeCommand(version string) *cobra.Command {
	s, listen := &settings{version: version}, ""
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the web page and work on drops",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return serve(cmd, s, listen, version) },
	}
	s.flags(cmd)
	cmd.Flags().StringVar(&listen, "listen", env("SLEEVE_LISTEN", "127.0.0.1:8337"), "address of the web page ($SLEEVE_LISTEN)")
	return cmd
}

func list(name string) []string {
	return strings.FieldsFunc(os.Getenv(name), func(r rune) bool { return r == ',' || r == ' ' })
}

const goodbye = 10 * time.Second

// newLogin returns nothing if no provider is set. One forgotten setting must not
// leave the page open, so it's all of them or an error.
func newLogin(sessions login.Sessions, log *slog.Logger) (*login.Login, error) {
	cfg := login.Config{
		Issuer: os.Getenv("SLEEVE_OIDC_ISSUER"), ClientID: os.Getenv("SLEEVE_OIDC_CLIENT_ID"), ClientSecret: os.Getenv("SLEEVE_OIDC_CLIENT_SECRET"),
		Groups: list("SLEEVE_OIDC_GROUPS"), Users: list("SLEEVE_USERS"), Origins: list("SLEEVE_ORIGINS"),
	}
	if cfg.Issuer == "" && cfg.ClientID == "" && cfg.ClientSecret == "" && len(cfg.Groups) == 0 {
		return nil, nil //nolint:nilnil // no sign-in is a valid setup
	}
	l, err := login.New(cfg, sessions, log)
	if err != nil {
		return nil, humane.Wrap(err, "can't set up the sign-in",
			"Set $SLEEVE_OIDC_ISSUER, $SLEEVE_OIDC_CLIENT_ID, $SLEEVE_OIDC_CLIENT_SECRET and $SLEEVE_ORIGINS.",
			"Say who may come in with $SLEEVE_OIDC_GROUPS or $SLEEVE_USERS.")
	}
	return l, nil
}

func serve(cmd *cobra.Command, s *settings, listen, version string) error {
	log := slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil))
	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()
	e, done, err := s.open(ctx, log)
	if err != nil {
		return err
	}
	defer done()
	if u, k := os.Getenv("SLEEVE_JELLYFIN_URL"), os.Getenv("SLEEVE_JELLYFIN_KEY"); u != "" && k != "" {
		e.Notify = jellyfin.New(u, k, env("SLEEVE_JELLYFIN_PATH", s.library), log)
	}
	giveIDs := false
	if v := os.Getenv("SLEEVE_SONG_IDS"); v != "" {
		if giveIDs, err = strconv.ParseBool(v); err != nil {
			return humane.New("$SLEEVE_SONG_IDS is neither true nor false", "Set it to true to give every song a permanent ID, or leave it out.")
		}
	}
	if os.Getenv("SLEEVE_ACOUSTID_KEY") == "" {
		log.WarnContext(ctx, "no AcoustID key: files without good tags will wait in the inbox. Get a free key and set $SLEEVE_ACOUSTID_KEY")
	} else if os.Getenv("SLEEVE_ACOUSTID_USER_KEY") == "" {
		log.WarnContext(ctx, "no AcoustID user key: from 2027 on, AcoustID refuses lookups without one. Copy yours from https://acoustid.org/api-key and set $SLEEVE_ACOUSTID_USER_KEY")
	}
	signIn, err := newLogin(e.DB, log)
	if err != nil {
		return err
	}
	h, err := server.New(server.Config{Users: list("SLEEVE_USERS"), Origins: list("SLEEVE_ORIGINS"), Version: version, Login: signIn}, e, web.NewHandler(), log)
	if err != nil {
		return humane.Wrap(err, "can't use $SLEEVE_ORIGINS", "Write full addresses, such as https://sleeve.example.ts.net.")
	}
	page := &server.Waiting{}
	srv := &http.Server{Addr: listen, Handler: page, ReadHeaderTimeout: goodbye, BaseContext: nil}
	failed := make(chan error, 7)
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
		go func() { failed <- e.Run(ctx) }()
		if giveIDs {
			go func() {
				if _, err := e.GiveIDs(ctx); err != nil && ctx.Err() == nil {
					log.WarnContext(ctx, "can't give the songs an ID, so none was changed; the next start tries again", slog.Any("error", err))
				}
			}()
		}
		go func() { failed <- e.Watch(ctx) }()
		go func() { failed <- e.WatchCovers(ctx) }()
		go func() {
			if err := e.WatchDetails(ctx); err != nil {
				failed <- err
			}
		}()
		go func() { failed <- e.Backups(ctx, filepath.Join(s.data, "backup")) }()
		log.InfoContext(ctx, "sleeve is ready", slog.String("address", listen), slog.Int("users", len(list("SLEEVE_USERS"))), slog.Bool("sign_in", signIn != nil))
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
