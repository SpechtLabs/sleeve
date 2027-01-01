package cli

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/sleeve/internal/engine"
)

const goodFile = `
library: /media/Music
origins: [https://sleeve.example, https://other.example]
oidc:
  issuer: https://idp.example
acoustid:
  share: true
details: true
workers: 3
`

func write(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sleeve.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func load(t *testing.T, args ...string) (*config, error) {
	t.Helper()
	cmd := newServeCommand("test")
	if err := cmd.ParseFlags(args); err != nil {
		t.Fatal(err)
	}
	return loadConfig(cmd)
}

func TestFlagBeatsVariableBeatsFile(t *testing.T) {
	path := write(t, goodFile)
	t.Setenv("SLEEVE_CONFIG", path)
	t.Setenv("SLEEVE_DETAILS", "false")
	t.Setenv("SLEEVE_ORIGINS", "") // compose passes on what .env leaves out
	t.Setenv("SLEEVE_ACOUSTID_KEY", "app")
	c, err := load(t, "--workers", "5")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := c.workers(); n != 5 || err != nil {
		t.Errorf("workers: %d, %v", n, err)
	}
	if yes, err := c.yes(keyDetails); yes || err != nil {
		t.Errorf("details: %v, %v", yes, err)
	}
	if yes, err := c.yes(keyShare); !yes || err != nil {
		t.Errorf("share: %v, %v", yes, err)
	}
	if got := c.list(keyOrigins); !slices.Equal(got, []string{"https://sleeve.example", "https://other.example"}) {
		t.Errorf("origins: %q", got)
	}
	for key, want := range map[string]string{keyWorkers: "--workers", keyDetails: "$SLEEVE_DETAILS", keyIssuer: path, keyListen: "default", keyAcoustID: "$SLEEVE_ACOUSTID_KEY"} {
		if got := c.origin(key); got != want {
			t.Errorf("%s comes from %q, want %q", key, got, want)
		}
	}
	if got := c.text(keyListen); got != listenDefault {
		t.Errorf("listen: %q", got)
	}
	var log bytes.Buffer
	c.overruled(slog.New(slog.NewTextHandler(&log, nil)))
	if n := strings.Count(log.String(), "overruled"); n != 2 {
		t.Errorf("%d warnings, want 2:\n%s", n, log.String())
	}
}

func TestListsInVariables(t *testing.T) {
	t.Setenv("SLEEVE_USERS", "ines@example.com, wren@example.com")
	c, err := load(t)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.list(keyUsers); !slices.Equal(got, []string{"ines@example.com", "wren@example.com"}) {
		t.Errorf("users: %q", got)
	}
}

func TestOddFilesAreRefused(t *testing.T) {
	for name, c := range map[string]struct{ path, want string }{
		"a secret":   {write(t, "jellyfin:\n  key: geheim\n"), "jellyfin.key"},
		"a typo":     {write(t, "song_id: true\n"), "song_id"},
		"not YAML":   {write(t, "library: [\n"), "can't read the settings"},
		"no file":    {filepath.Join(t.TempDir(), "gone.yaml"), "can't read the settings"},
		"a folder":   {t.TempDir(), "is a folder"},
		"an old one": {write(t, "SLEEVE_DETAILS: true\n"), "sleeve_details"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := load(t, "--config", c.path); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %v, want one with %q", err, c.want)
			}
		})
	}
}

func TestConfigShowsNoSecrets(t *testing.T) {
	t.Setenv("SLEEVE_JELLYFIN_KEY", "geheim")
	cmd := newConfigCommand("test")
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--config", write(t, goodFile)})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "geheim") || !strings.Contains(out.String(), "https://sleeve.example, https://other.example") {
		t.Errorf("output:\n%s", out.String())
	}
	t.Log(out.String())
}

// Both commands have to name the setting that's wrong, before any work starts.
func TestOddValuesAreRefused(t *testing.T) {
	folders := func(t *testing.T) string {
		root := t.TempDir()
		return "library: " + root + "/Music\nwork: " + root + "/.sleeve\ndata: " + root + "/data\n"
	}
	for name, c := range map[string]struct {
		file, want string
		both       bool // `sleeve config` notices it too
	}{
		"details":     {"details: perhaps\n", "details", true},
		"share":       {"acoustid:\n  share: perhaps\n", "acoustid.share", true},
		"no workers":  {"workers: 0\n", "workers", true},
		"word":        {"workers: many\n", "workers", true},
		"half a key":  {"acoustid:\n  share: true\n", "AcoustID", false},
		"odd address": {"origins: [sleeve.example]\n", "origins", false},
		"half login":  {"oidc:\n  issuer: https://idp.example\n", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			path := write(t, folders(t)+c.file)
			serve, show := newServeCommand("test"), newConfigCommand("test")
			for _, cmd := range []*cobra.Command{serve, show} {
				cmd.SetOut(io.Discard)
				cmd.SilenceErrors, cmd.SilenceUsage = true, true
				cmd.SetArgs([]string{"--config", path})
				err := cmd.ExecuteContext(t.Context())
				if want := cmd == serve || c.both; (err != nil) != want {
					t.Errorf("%s: error %v, want one: %v", cmd.Name(), err, want)
				} else if want && !strings.Contains(err.Error(), c.want) {
					t.Errorf("%s: error %v doesn't name %q", cmd.Name(), err, c.want)
				}
			}
		})
	}
}

func TestServeNeedsItsFolders(t *testing.T) {
	cmd := newServeCommand("test")
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"--library", t.TempDir()})
	if err := cmd.ExecuteContext(t.Context()); err == nil || !strings.Contains(err.Error(), "work") {
		t.Errorf("error: %v", err)
	}
}

func TestJellyfinNeedsAddressAndKey(t *testing.T) {
	for name, c := range map[string]struct {
		file, key string
		want      bool
	}{
		"nothing":     {},
		"no key":      {file: "jellyfin:\n  url: http://jellyfin.example\n"},
		"no address":  {key: "geheim"},
		"both":        {file: "library: /media/Music\njellyfin:\n  url: http://jellyfin.example\n", key: "geheim", want: true},
		"with a path": {file: "jellyfin:\n  url: http://jellyfin.example\n  path: /data/Music\n", key: "geheim", want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("SLEEVE_JELLYFIN_KEY", c.key)
			cfg, err := load(t, "--config", write(t, c.file))
			if err != nil {
				t.Fatal(err)
			}
			var e engine.Engine
			(&settings{config: cfg}).announce(&e, slog.New(slog.DiscardHandler))
			if (e.Notify != nil) != c.want {
				t.Errorf("tells Jellyfin: %v, want %v", e.Notify != nil, c.want)
			}
		})
	}
}

func TestAudioMuseNeedsAddressAndToken(t *testing.T) {
	for name, c := range map[string]struct {
		file, token string
		want, warns bool
	}{
		"nothing":    {},
		"no address": {token: "geheim"},
		"no token":   {file: "audiomuse:\n  url: http://audiomuse.example\n", warns: true},
		"both":       {file: "audiomuse:\n  url: http://audiomuse.example\n", token: "geheim", want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("SLEEVE_AUDIOMUSE_TOKEN", c.token)
			cfg, err := load(t, "--config", write(t, c.file))
			if err != nil {
				t.Fatal(err)
			}
			var e engine.Engine
			var out strings.Builder
			listener := (&settings{config: cfg}).announce(&e, slog.New(slog.NewTextHandler(&out, nil)))
			if (listener != nil) != c.want || (e.Notify != nil) != c.want {
				t.Errorf("tells AudioMuse: %v, %v, want %v", listener != nil, e.Notify != nil, c.want)
			}
			if strings.Contains(out.String(), "SLEEVE_AUDIOMUSE_TOKEN") != c.warns {
				t.Errorf("log: %s", out.String())
			}
		})
	}
}

// heard counts what somebody hears.
type heard int

func (h *heard) Changed(_ context.Context, dirs []string) { *h += heard(len(dirs)) }

func TestEverybodyHearsAboutNewMusic(t *testing.T) {
	var a, b heard
	audience{&a, &b}.Changed(t.Context(), []string{"Band/One", "Band/Two"})
	if a != 2 || b != 2 {
		t.Errorf("heard %d and %d folders, want 2 each", a, b)
	}
}

func TestTheFolderForBooksMayNotBeInTheLibrary(t *testing.T) {
	root := t.TempDir()
	run := func(books string) error {
		cmd := newImportCommand("test")
		cmd.SetArgs([]string{"--offline", "--library", filepath.Join(root, "Music"), "--work", filepath.Join(root, ".sleeve"), "--data", filepath.Join(root, "data")})
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		t.Setenv("SLEEVE_BOOKS", books)
		return cmd.ExecuteContext(t.Context())
	}
	if err := run(filepath.Join(root, "Music", "Books")); err == nil {
		t.Error("it was accepted")
	}
	if err := run(filepath.Join(root, "Books")); err != nil {
		t.Error(err)
	}
}
