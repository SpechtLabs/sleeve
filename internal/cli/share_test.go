package cli

import (
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
)

func TestSharingNeedsBothKeys(t *testing.T) {
	for name, c := range map[string]struct {
		share, key, user string
		offline          bool
		want, wantErr    bool
	}{
		"not set":        {key: "app", user: "me"},
		"on":             {share: "true", key: "app", user: "me", want: true},
		"off":            {share: "false"},
		"no user key":    {share: "true", key: "app", wantErr: true},
		"no key at all":  {share: "true", wantErr: true},
		"another word":   {share: "ja", key: "app", user: "me", wantErr: true},
		"without a line": {share: "true", key: "app", user: "me", offline: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("SLEEVE_ACOUSTID_SHARE", c.share)
			t.Setenv("SLEEVE_ACOUSTID_KEY", c.key)
			t.Setenv("SLEEVE_ACOUSTID_USER_KEY", c.user)
			root := t.TempDir()
			cmd, s := &cobra.Command{}, settings{offline: c.offline}
			s.flags(cmd)
			s.offline = c.offline
			cmd.SetContext(t.Context())
			if err := cmd.ParseFlags([]string{"--library", filepath.Join(root, "Music"), "--work", filepath.Join(root, "work"), "--data", filepath.Join(root, "data"), "--workers", "1"}); err != nil {
				t.Fatal(err)
			}
			e, closeAll, err := s.open(cmd, slog.New(slog.DiscardHandler))
			if (err != nil) != c.wantErr {
				t.Fatalf("error %v", err)
			}
			if err != nil {
				return
			}
			defer closeAll()
			if e.Shares() != c.want {
				t.Errorf("shares: %v", e.Shares())
			}
		})
	}
}
