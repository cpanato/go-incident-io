package incidentio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

const rateLimitedJSON = `{"type": "too_many_requests", "errors": [{"code": "rate_limited", "message": "Slow down"}]}`

// newRetryClient returns a client that records its waits instead of sleeping.
func newRetryClient(p RetryPolicy, handler http.HandlerFunc) (*Client, *[]time.Duration, func()) {
	c, closeServer := newTestClient(handler)
	WithRetryPolicy(p)(c)

	waits := &[]time.Duration{}
	c.sleep = func(_ context.Context, d time.Duration) error {
		*waits = append(*waits, d)
		return nil
	}
	return c, waits, closeServer
}

func isRateLimited(err error) bool {
	var errResp *ErrorResponse
	return errors.As(err, &errResp) && errResp.Response.StatusCode == http.StatusTooManyRequests
}

func TestRetry_ResendsRequest(t *testing.T) {
	var bodies []string
	c, waits, closeServer := newRetryClient(RetryPolicy{MaxRetries: 3}, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		bodies = append(bodies, string(body))
		if len(bodies) <= 2 {
			w.Header().Set("Retry-After", fmt.Sprint(10*len(bodies)))
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, rateLimitedJSON)
			return
		}
		_, _ = io.WriteString(w, `{"escalation": {"id": "esc1"}}`)
	})
	defer closeServer()

	got, _, err := c.Escalations.Create(context.Background(), &CreateEscalationOptions{Title: "Help"})
	if err != nil || got.ID != "esc1" {
		t.Fatalf("got %+v, err %v", got, err)
	}
	if want := []time.Duration{10 * time.Second, 20 * time.Second}; !reflect.DeepEqual(*waits, want) {
		t.Errorf("waits = %v, want %v", *waits, want)
	}
	// The generated idempotency key must not change, to avoid paging twice.
	if len(bodies) != 3 || !strings.Contains(bodies[0], "idempotency_key") || bodies[1] != bodies[0] || bodies[2] != bodies[0] {
		t.Errorf("bodies differ: %q", bodies)
	}
}

func TestRetry_GivesUp(t *testing.T) {
	tests := map[string]struct {
		policy     *RetryPolicy
		status     int
		retryAfter string
		requests   int
	}{
		"off by default":      {nil, http.StatusTooManyRequests, "1", 1},
		"after max retries":   {&RetryPolicy{MaxRetries: 2}, http.StatusTooManyRequests, "1", 3},
		"wait above max":      {&RetryPolicy{MaxRetries: 2, MaxWait: 5 * time.Second}, http.StatusTooManyRequests, "6", 1},
		"wait above default":  {&RetryPolicy{MaxRetries: 2}, http.StatusTooManyRequests, "3600", 1},
		"other client errors": {&RetryPolicy{MaxRetries: 2}, http.StatusBadRequest, "1", 1},
		"server errors":       {&RetryPolicy{MaxRetries: 2}, http.StatusServiceUnavailable, "1", 1},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			requests := 0
			handler := func(w http.ResponseWriter, _ *http.Request) {
				requests++
				w.Header().Set("Retry-After", tt.retryAfter)
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, rateLimitedJSON)
			}

			var policy RetryPolicy
			if tt.policy != nil {
				policy = *tt.policy
			}
			c, _, closeServer := newRetryClient(policy, handler)
			defer closeServer()

			_, _, err := c.Users.List(context.Background(), nil)
			var errResp *ErrorResponse
			if !errors.As(err, &errResp) || errResp.Response.StatusCode != tt.status {
				t.Errorf("err = %v, want status %d", err, tt.status)
			}
			if requests != tt.requests {
				t.Errorf("requests = %d, want %d", requests, tt.requests)
			}
		})
	}
}

func TestRetry_Context(t *testing.T) {
	newClient := func(requests *int) (*Client, func()) {
		c, closeServer := newTestClient(func(w http.ResponseWriter, _ *http.Request) {
			*requests++
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(http.StatusTooManyRequests)
		})
		WithRetryPolicy(RetryPolicy{MaxRetries: 1})(c)
		return c, closeServer
	}

	t.Run("deadline before the retry", func(t *testing.T) {
		requests := 0
		c, closeServer := newClient(&requests)
		defer closeServer()

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		start := time.Now()
		if _, _, err := c.Users.List(ctx, nil); !isRateLimited(err) {
			t.Errorf("err = %v, want the rate limit error", err)
		}
		if elapsed := time.Since(start); elapsed > 10*time.Second {
			t.Errorf("waited %v, want no wait", elapsed)
		}
		if requests != 1 {
			t.Errorf("requests = %d, want 1", requests)
		}
	})

	t.Run("canceled while waiting", func(t *testing.T) {
		requests := 0
		c, closeServer := newClient(&requests)
		defer closeServer()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		c.sleep = func(ctx context.Context, d time.Duration) error {
			cancel()
			return sleep(ctx, d)
		}

		if _, _, err := c.Users.List(ctx, nil); !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
		if requests != 1 {
			t.Errorf("requests = %d, want 1", requests)
		}
	})
}

func TestRetry_Bodies(t *testing.T) {
	tests := map[string]struct {
		getBody  func() (io.ReadCloser, error)
		requests int
	}{
		"cannot be sent again": {nil, 1},
		"fails to reopen":      {func() (io.ReadCloser, error) { return nil, io.ErrUnexpectedEOF }, 1},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			requests := 0
			c, _, closeServer := newRetryClient(RetryPolicy{MaxRetries: 1}, func(w http.ResponseWriter, _ *http.Request) {
				requests++
				w.WriteHeader(http.StatusTooManyRequests)
			})
			defer closeServer()

			req, err := c.NewRequest("POST", "v2/incidents", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Body = io.NopCloser(strings.NewReader(`{}`))
			req.GetBody = tt.getBody

			_, err = c.Do(context.Background(), req, nil)
			if tt.getBody == nil && !isRateLimited(err) {
				t.Errorf("err = %v, want the rate limit error", err)
			}
			if tt.getBody != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Errorf("err = %v, want io.ErrUnexpectedEOF", err)
			}
			if requests != tt.requests {
				t.Errorf("requests = %d, want %d", requests, tt.requests)
			}
		})
	}
}

func TestRateLimitWait(t *testing.T) {
	errResp := func(header string, retryAfter time.Time) *ErrorResponse {
		e := &ErrorResponse{Response: &http.Response{Header: http.Header{}}}
		if header != "" {
			e.Response.Header.Set("Retry-After", header)
		}
		if !retryAfter.IsZero() {
			e.RateLimit = &ErrorRateLimit{RetryAfter: Timestamp{retryAfter}}
		}
		return e
	}
	future := time.Now().Add(time.Hour)

	exact := map[string]struct {
		err     *ErrorResponse
		attempt int
		want    time.Duration
	}{
		"header":                  {errResp("10", future), 0, 10 * time.Second},
		"zero header":             {errResp("0", future), 0, 0},
		"body in the past":        {errResp("", time.Now().Add(-time.Hour)), 0, 0},
		"backoff":                 {errResp("", time.Time{}), 0, time.Second},
		"later backoff":           {errResp("", time.Time{}), 3, 8 * time.Second},
		"invalid header":          {errResp("soon", time.Time{}), 1, 2 * time.Second},
		"negative header":         {errResp("-5", time.Time{}), 0, time.Second},
		"backoff cannot overflow": {errResp("", time.Time{}), 100, 1024 * time.Second},
	}
	for name, tt := range exact {
		t.Run(name, func(t *testing.T) {
			if got := rateLimitWait(tt.err, tt.attempt); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("body", func(t *testing.T) {
		if got := rateLimitWait(errResp("", future), 0); got < 59*time.Minute || got > time.Hour {
			t.Errorf("got %v, want about an hour", got)
		}
	})
}

func TestSleep(t *testing.T) {
	if err := sleep(context.Background(), time.Millisecond); err != nil {
		t.Errorf("err = %v", err)
	}
}
