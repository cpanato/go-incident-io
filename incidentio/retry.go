package incidentio

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"
)

const (
	defaultRetryMaxWait = time.Minute
	retryBaseWait       = time.Second
)

// RetryPolicy describes how to retry requests that exceed a rate limit.
type RetryPolicy struct {
	// MaxRetries is the number of retries after the first request. Zero disables them.
	MaxRetries int
	// MaxWait is the longest time to wait before a single retry. When the API
	// asks to wait for longer, the error is returned instead. It defaults to one minute.
	MaxWait time.Duration
}

// WithRetryPolicy retries requests rejected with 429 Too Many Requests, after
// the time given by the API. Other errors are not retried. Retries are off by
// default.
//
// When the deadline of the context would pass before the retry, the rate limit
// error is returned straight away.
func WithRetryPolicy(p RetryPolicy) ClientOption {
	return func(c *Client) {
		if p.MaxWait <= 0 {
			p.MaxWait = defaultRetryMaxWait
		}
		c.retry = p
	}
}

// retryWait returns how long to wait before retrying req, and whether to retry
// it at all. attempt is the number of retries already made.
func (c *Client) retryWait(ctx context.Context, req *http.Request, err error, attempt int) (time.Duration, bool) {
	var errResp *ErrorResponse
	if attempt >= c.retry.MaxRetries || !errors.As(err, &errResp) ||
		errResp.Response.StatusCode != http.StatusTooManyRequests {
		return 0, false
	}
	if req.Body != nil && req.Body != http.NoBody && req.GetBody == nil {
		return 0, false // the body was consumed and cannot be sent again
	}

	wait := rateLimitWait(errResp, attempt)
	if wait > c.retry.MaxWait {
		return 0, false
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= wait {
		return 0, false
	}
	return wait, true
}

// rateLimitWait returns how long the API asked to wait. Without a valid answer,
// it doubles the wait on every attempt.
func rateLimitWait(errResp *ErrorResponse, attempt int) time.Duration {
	if s, err := strconv.ParseInt(errResp.Response.Header.Get("Retry-After"), 10, 32); err == nil && s >= 0 {
		return time.Duration(s) * time.Second
	}
	if rl := errResp.RateLimit; rl != nil && !rl.RetryAfter.IsZero() {
		return max(time.Until(rl.RetryAfter.Time), 0)
	}
	// Limit the shift so that the wait cannot overflow.
	return retryBaseWait << min(attempt, 10)
}

// sleep waits for d, or until ctx is done.
func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
