package incidentio

import (
	"context"
	"fmt"
	"net/http"
)

// Categories accepted when creating an incident status. The API uses older
// names than the dashboard for the first two.
const (
	// IncidentStatusCategoryLive is shown as "Active" in the dashboard.
	IncidentStatusCategoryLive = "live"
	// IncidentStatusCategoryLearning is shown as "Post-incident" in the dashboard.
	IncidentStatusCategoryLearning = "learning"
	IncidentStatusCategoryClosed   = "closed"
)

// IncidentStatusesService handles communication with the incident statuses related methods.
type IncidentStatusesService struct {
	client *Client
}

// CreateIncidentStatusOptions represents the options for creating an incident status.
type CreateIncidentStatusOptions struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Category is one of the IncidentStatusCategory constants.
	Category string `json:"category"`
	// Rank orders the statuses of a category, lowest first, and must be unique
	// within it. The status is added to the end when nil.
	Rank *int `json:"rank,omitempty"`
}

// UpdateIncidentStatusOptions represents the options for updating an incident
// status. Name and Description are required, and the category cannot be changed.
type UpdateIncidentStatusOptions struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Rank orders the statuses of a category, lowest first, and must be unique
	// within it. The status stays where it is when nil.
	Rank *int `json:"rank,omitempty"`
}

// List returns all incident statuses.
func (s *IncidentStatusesService) List(ctx context.Context) ([]*IncidentStatus, *http.Response, error) {
	return getKey[[]*IncidentStatus](ctx, s.client, "GET", "v1/incident_statuses", nil, nil, "incident_statuses")
}

// Get returns a single incident status.
func (s *IncidentStatusesService) Get(ctx context.Context, id string) (*IncidentStatus, *http.Response, error) {
	return getKey[*IncidentStatus](ctx, s.client, "GET", fmt.Sprintf("v1/incident_statuses/%s", id), nil, nil, "incident_status")
}

// Create creates an incident status.
func (s *IncidentStatusesService) Create(ctx context.Context, opts *CreateIncidentStatusOptions) (*IncidentStatus, *http.Response, error) {
	return getKey[*IncidentStatus](ctx, s.client, "POST", "v1/incident_statuses", nil, opts, "incident_status")
}

// Update updates an incident status.
func (s *IncidentStatusesService) Update(ctx context.Context, id string, opts *UpdateIncidentStatusOptions) (*IncidentStatus, *http.Response, error) {
	return getKey[*IncidentStatus](ctx, s.client, "PUT", fmt.Sprintf("v1/incident_statuses/%s", id), nil, opts, "incident_status")
}

// Delete deletes an incident status.
func (s *IncidentStatusesService) Delete(ctx context.Context, id string) (*http.Response, error) {
	return s.client.send(ctx, "DELETE", fmt.Sprintf("v1/incident_statuses/%s", id), nil, nil, nil)
}
