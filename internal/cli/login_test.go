package cli

import (
	"log/slog"
	"testing"

	"github.com/spechtlabs/sleeve/internal/login"
)

func TestNewLogin(t *testing.T) {
	complete := map[string]string{
		"SLEEVE_OIDC_ISSUER": "https://idp.example", "SLEEVE_OIDC_CLIENT_ID": "sleeve", "SLEEVE_OIDC_CLIENT_SECRET": "secret",
		"SLEEVE_OIDC_GROUPS": "sleeve-users", "SLEEVE_ORIGINS": "https://sleeve.example",
	}
	for name, tt := range map[string]struct {
		without            []string
		wantLogin, wantErr bool
	}{
		"nothing is set":     {without: []string{"SLEEVE_OIDC_ISSUER", "SLEEVE_OIDC_CLIENT_ID", "SLEEVE_OIDC_CLIENT_SECRET", "SLEEVE_OIDC_GROUPS"}},
		"everything is set":  {wantLogin: true},
		"no secret":          {without: []string{"SLEEVE_OIDC_CLIENT_SECRET"}, wantErr: true},
		"only the groups":    {without: []string{"SLEEVE_OIDC_ISSUER", "SLEEVE_OIDC_CLIENT_ID", "SLEEVE_OIDC_CLIENT_SECRET"}, wantErr: true},
		"nobody may come in": {without: []string{"SLEEVE_OIDC_GROUPS"}, wantErr: true},
		"no address":         {without: []string{"SLEEVE_ORIGINS"}, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("SLEEVE_USERS", "")
			for k, v := range complete {
				t.Setenv(k, v)
			}
			for _, k := range tt.without {
				t.Setenv(k, "")
			}
			var sessions login.Sessions
			c, err := loadConfig(newServeCommand("test"))
			if err != nil {
				t.Fatal(err)
			}
			l, err := newLogin(c, sessions, slog.New(slog.DiscardHandler))
			if (err != nil) != tt.wantErr || (l != nil) != tt.wantLogin {
				t.Errorf("got %v, %v", l, err)
			}
		})
	}
}
