package polite

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

const maxAnswer = 64 << 20

// JSON sends a request through the line and returns the body of the answer.
// Every status but 200 is an error. make builds the request anew for each try.
func (l *Line) JSON(ctx context.Context, c *http.Client, make func() (*http.Request, error)) ([]byte, error) {
	var body []byte
	err := l.Do(ctx, func() error {
		req, err := make()
		if err != nil {
			return fmt.Errorf("build request: %w", err)
		}
		resp, err := c.Do(req)
		if err != nil {
			return &BusyError{Err: err}
		}
		defer func() { _ = resp.Body.Close() }()
		body, err = io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
		if busy := Refused(resp); busy != nil {
			return busy
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("%s answered %s", l.name, resp.Status)
		}
		if err != nil {
			return &BusyError{Err: fmt.Errorf("read answer: %w", err)}
		}
		return nil
	})
	return body, err
}
