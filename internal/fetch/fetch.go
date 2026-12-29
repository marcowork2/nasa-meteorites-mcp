// Package fetch downloads small documents over HTTP with a size limit and a
// short, bounded retry.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ErrTooLarge means that the answer is larger than the limit.
var ErrTooLarge = errors.New("response is too large")

// StatusError is an answer with a status other than 200.
type StatusError struct {
	Code int
	Body []byte
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("unexpected status %d %s", e.Code, http.StatusText(e.Code))
}

// Client downloads documents.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	MaxBytes  int64
	// Retries is the number of extra attempts after a temporary failure.
	Retries int
	// Backoff is the wait before the first retry. It doubles each time.
	Backoff time.Duration
}

// New returns a client with defaults that suit public data services.
func New(userAgent string) *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		UserAgent: userAgent,
		MaxBytes:  32 << 20,
		Retries:   2,
		Backoff:   500 * time.Millisecond,
	}
}

// Get returns the body of url. It retries network errors, status 429 and
// status 5xx, and gives up at once on every other failure.
func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	wait := c.Backoff
	for attempt := 0; ; attempt++ {
		body, err := c.once(ctx, url)
		if err == nil || attempt >= c.Retries || !temporary(err) || ctx.Err() != nil {
			return body, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
			wait *= 2
		}
	}
}

func temporary(err error) bool {
	var status *StatusError
	if errors.As(err, &status) {
		return status.Code == http.StatusTooManyRequests || status.Code >= 500
	}
	return !errors.Is(err, ErrTooLarge)
}

func (c *Client) once(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, c.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > c.MaxBytes {
		return nil, fmt.Errorf("%w: more than %d bytes", ErrTooLarge, c.MaxBytes)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{Code: resp.StatusCode, Body: body}
	}
	return body, nil
}
