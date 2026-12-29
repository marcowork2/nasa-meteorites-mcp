package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// serve answers with the given statuses in turn and repeats the last one.
func serve(t *testing.T, body string, statuses ...int) (url string, calls *int) {
	t.Helper()
	calls = new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != "test/1" {
			t.Errorf("user agent = %q", r.UserAgent())
		}
		status := statuses[min(*calls, len(statuses)-1)]
		*calls++
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, calls
}

func testClient() *Client {
	c := New("test/1")
	c.Backoff = time.Millisecond
	return c
}

func TestGet(t *testing.T) {
	for name, tt := range map[string]struct {
		statuses   []int
		wantCalls  int
		wantStatus int
	}{
		"works at once":              {[]int{200}, 1, 0},
		"works after a server error": {[]int{503, 200}, 2, 0},
		"works after rate limiting":  {[]int{429, 429, 200}, 3, 0},
		"gives up after two retries": {[]int{500}, 3, 500},
		"does not retry a 404":       {[]int{404}, 1, 404},
	} {
		t.Run(name, func(t *testing.T) {
			url, calls := serve(t, "hello", tt.statuses...)
			body, err := testClient().Get(t.Context(), url)
			var status *StatusError
			switch {
			case tt.wantStatus == 0 && (err != nil || string(body) != "hello"):
				t.Errorf("got %q, %v", body, err)
			case tt.wantStatus != 0 && (!errors.As(err, &status) || status.Code != tt.wantStatus || string(status.Body) != "hello"):
				t.Errorf("err = %v, want status %d with the body", err, tt.wantStatus)
			}
			if *calls != tt.wantCalls {
				t.Errorf("%d calls, want %d", *calls, tt.wantCalls)
			}
		})
	}
}

func TestGetLimitsTheSize(t *testing.T) {
	url, calls := serve(t, strings.Repeat("x", 11), 200)
	c := testClient()
	c.MaxBytes = 10
	if _, err := c.Get(t.Context(), url); !errors.Is(err, ErrTooLarge) || *calls != 1 {
		t.Errorf("err = %v after %d calls, want ErrTooLarge after 1", err, *calls)
	}
	c.MaxBytes = 11
	if _, err := c.Get(t.Context(), url); err != nil {
		t.Errorf("exactly the limit: %v", err)
	}
}

func TestGetStopsWaitingWhenCancelled(t *testing.T) {
	url, calls := serve(t, "", 500)
	c := testClient()
	c.Backoff = time.Hour
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if _, err := c.Get(ctx, url); !errors.Is(err, context.DeadlineExceeded) || *calls != 1 {
		t.Errorf("err = %v after %d calls", err, *calls)
	}
}

func TestGetReportsAnInvalidURL(t *testing.T) {
	if _, err := testClient().Get(t.Context(), "://"); err == nil {
		t.Error("no error")
	}
}

func TestGetReportsABrokenConnection(t *testing.T) {
	c := testClient()
	c.Retries = 0

	cut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("only the start"))
	}))
	t.Cleanup(cut.Close)
	if body, err := c.Get(t.Context(), cut.URL); err == nil {
		t.Errorf("half an answer was accepted: %q", body)
	}

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	if _, err := c.Get(t.Context(), gone.URL); err == nil {
		t.Error("no error from a server that is gone")
	}
}
