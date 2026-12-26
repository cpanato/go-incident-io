package incidentio

import (
	"context"
	"fmt"
	"iter"
	"net/http"
	"net/url"
)

// Responses accepted by EscalationsService.Respond.
const (
	EscalationResponseAck    = "ack"
	EscalationResponseNack   = "nack"
	EscalationResponseSnooze = "snooze"
)

// EscalationsService handles communication with the escalations related methods.
type EscalationsService struct {
	client *Client
}

// EscalationUrgency is the urgency an escalation pages at.
type EscalationUrgency struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// EscalationChannel is a chat channel notified by an escalation.
type EscalationChannel struct {
	SlackChannelID          string `json:"slack_channel_id,omitempty"`
	SlackTeamID             string `json:"slack_team_id,omitempty"`
	MicrosoftTeamsChannelID string `json:"microsoft_teams_channel_id,omitempty"`
	MicrosoftTeamsTeamID    string `json:"microsoft_teams_team_id,omitempty"`
}

// EscalationEvent is an entry in the history of an escalation.
type EscalationEvent struct {
	ID         string    `json:"id"`
	Event      string    `json:"event"`
	OccurredAt Timestamp `json:"occurred_at"`
	// InterruptionLevel is "high" or "low", and only set for notified_users events.
	InterruptionLevel string `json:"interruption_level,omitempty"`
	// Users is only set for notified_users and acked events.
	Users []*User `json:"users,omitempty"`
	// Channels is only set for notified_channels events.
	Channels []*EscalationChannel `json:"channels,omitempty"`
}

// EscalationIncident is the summary of an incident related to an escalation.
type EscalationIncident struct {
	ID             string `json:"id"`
	ExternalID     int64  `json:"external_id"`
	Name           string `json:"name"`
	Reference      string `json:"reference"`
	StatusCategory string `json:"status_category"`
	Summary        string `json:"summary,omitempty"`
	Visibility     string `json:"visibility"`
}

// Escalation represents a page sent through an escalation path or directly to users.
type Escalation struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	Description      string `json:"description"`
	Status           string `json:"status"`
	EscalationPathID string `json:"escalation_path_id,omitempty"`
	// Creator is the alert, user or workflow that created the escalation.
	Creator          *Actor                `json:"creator"`
	Urgency          *EscalationUrgency    `json:"urgency"`
	Events           []*EscalationEvent    `json:"events"`
	RelatedIncidents []*EscalationIncident `json:"related_incidents"`
	// RelatedAlerts does not include alert attributes or tags.
	RelatedAlerts []*Alert  `json:"related_alerts"`
	CreatedAt     Timestamp `json:"created_at"`
	UpdatedAt     Timestamp `json:"updated_at"`
}

// EscalationListOptions represents the options for listing escalations.
type EscalationListOptions struct {
	ListOptions
	EscalationPath Filter
	Status         Filter
	Urgency        Filter
	Alert          Filter
	Incident       Filter
	CreatedAt      Filter
	UpdatedAt      Filter
	// IdempotencyKey accepts the "is" and "starts_with" operators.
	IdempotencyKey Filter
}

// CreateEscalationOptions represents the options for creating an escalation.
// Set either EscalationPathID or UserIDs, but not both.
type CreateEscalationOptions struct {
	// IdempotencyKey makes creation safe to retry. A random key is generated when empty.
	IdempotencyKey   string   `json:"idempotency_key"`
	Title            string   `json:"title"`
	Description      string   `json:"description,omitempty"`
	EscalationPathID string   `json:"escalation_path_id,omitempty"`
	UserIDs          []string `json:"user_ids,omitempty"`
	IncidentID       string   `json:"incident_id,omitempty"`
	// UrgencyID defaults to the most urgent escalation urgency.
	UrgencyID string `json:"urgency_id,omitempty"`
}

// ReassignEscalationOptions represents the options for reassigning an escalation.
// Set either EscalationPathID or UserIDs, but not both.
type ReassignEscalationOptions struct {
	EscalationPathID string   `json:"escalation_path_id,omitempty"`
	UserIDs          []string `json:"user_ids,omitempty"`
	// Title and Description default to those of the original escalation.
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	// ResolveOriginal defaults to true, which stops the original escalation paging.
	ResolveOriginal *bool `json:"resolve_original,omitempty"`
}

// EscalationSnoozeDetails describes how long to snooze an escalation for.
type EscalationSnoozeDetails struct {
	SnoozeUntil Timestamp `json:"snooze_until"`
	Reason      string    `json:"reason,omitempty"`
}

// RespondEscalationOptions represents the options for responding to an escalation.
type RespondEscalationOptions struct {
	// Response is one of the EscalationResponse constants. API keys cannot
	// respond with EscalationResponseNack in their own right.
	Response      string                   `json:"response"`
	SnoozeDetails *EscalationSnoozeDetails `json:"snooze_details,omitempty"`
}

// EscalationUserResponseOptions lists the responses a user can give to an escalation.
type EscalationUserResponseOptions struct {
	UserID string `json:"user_id"`
	// AvailableActions is empty when the user cannot respond.
	AvailableActions []string `json:"available_actions"`
}

type checkEscalationPermissionsPayload struct {
	UserIDs []string `json:"user_ids"`
}

// query encodes the options as query parameters. It is safe to call on a nil receiver.
func (opts *EscalationListOptions) query() url.Values {
	q := url.Values{}
	if opts != nil {
		opts.apply(q)
		for name, f := range map[string]Filter{
			"escalation_path": opts.EscalationPath,
			"status":          opts.Status,
			"urgency":         opts.Urgency,
			"alert":           opts.Alert,
			"incident":        opts.Incident,
			"created_at":      opts.CreatedAt,
			"updated_at":      opts.UpdatedAt,
			"idempotency_key": opts.IdempotencyKey,
		} {
			addFilter(q, name, f)
		}
	}

	return q
}

// List returns escalations.
func (s *EscalationsService) List(ctx context.Context, opts *EscalationListOptions) ([]*Escalation, *http.Response, error) {
	return getKey[[]*Escalation](ctx, s.client, "GET", "v3/escalations", opts.query(), nil, "escalations")
}

// ListAll iterates over all escalations, fetching pages as needed. It starts
// after opts.After when set, and stops at the first error.
func (s *EscalationsService) ListAll(ctx context.Context, opts *EscalationListOptions) iter.Seq2[*Escalation, error] {
	return listAll[*Escalation](ctx, s.client, "v3/escalations", opts.query(), "escalations")
}

// Get returns a single escalation.
func (s *EscalationsService) Get(ctx context.Context, id string) (*Escalation, *http.Response, error) {
	return getKey[*Escalation](ctx, s.client, "GET", fmt.Sprintf("v3/escalations/%s", id), nil, nil, "escalation")
}

// Create pages people through an escalation path, or directly. The API limits
// it to 60 requests per minute; send alert events for automated alerts instead.
func (s *EscalationsService) Create(ctx context.Context, opts *CreateEscalationOptions) (*Escalation, *http.Response, error) {
	body := opts
	if opts != nil && opts.IdempotencyKey == "" {
		key, err := newIdempotencyKey()
		if err != nil {
			return nil, nil, err
		}
		cp := *opts
		cp.IdempotencyKey = key
		body = &cp
	}

	return getKey[*Escalation](ctx, s.client, "POST", "v3/escalations", nil, body, "escalation")
}

// Reassign creates a new escalation from an existing one, aimed at different
// targets, and returns it. An escalation can only be reassigned once.
func (s *EscalationsService) Reassign(ctx context.Context, id string, opts *ReassignEscalationOptions) (*Escalation, *http.Response, error) {
	return getKey[*Escalation](ctx, s.client, "POST", fmt.Sprintf("v3/escalations/%s/actions/reassign", id), nil, opts, "escalation")
}

// Respond acknowledges, declines or snoozes an escalation.
func (s *EscalationsService) Respond(ctx context.Context, id string, opts *RespondEscalationOptions) (*http.Response, error) {
	return s.client.send(ctx, "POST", fmt.Sprintf("v3/escalations/%s/actions/respond", id), nil, opts, nil)
}

// Cancel stops an escalation from paging any further. Cancelling an already
// cancelled escalation is a no-op.
func (s *EscalationsService) Cancel(ctx context.Context, id string) (*http.Response, error) {
	return s.client.send(ctx, "POST", fmt.Sprintf("v3/escalations/%s/actions/cancel", id), nil, nil, nil)
}

// CheckPermissions returns the responses each user can currently give to an
// escalation, in the order of userIDs.
func (s *EscalationsService) CheckPermissions(ctx context.Context, id string, userIDs []string) ([]*EscalationUserResponseOptions, *http.Response, error) {
	if userIDs == nil {
		userIDs = []string{}
	}

	return getKey[[]*EscalationUserResponseOptions](ctx, s.client, "POST", fmt.Sprintf("v3/escalations/%s/actions/check_permissions", id), nil, checkEscalationPermissionsPayload{UserIDs: userIDs}, "response_options")
}
