package incidentio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL = "https://api.incident.io/"
	userAgent      = "incidentio-go-client/1.0.0"
)

// Client manages communication with the Incident.io API.
type Client struct {
	client    *http.Client
	BaseURL   *url.URL
	UserAgent string
	apiKey    string
	retry     RetryPolicy
	// sleep waits between retries. Tests replace it.
	sleep func(ctx context.Context, d time.Duration) error

	// Services used for talking to different parts of the Incident.io API.
	Incidents        *IncidentsService
	Severities       *SeveritiesService
	IncidentTypes    *IncidentTypesService
	IncidentRoles    *IncidentRolesService
	IncidentStatuses *IncidentStatusesService

	IncidentUpdates       *IncidentUpdatesService
	IncidentTimelineItems *IncidentTimelineItemsService
	IncidentParticipants  *IncidentParticipantsService

	CustomFields *CustomFieldsService
	Actions      *ActionsService
	Workflows    *WorkflowsService
	Schedules    *SchedulesService
	Users        *UsersService
	Webhooks     *WebhooksService

	Alerts       *AlertsService
	AlertSources *AlertSourcesService
	Escalations  *EscalationsService

	EscalationPaths         *EscalationPathsService
	EscalationPathTemplates *EscalationPathTemplatesService

	CatalogTypes   *CatalogTypesService
	CatalogEntries *CatalogEntriesService
}

// ClientOption allows for functional options to configure the client.
type ClientOption func(*Client)

// WithHTTPClient sets a custom HTTP client.
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *Client) {
		c.client = httpClient
	}
}

// WithBaseURL sets a custom base URL.
func WithBaseURL(baseURL string) ClientOption {
	return func(c *Client) {
		u, _ := url.Parse(baseURL)
		c.BaseURL = u
	}
}

// NewClient returns a new Incident.io API client.
func NewClient(apiKey string, opts ...ClientOption) *Client {
	baseURL, _ := url.Parse(defaultBaseURL)

	c := &Client{
		client:    &http.Client{Timeout: 30 * time.Second},
		BaseURL:   baseURL,
		UserAgent: userAgent,
		apiKey:    apiKey,
		sleep:     sleep,
	}

	// Apply options
	for _, opt := range opts {
		opt(c)
	}

	// Initialize services
	c.Incidents = &IncidentsService{client: c}
	c.Severities = &SeveritiesService{client: c}
	c.IncidentTypes = &IncidentTypesService{client: c}
	c.IncidentRoles = &IncidentRolesService{client: c}
	c.IncidentStatuses = &IncidentStatusesService{client: c}
	c.Alerts = &AlertsService{client: c}
	c.AlertSources = &AlertSourcesService{client: c}
	c.Escalations = &EscalationsService{client: c}
	c.EscalationPaths = &EscalationPathsService{client: c}
	c.EscalationPathTemplates = &EscalationPathTemplatesService{client: c}
	c.CatalogTypes = &CatalogTypesService{client: c}
	c.CatalogEntries = &CatalogEntriesService{client: c}
	c.IncidentUpdates = &IncidentUpdatesService{client: c}
	c.IncidentTimelineItems = &IncidentTimelineItemsService{client: c}
	c.IncidentParticipants = &IncidentParticipantsService{client: c}
	c.CustomFields = &CustomFieldsService{client: c}
	c.Actions = &ActionsService{client: c}
	c.Workflows = &WorkflowsService{client: c}
	c.Schedules = &SchedulesService{client: c}
	c.Users = &UsersService{client: c}
	c.Webhooks = &WebhooksService{client: c}

	return c
}

// NewRequest creates an API request.
func (c *Client) NewRequest(method, urlStr string, body any) (*http.Request, error) {
	u, err := c.BaseURL.Parse(urlStr)
	if err != nil {
		return nil, err
	}

	var buf io.ReadWriter
	if body != nil {
		buf = &bytes.Buffer{}
		enc := json.NewEncoder(buf)
		enc.SetEscapeHTML(false)
		err := enc.Encode(body)
		if err != nil {
			return nil, err
		}
	}

	req, err := http.NewRequest(method, u.String(), buf)
	if err != nil {
		return nil, err
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.apiKey))

	return req, nil
}

// Do sends an API request and returns the API response. It retries requests
// that exceed a rate limit when the client has a RetryPolicy.
func (c *Client) Do(ctx context.Context, req *http.Request, v any) (*http.Response, error) {
	req = req.WithContext(ctx)

	for attempt := 0; ; attempt++ {
		resp, err := c.do(req, v)
		wait, ok := c.retryWait(ctx, req, err, attempt)
		if !ok {
			return resp, err
		}
		if err := c.sleep(ctx, wait); err != nil {
			return resp, err
		}
		if req.GetBody != nil {
			if req.Body, err = req.GetBody(); err != nil {
				return resp, err
			}
		}
	}
}

// do sends a single request, decoding the response into v when v is not nil.
func (c *Client) do(req *http.Request, v any) (*http.Response, error) {
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint: errcheck

	err = CheckResponse(resp)
	if err != nil {
		return resp, err
	}

	if v != nil && resp.StatusCode != http.StatusNoContent {
		if w, ok := v.(io.Writer); ok {
			_, _ = io.Copy(w, resp.Body)
		} else {
			err = json.NewDecoder(resp.Body).Decode(v)
		}
	}

	return resp, err
}

// CheckResponse checks the API response for errors.
func CheckResponse(r *http.Response) error {
	if c := r.StatusCode; 200 <= c && c <= 299 {
		return nil
	}

	errorResponse := &ErrorResponse{Response: r}
	data, err := io.ReadAll(r.Body)
	if err == nil && data != nil {
		_ = json.Unmarshal(data, errorResponse)
	}
	if errorResponse.Detail == "" {
		errorResponse.Detail = errorResponse.summary()
	}

	return errorResponse
}

// ErrorResponse represents an error response from the API.
type ErrorResponse struct {
	Response *http.Response `json:"-"`
	Type     string         `json:"type"`
	Status   int            `json:"status"`
	// RequestID identifies the request when contacting incident.io support.
	RequestID string `json:"request_id"`
	// Detail is a summary of the error. The API does not document this field, so
	// CheckResponse fills it with the messages in Errors when it is missing.
	Detail string        `json:"detail"`
	Errors []ErrorDetail `json:"errors"`
	// RateLimit is only set when a rate limit was exceeded.
	RateLimit *ErrorRateLimit `json:"rate_limit,omitempty"`
}

// ErrorDetail is one of the errors that caused a request to fail.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// Detail is not documented by the API. Use Message instead.
	Detail   string            `json:"detail"`
	Metadata map[string]string `json:"metadata,omitempty"`
	Source   ErrorSource       `json:"source"`
}

// ErrorSource points to the request field that caused an error.
type ErrorSource struct {
	Field   string `json:"field"`
	Pointer string `json:"pointer"`
}

// ErrorRateLimit describes the rate limit that a request exceeded.
type ErrorRateLimit struct {
	Name string `json:"name"`
	// Limit is the maximum number of requests per minute.
	Limit      int       `json:"limit"`
	Remaining  int       `json:"remaining"`
	RetryAfter Timestamp `json:"retry_after"`
}

func (r *ErrorResponse) Error() string {
	msg := r.Detail
	if msg == "" {
		msg = r.summary()
	}
	if r.RequestID != "" {
		msg += fmt.Sprintf(" (request ID: %s)", r.RequestID)
	}

	return fmt.Sprintf("%v %v: %d %v",
		r.Response.Request.Method, r.Response.Request.URL,
		r.Response.StatusCode, msg)
}

// summary joins the messages in Errors, each prefixed by the field that caused
// it. Without any, it falls back to the error type and then the HTTP status.
func (r *ErrorResponse) summary() string {
	var msgs []string
	for _, e := range r.Errors {
		switch {
		case e.Message == "":
			continue
		case e.Source.Field != "":
			msgs = append(msgs, e.Source.Field+": "+e.Message)
		default:
			msgs = append(msgs, e.Message)
		}
	}

	switch {
	case len(msgs) > 0:
		return strings.Join(msgs, "; ")
	case r.Type != "":
		return r.Type
	default:
		return http.StatusText(r.Response.StatusCode)
	}
}

// ListOptions specifies the optional parameters to various List methods.
type ListOptions struct {
	PageSize int    `url:"page_size,omitempty"`
	After    string `url:"after,omitempty"`
}

// apply adds the pagination parameters to q. It is safe to call on a nil receiver.
func (o *ListOptions) apply(q url.Values) {
	if o == nil {
		return
	}
	if o.PageSize > 0 {
		q.Set("page_size", strconv.Itoa(o.PageSize))
	}
	if o.After != "" {
		q.Set("after", o.After)
	}
}

// Timestamp is a wrapper around time.Time to handle JSON serialization
type Timestamp struct {
	time.Time
}

// UnmarshalJSON parses a JSON string
func (t *Timestamp) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	parsedTime, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return err
	}
	t.Time = parsedTime
	return nil
}

// MarshalJSON formats the Timestamp as a JSON string in RFC3339 format.
func (t Timestamp) MarshalJSON() ([]byte, error) {
	return json.Marshal(t.Format(time.RFC3339))
}
