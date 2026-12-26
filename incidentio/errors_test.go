package incidentio

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"
)

// getError returns the error produced by an API response.
func getError(t *testing.T, status int, body string) *ErrorResponse {
	t.Helper()

	client, closeServer := newTestClient(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
	defer closeServer()

	_, _, err := client.Incidents.Get(context.Background(), "inc1")
	var errResp *ErrorResponse
	if !errors.As(err, &errResp) {
		t.Fatalf("error = %v (%T), want *ErrorResponse", err, err)
	}
	return errResp
}

func TestErrorResponse_Messages(t *testing.T) {
	tests := map[string]struct {
		status int
		body   string
		detail string
		suffix string // of Error(), after the URL
	}{
		"single error": {
			http.StatusUnauthorized,
			`{"type":"authentication_error","status":401,"request_id":"8JNZoeny","errors":[{"code":"missing_authorization_material","message":"No authorization material provided in request"}]}`,
			"No authorization material provided in request",
			": 401 No authorization material provided in request (request ID: 8JNZoeny)",
		},
		"several errors": {
			http.StatusUnprocessableEntity,
			`{"type":"validation_error","errors":[{"code":"required","message":"is required","source":{"field":"name","pointer":"/name"}},{"code":"other","message":"Something else"}]}`,
			"name: is required; Something else",
			": 422 name: is required; Something else",
		},
		"explicit detail": {
			http.StatusNotFound,
			`{"type":"not_found","detail":"Incident not found","errors":[{"code":"x","message":"ignored"}]}`,
			"Incident not found",
			": 404 Incident not found",
		},
		"no messages": {
			http.StatusConflict,
			`{"type":"conflict","errors":[{"code":"x"}]}`,
			"conflict",
			": 409 conflict",
		},
		"not JSON": {
			http.StatusBadGateway,
			`<html>`,
			"Bad Gateway",
			": 502 Bad Gateway",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := getError(t, tt.status, tt.body)
			if err.Detail != tt.detail {
				t.Errorf("Detail = %q, want %q", err.Detail, tt.detail)
			}
			want := "GET " + err.Response.Request.URL.String() + tt.suffix
			if got := err.Error(); got != want {
				t.Errorf("Error() = %q, want %q", got, want)
			}
		})
	}
}

func TestErrorResponse_Fields(t *testing.T) {
	err := getError(t, http.StatusTooManyRequests, `{
		"type": "too_many_requests",
		"status": 429,
		"request_id": "2T1p0e3j",
		"errors": [{
			"code": "rate_limited",
			"message": "Too many requests",
			"metadata": {"key": "value"},
			"source": {"field": "default_call_url", "pointer": "/settings/default_call_url"}
		}],
		"rate_limit": {"name": "client_ip", "limit": 100, "remaining": 0, "retry_after": "2024-01-01T00:00:00Z"}
	}`)

	if err.Type != "too_many_requests" || err.Status != 429 || err.RequestID != "2T1p0e3j" {
		t.Errorf("unexpected error response: %+v", err)
	}
	if len(err.Errors) != 1 {
		t.Fatalf("Errors = %+v, want one", err.Errors)
	}
	e := err.Errors[0]
	if e.Code != "rate_limited" || e.Message != "Too many requests" || e.Metadata["key"] != "value" ||
		e.Source.Field != "default_call_url" || e.Source.Pointer != "/settings/default_call_url" {
		t.Errorf("error not decoded: %+v", e)
	}
	rl := err.RateLimit
	if rl == nil {
		t.Fatal("RateLimit is nil")
	}
	if rl.Name != "client_ip" || rl.Limit != 100 || rl.Remaining != 0 ||
		!rl.RetryAfter.Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("rate limit not decoded: %+v", rl)
	}
}

func TestErrorResponse_Error_WithoutDetail(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "https://api.incident.io/v2/users", nil)
	err := &ErrorResponse{
		Response: &http.Response{Request: req, StatusCode: http.StatusBadRequest},
		Errors:   []ErrorDetail{{Message: "bad"}},
	}
	if got, want := err.Error(), "GET https://api.incident.io/v2/users: 400 bad"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
