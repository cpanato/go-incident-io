package incidentio

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/http"
	"net/url"
)

// EscalationPathTemplatesService handles communication with the escalation path templates related methods.
type EscalationPathTemplatesService struct {
	client *Client
}

// EscalationPathTemplateParam is a parameter that each templated path binds a value to.
type EscalationPathTemplateParam struct {
	Name         string        `json:"name"`
	Label        string        `json:"label"`
	Description  string        `json:"description"`
	Type         string        `json:"type"`
	Array        bool          `json:"array"`
	Optional     bool          `json:"optional"`
	DefaultValue *ParamBinding `json:"default_value,omitempty"`
	// AllowedValueTypes limits the kinds of binding offered in the dashboard.
	AllowedValueTypes []string `json:"allowed_value_types,omitempty"`
}

// EscalationPathTemplate is a reusable definition of an escalation path.
type EscalationPathTemplate struct {
	ID           string                         `json:"id"`
	Name         string                         `json:"name"`
	Description  string                         `json:"description,omitempty"`
	Params       []*EscalationPathTemplateParam `json:"params"`
	Path         []*EscalationPathNode          `json:"path"`
	WorkingHours []*WeekdayIntervalConfig       `json:"working_hours,omitempty"`
	RepeatConfig *EscalationPathRepeatConfig    `json:"repeat_config,omitempty"`
	// Expressions back the bindings of the template's targets. The API accepts
	// them in a different format, so they cannot be sent back as they are.
	Expressions json.RawMessage `json:"expressions,omitempty"`
	// HasHistoricalEscalationPathVersions reports whether a previous version of an
	// escalation path uses the template. Archiving it prevents restoring them.
	HasHistoricalEscalationPathVersions bool `json:"has_historical_escalation_path_versions"`
}

// EscalationPathTemplateListOptions represents the options for listing escalation path templates.
type EscalationPathTemplateListOptions struct {
	ListOptions
	Search string
}

// CreateEscalationPathTemplateOptions represents the options for creating an escalation path template.
type CreateEscalationPathTemplateOptions struct {
	Name         string                         `json:"name"`
	Description  string                         `json:"description,omitempty"`
	Params       []*EscalationPathTemplateParam `json:"params,omitempty"`
	Path         []*EscalationPathNode          `json:"path"`
	WorkingHours []*WeekdayIntervalConfig       `json:"working_hours,omitempty"`
	RepeatConfig *EscalationPathRepeatConfig    `json:"repeat_config,omitempty"`
	Expressions  json.RawMessage                `json:"expressions,omitempty"`
}

// UpdateEscalationPathTemplateOptions represents the options for updating an
// escalation path template. Set every field to keep, because the whole template
// is replaced.
type UpdateEscalationPathTemplateOptions CreateEscalationPathTemplateOptions

// query encodes the options as query parameters. It is safe to call on a nil receiver.
func (opts *EscalationPathTemplateListOptions) query() url.Values {
	q := url.Values{}
	if opts != nil {
		opts.apply(q)
		if opts.Search != "" {
			q.Set("search", opts.Search)
		}
	}

	return q
}

// List returns active escalation path templates.
func (s *EscalationPathTemplatesService) List(ctx context.Context, opts *EscalationPathTemplateListOptions) ([]*EscalationPathTemplate, *http.Response, error) {
	return getKey[[]*EscalationPathTemplate](ctx, s.client, "GET", "v3/escalation_path_templates", opts.query(), nil, "escalation_path_templates")
}

// ListAll iterates over all active escalation path templates, fetching pages as
// needed. It starts after opts.After when set, and stops at the first error.
func (s *EscalationPathTemplatesService) ListAll(ctx context.Context, opts *EscalationPathTemplateListOptions) iter.Seq2[*EscalationPathTemplate, error] {
	return listAll[*EscalationPathTemplate](ctx, s.client, "v3/escalation_path_templates", opts.query(), "escalation_path_templates")
}

// Get returns a single escalation path template.
func (s *EscalationPathTemplatesService) Get(ctx context.Context, id string) (*EscalationPathTemplate, *http.Response, error) {
	return getKey[*EscalationPathTemplate](ctx, s.client, "GET", fmt.Sprintf("v3/escalation_path_templates/%s", id), nil, nil, "escalation_path_template")
}

// Create creates an escalation path template.
func (s *EscalationPathTemplatesService) Create(ctx context.Context, opts *CreateEscalationPathTemplateOptions) (*EscalationPathTemplate, *http.Response, error) {
	return getKey[*EscalationPathTemplate](ctx, s.client, "POST", "v3/escalation_path_templates", nil, opts, "escalation_path_template")
}

// Update replaces an escalation path template.
func (s *EscalationPathTemplatesService) Update(ctx context.Context, id string, opts *UpdateEscalationPathTemplateOptions) (*EscalationPathTemplate, *http.Response, error) {
	return getKey[*EscalationPathTemplate](ctx, s.client, "PUT", fmt.Sprintf("v3/escalation_path_templates/%s", id), nil, opts, "escalation_path_template")
}

// Delete archives an escalation path template.
func (s *EscalationPathTemplatesService) Delete(ctx context.Context, id string) (*http.Response, error) {
	return s.client.send(ctx, "DELETE", fmt.Sprintf("v3/escalation_path_templates/%s", id), nil, nil, nil)
}
