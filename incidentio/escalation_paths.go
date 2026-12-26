package incidentio

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/http"
	"net/url"
)

// Kinds of escalation path.
const (
	EscalationPathKindStandalone = "standalone"
	EscalationPathKindTemplated  = "templated"
)

// Types of node in an escalation path. Except for voicemail, each one is
// configured by the field of EscalationPathNode with the same name.
const (
	EscalationPathNodeTypeLevel          = "level"
	EscalationPathNodeTypeNotifyChannel  = "notify_channel"
	EscalationPathNodeTypeIfElse         = "if_else"
	EscalationPathNodeTypeRepeat         = "repeat"
	EscalationPathNodeTypeDelay          = "delay"
	EscalationPathNodeTypeEscalationPath = "escalation_path"
	// EscalationPathNodeTypeVoicemail is only valid in the path of a call route.
	EscalationPathNodeTypeVoicemail = "voicemail"
)

// EscalationPathsService handles communication with the escalation paths related methods.
type EscalationPathsService struct {
	client *Client
}

// WeekdayInterval is a period of time on a day of the week.
type WeekdayInterval struct {
	// Weekday is a lowercase name, such as "monday".
	Weekday string `json:"weekday"`
	// StartTime and EndTime use the 24-hour format, such as "17:00".
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
}

// WeekdayIntervalConfig is a named set of working hours that nodes refer to by ID.
type WeekdayIntervalConfig struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	Timezone         string             `json:"timezone"`
	WeekdayIntervals []*WeekdayInterval `json:"weekday_intervals"`
}

// EscalationPathRepeatConfig describes when to repeat an escalation.
type EscalationPathRepeatConfig struct {
	RepeatAfterSeconds int `json:"repeat_after_seconds"`
	// DelayRepeatOnActivity resets the timer when there is activity in the incident.
	DelayRepeatOnActivity bool `json:"delay_repeat_on_activity"`
}

// EscalationPathTarget is a user, schedule or channel to notify.
type EscalationPathTarget struct {
	// Type is "user", "schedule", "slack_channel" or "msteams_channel".
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`
	// Binding takes the target from a parameter instead of ID. It is only valid
	// in escalation path templates.
	Binding *ParamBinding `json:"binding,omitempty"`
	// InterruptionLevel is "high" or "low".
	InterruptionLevel string `json:"interruption_level"`
	// ScheduleMode selects which users of a schedule to notify, such as "currently_on_call".
	ScheduleMode string `json:"schedule_mode,omitempty"`
	// SelectedRotaID is required by the schedule modes that apply to a single rota.
	SelectedRotaID string `json:"selected_rota_id,omitempty"`
}

// EscalationPathRetryConfig describes how often to page a level again.
type EscalationPathRetryConfig struct {
	// Attempts is the total number of pages, including the first, from 2 to 10.
	Attempts int `json:"attempts"`
	// IntervalSeconds must be divisible by 60.
	IntervalSeconds int `json:"interval_seconds"`
}

// EscalationPathRoundRobinConfig describes how to rotate through the targets of a level.
type EscalationPathRoundRobinConfig struct {
	Enabled bool `json:"enabled"`
	// RotateAfterSeconds is unset when a level sticks with a single target.
	RotateAfterSeconds *int `json:"rotate_after_seconds,omitempty"`
}

// EscalationPathTimeToAck describes how long to wait for an acknowledgement
// before moving to the next node: a number of seconds, or until working hours
// start or end.
type EscalationPathTimeToAck struct {
	TimeToAckSeconds *int `json:"time_to_ack_seconds,omitempty"`
	// TimeToAckIntervalCondition is "active" or "inactive".
	TimeToAckIntervalCondition string `json:"time_to_ack_interval_condition,omitempty"`
	// TimeToAckWeekdayIntervalConfigID is the ID of a WeekdayIntervalConfig.
	TimeToAckWeekdayIntervalConfigID string `json:"time_to_ack_weekday_interval_config_id,omitempty"`
}

// EscalationPathNodeLevel pages a set of users or schedules.
type EscalationPathNodeLevel struct {
	EscalationPathTimeToAck
	Targets []*EscalationPathTarget `json:"targets"`
	// AckMode is "all", or "first" to stop paging the level once someone acknowledges.
	AckMode          string                          `json:"ack_mode,omitempty"`
	RetryConfig      *EscalationPathRetryConfig      `json:"retry_config,omitempty"`
	RoundRobinConfig *EscalationPathRoundRobinConfig `json:"round_robin_config,omitempty"`
}

// EscalationPathNodeNotifyChannel sends the escalation to chat channels.
type EscalationPathNodeNotifyChannel struct {
	EscalationPathTimeToAck
	Targets []*EscalationPathTarget `json:"targets"`
}

// EscalationPathNodeIfElse branches on conditions, which can only use the
// subject "escalation.urgency".
type EscalationPathNodeIfElse struct {
	Conditions []*Condition          `json:"conditions,omitempty"`
	ThenPath   []*EscalationPathNode `json:"then_path"`
	ElsePath   []*EscalationPathNode `json:"else_path"`
}

// MarshalJSON encodes empty branches as empty lists, because the API requires both.
func (n EscalationPathNodeIfElse) MarshalJSON() ([]byte, error) {
	type plain EscalationPathNodeIfElse
	if n.ThenPath == nil {
		n.ThenPath = []*EscalationPathNode{}
	}
	if n.ElsePath == nil {
		n.ElsePath = []*EscalationPathNode{}
	}
	return json.Marshal(plain(n))
}

// EscalationPathNodeRepeat goes back to a previous node.
type EscalationPathNodeRepeat struct {
	// ToNode is the ID of the node to repeat from.
	ToNode      string `json:"to_node"`
	RepeatTimes int    `json:"repeat_times"`
}

// EscalationPathNodeDelay waits before moving to the next node: for a number of
// seconds, or until working hours start or end.
type EscalationPathNodeDelay struct {
	DelaySeconds *int `json:"delay_seconds,omitempty"`
	// DelayIntervalCondition is "active" or "inactive".
	DelayIntervalCondition string `json:"delay_interval_condition,omitempty"`
	// DelayWeekdayIntervalConfigID is the ID of a WeekdayIntervalConfig.
	DelayWeekdayIntervalConfigID string `json:"delay_weekday_interval_config_id,omitempty"`
}

// EscalationPathNodeEscalationPath continues with another escalation path.
type EscalationPathNodeEscalationPath struct {
	EscalationPathID string `json:"escalation_path_id"`
}

// EscalationPathNode is a step of an escalation path or template. Set the field
// that matches Type.
type EscalationPathNode struct {
	// ID is unique within the path, so that other nodes can refer to it.
	ID string `json:"id"`
	// Type is one of the EscalationPathNodeType constants.
	Type           string                            `json:"type"`
	Level          *EscalationPathNodeLevel          `json:"level,omitempty"`
	NotifyChannel  *EscalationPathNodeNotifyChannel  `json:"notify_channel,omitempty"`
	IfElse         *EscalationPathNodeIfElse         `json:"if_else,omitempty"`
	Repeat         *EscalationPathNodeRepeat         `json:"repeat,omitempty"`
	Delay          *EscalationPathNodeDelay          `json:"delay,omitempty"`
	EscalationPath *EscalationPathNodeEscalationPath `json:"escalation_path,omitempty"`
}

// EscalationPath describes who to page, in which order.
type EscalationPath struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is EscalationPathKindStandalone or EscalationPathKindTemplated.
	Kind string `json:"kind"`
	// Path and WorkingHours are empty for a templated path, which takes them
	// from its template.
	Path         []*EscalationPathNode       `json:"path"`
	WorkingHours []*WeekdayIntervalConfig    `json:"working_hours,omitempty"`
	RepeatConfig *EscalationPathRepeatConfig `json:"repeat_config,omitempty"`
	TeamIDs      []string                    `json:"team_ids"`
	// TemplateID and ParamBindings are only set for a templated path.
	TemplateID    string                   `json:"template_id,omitempty"`
	ParamBindings map[string]*ParamBinding `json:"param_bindings,omitempty"`
	// CurrentResponders are the users who are on call for this path.
	CurrentResponders []*User `json:"current_responders,omitempty"`
}

// EscalationPathListOptions represents the options for listing escalation paths.
type EscalationPathListOptions struct {
	ListOptions
}

// CreateEscalationPathOptions represents the options for creating an escalation path.
type CreateEscalationPathOptions struct {
	Name string `json:"name"`
	// Kind is EscalationPathKindStandalone or EscalationPathKindTemplated.
	Kind string `json:"kind,omitempty"`
	// Path is required, except for a templated path.
	Path         []*EscalationPathNode       `json:"path"`
	WorkingHours []*WeekdayIntervalConfig    `json:"working_hours,omitempty"`
	RepeatConfig *EscalationPathRepeatConfig `json:"repeat_config,omitempty"`
	// TeamIDs is required when teams have an escalation paths attribute.
	TeamIDs []string `json:"team_ids,omitempty"`
	// TemplateID is required for a templated path.
	TemplateID string `json:"template_id,omitempty"`
	// ParamBindings are the values for the template's parameters, by name.
	ParamBindings map[string]*ParamBinding `json:"param_bindings,omitempty"`
}

// UpdateEscalationPathOptions represents the options for updating an escalation
// path. Set every field to keep, because the whole path is replaced.
type UpdateEscalationPathOptions CreateEscalationPathOptions

// escalationPathNodes returns the nodes to send. The API requires a list, which
// is only empty for templated paths. For others, a nil path is left as null, so
// that forgetting it is an error instead of removing every node.
func escalationPathNodes(kind string, path []*EscalationPathNode) []*EscalationPathNode {
	if path == nil && kind == EscalationPathKindTemplated {
		return []*EscalationPathNode{}
	}
	return path
}

// query encodes the options as query parameters. It is safe to call on a nil receiver.
func (opts *EscalationPathListOptions) query() url.Values {
	q := url.Values{}
	if opts != nil {
		opts.apply(q)
	}

	return q
}

// List returns escalation paths.
func (s *EscalationPathsService) List(ctx context.Context, opts *EscalationPathListOptions) ([]*EscalationPath, *http.Response, error) {
	return getKey[[]*EscalationPath](ctx, s.client, "GET", "v3/escalation_paths", opts.query(), nil, "escalation_paths")
}

// ListAll iterates over all escalation paths, fetching pages as needed. It starts
// after opts.After when set, and stops at the first error.
func (s *EscalationPathsService) ListAll(ctx context.Context, opts *EscalationPathListOptions) iter.Seq2[*EscalationPath, error] {
	return listAll[*EscalationPath](ctx, s.client, "v3/escalation_paths", opts.query(), "escalation_paths")
}

// Get returns a single escalation path.
func (s *EscalationPathsService) Get(ctx context.Context, id string) (*EscalationPath, *http.Response, error) {
	return getKey[*EscalationPath](ctx, s.client, "GET", fmt.Sprintf("v3/escalation_paths/%s", id), nil, nil, "escalation_path")
}

// Create creates an escalation path.
func (s *EscalationPathsService) Create(ctx context.Context, opts *CreateEscalationPathOptions) (*EscalationPath, *http.Response, error) {
	body := opts
	if opts != nil {
		cp := *opts
		cp.Path = escalationPathNodes(opts.Kind, opts.Path)
		body = &cp
	}

	return getKey[*EscalationPath](ctx, s.client, "POST", "v3/escalation_paths", nil, body, "escalation_path")
}

// Update replaces an escalation path.
func (s *EscalationPathsService) Update(ctx context.Context, id string, opts *UpdateEscalationPathOptions) (*EscalationPath, *http.Response, error) {
	body := opts
	if opts != nil {
		cp := *opts
		cp.Path = escalationPathNodes(opts.Kind, opts.Path)
		body = &cp
	}

	return getKey[*EscalationPath](ctx, s.client, "PUT", fmt.Sprintf("v3/escalation_paths/%s", id), nil, body, "escalation_path")
}

// Delete archives an escalation path.
func (s *EscalationPathsService) Delete(ctx context.Context, id string) (*http.Response, error) {
	return s.client.send(ctx, "DELETE", fmt.Sprintf("v3/escalation_paths/%s", id), nil, nil, nil)
}
