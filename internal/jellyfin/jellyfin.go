// Package jellyfin tells the media server which folders changed, so new music
// shows up without waiting for the next scan.
package jellyfin

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"
)

// Client talks to one Jellyfin server.
type Client struct {
	http *http.Client
	log  *slog.Logger
	url  string
	key  string
	root string
}

// New returns a client. Root is the library folder as Jellyfin sees it.
func New(url, key, root string, log *slog.Logger) *Client {
	return &Client{http: &http.Client{Timeout: 15 * time.Second}, url: strings.TrimSuffix(url, "/"), key: key, root: root, log: log}
}

type update struct {
	Path       string `json:"Path"`
	UpdateType string `json:"UpdateType"`
}

// Changed reports folders below the library. A media server that doesn't
// answer is no reason to stop: it finds the music on its next scan.
func (c *Client) Changed(ctx context.Context, dirs []string) {
	body := struct {
		Updates []update `json:"Updates"`
	}{}
	for _, d := range dirs {
		body.Updates = append(body.Updates, update{path.Join(c.root, d), "Modified"})
	}
	go func() {
		ctx := context.WithoutCancel(ctx)
		b, err := json.Marshal(body)
		if err != nil {
			return
		}
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/Library/Media/Updated", bytes.NewReader(b))
		if err != nil {
			c.log.WarnContext(ctx, "can't tell Jellyfin", slog.Any("error", err))
			return
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", `MediaBrowser Token="`+c.key+`"`)
		resp, err := c.http.Do(r)
		if err != nil {
			c.log.WarnContext(ctx, "can't tell Jellyfin", slog.Any("error", err))
			return
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= http.StatusBadRequest {
			c.log.WarnContext(ctx, "Jellyfin refused the notice", slog.String("status", resp.Status))
		}
	}()
}
