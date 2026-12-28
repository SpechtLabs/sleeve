package cli

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/sleeve/internal/jellyfin"
	"github.com/spechtlabs/sleeve/internal/server"
	"github.com/spechtlabs/sleeve/web"
)

func newServeCommand(version string) *cobra.Command {
	s, listen := &settings{}, ""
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
	if os.Getenv("SLEEVE_ACOUSTID_KEY") == "" {
		log.WarnContext(ctx, "no AcoustID key: files without good tags will wait in the inbox. Get a free key and set $SLEEVE_ACOUSTID_KEY")
	}
	if err := e.FirstScan(ctx); err != nil {
		return humane.Wrap(err, "can't read the library", "Check the folder and its permissions.")
	}
	h, err := server.New(server.Config{Users: list("SLEEVE_USERS"), Origins: list("SLEEVE_ORIGINS"), Version: version}, e, web.NewHandler(), log)
	if err != nil {
		return humane.Wrap(err, "can't use $SLEEVE_ORIGINS", "Write full addresses, such as https://sleeve.example.ts.net.")
	}
	srv := &http.Server{Addr: listen, Handler: h, ReadHeaderTimeout: goodbye, BaseContext: nil}
	failed := make(chan error, 4)
	go func() { failed <- e.Run(ctx) }()
	go func() { failed <- e.Watch(ctx) }()
	go func() { failed <- e.Backups(ctx, filepath.Join(s.data, "backup")) }()
	go func() { failed <- srv.ListenAndServe() }()
	log.InfoContext(ctx, "sleeve is ready", slog.String("address", listen), slog.Int("users", len(list("SLEEVE_USERS"))))
	select {
	case <-ctx.Done():
		err = nil
	case err = <-failed:
	}
	cancel()
	bye, stop := context.WithTimeout(context.Background(), goodbye)
	defer stop()
	_ = srv.Shutdown(bye) // open event streams end with the process
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return humane.Wrap(err, "sleeve stopped", "Look at the message above, then start it again. Interrupted work continues.")
	}
	return nil
}
