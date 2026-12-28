// Package cover finds front covers and brings them into one form: a baseline
// JPEG of at most 1200 pixels, which every player can show.
package cover

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // some covers are PNG
	"io"
	"net/http"
	"time"

	"github.com/spechtlabs/sleeve/internal/music"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // and some are WebP
)

const (
	defaultBase = "https://coverartarchive.org/"
	// Large is the size from which sleeve stops looking for a better cover.
	Large     = 500
	maxSize   = 1200
	maxPixels = 100_000_000
	quality   = 92
	attempts  = 5
	maxBytes  = 64 << 20
)

// Cache keeps answers between runs.
type Cache interface {
	Answer(ctx context.Context, key string) ([]byte, bool, error)
	SaveAnswer(ctx context.Context, key string, body []byte) error
}

// Client asks the Cover Art Archive.
type Client struct {
	cache     Cache
	http      *http.Client
	base      string
	userAgent string
	offline   bool
}

// New returns a client. An offline client only knows the covers it fetched
// before.
func New(cache Cache, userAgent string, offline bool) *Client {
	return &Client{cache: cache, http: &http.Client{Timeout: time.Minute}, base: defaultBase, userAgent: userAgent, offline: offline}
}

// Release returns the cover of a release, or else of its release group, as
// it came. It returns nil if there is none.
func (c *Client) Release(ctx context.Context, release, group string) ([]byte, error) {
	for _, p := range []string{"release/" + release, "release-group/" + group} {
		if p[len(p)-1] == '/' {
			continue
		}
		img, err := c.get(ctx, p+"/front-1200")
		if err != nil {
			return nil, err
		}
		if Size(img) > 0 {
			return img, nil
		}
	}
	return nil, nil
}

func (c *Client) get(ctx context.Context, path string) ([]byte, error) {
	key := "cover/" + path
	if img, ok, err := c.cache.Answer(ctx, key); err != nil || ok {
		return img, err
	}
	if c.offline {
		return nil, nil
	}
	var last error
	for try := range attempts {
		img, again, err := c.once(ctx, c.base+path)
		if err == nil {
			return img, c.cache.SaveAnswer(ctx, key, img)
		}
		if last = err; !again {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second << try):
		}
	}
	return nil, fmt.Errorf("the Cover Art Archive: %w (%w)", music.ErrUnreachable, last)
}

func (c *Client) once(ctx context.Context, url string) (img []byte, again bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, ctx.Err() == nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest:
		return nil, false, nil
	case resp.StatusCode != http.StatusOK:
		return nil, resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests, fmt.Errorf("the Cover Art Archive answered %s", resp.Status)
	}
	img, err = io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	return img, true, err
}

// Size returns the longer side of an image, or 0 if it isn't one.
func Size(img []byte) int {
	c, _, err := image.DecodeConfig(bytes.NewReader(img))
	if err != nil || c.Width*c.Height > maxPixels {
		return 0
	}
	return max(c.Width, c.Height)
}

// JPEG converts an image. It returns nil for something that isn't an image.
func JPEG(img []byte) []byte {
	if Size(img) == 0 {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(img))
	if err != nil {
		return nil
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if m := max(w, h); m > maxSize {
		w, h = max(1, w*maxSize/m), max(1, h*maxSize/m)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: quality}); err != nil {
		return nil
	}
	return out.Bytes()
}
