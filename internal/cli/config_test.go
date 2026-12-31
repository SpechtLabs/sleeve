package cli

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
