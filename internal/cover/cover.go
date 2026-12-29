// Package cover finds front covers and brings them into one form: a baseline
// JPEG of at most 1200 pixels, which every player can show.
package cover

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // some covers are PNG
	"io"
	"net/http"
	"time"

	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/polite"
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
	interval  = time.Second // there's no limit, but no hurry either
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
	line      *polite.Line
	base      string
	userAgent string
	offline   bool
}

// New returns a client. An offline client only knows the covers it fetched
// before.
func New(cache Cache, userAgent string, offline bool) *Client {
	return &Client{cache: cache, http: &http.Client{Timeout: time.Minute}, base: defaultBase, userAgent: userAgent, offline: offline, line: polite.New("the Cover Art Archive", interval, attempts)}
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
	var img []byte
	err := c.line.Do(ctx, func() (err error) {
		img, err = c.once(ctx, c.base+path)
		return err
	})
	if err != nil && ctx.Err() == nil && !errors.Is(err, music.ErrUnreachable) {
		err = fmt.Errorf("the Cover Art Archive: %w (%w)", music.ErrUnreachable, err)
	}
	if err != nil {
		return nil, err
	}
	return img, c.cache.SaveAnswer(ctx, key, img)
}

func (c *Client) once(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &polite.BusyError{Err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	if busy := polite.Refused(resp); busy != nil {
		return nil, busy
	}
	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusBadRequest:
		return nil, nil
	case http.StatusOK:
	default:
		return nil, fmt.Errorf("the Cover Art Archive answered %s", resp.Status)
	}
	img, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return nil, &polite.BusyError{Err: fmt.Errorf("read the picture: %w", err)}
	}
	return img, nil
}

// Answers counts the requests that were answered.
func (c *Client) Answers() int { return c.line.Answers() }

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
