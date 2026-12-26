package incidentio

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"
)

const escalationJSON = `{
	"id": "esc1",
	"title": "Database CPU is high",
	"description": "Above 90%",
	"status": "acked",
	"escalation_path_id": "path1",
	"creator": {"alert": {"id": "al1", "title": "CPU"}},
	"urgency": {"id": "urg1", "name": "High"},
	"events": [
		{"id": "ev1", "event": "notified_users", "occurred_at": "2024-01-01T00:00:00Z",
		 "interruption_level": "high", "users": [{"id": "u1", "name": "Lisa", "role": "owner"}]},
		{"id": "ev2", "event": "notified_channels", "occurred_at": "2024-01-01T00:01:00Z",
		 "channels": [{"slack_channel_id": "C1", "slack_team_id": "T1"}]}
	],
	"related_incidents": [{"id": "inc1", "external_id": 123, "name": "Sad database",
		"reference": "INC-123", "status_category": "active", "visibility": "public"}],
	"related_alerts": [` + alertJSON + `],
	"created_at": "2024-01-01T00:00:00Z",
	"updated_at": "2024-01-02T00:00:00.801578Z"
}`

func TestEscalationsService_List(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalations", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testQuery(t, r, url.Values{
			"page_size":                    {"10"},
			"after":                        {"esc0"},
			"escalation_path[one_of]":      {"path1"},
			"status[one_of]":               {"triggered", "acked"},
			"urgency[not_in]":              {"urg2"},
			"alert[one_of]":                {"al1"},
			"incident[not_in]":             {"inc2"},
			"created_at[gte]":              {"2024-01-01"},
			"updated_at[date_range]":       {"2024-01-01~2024-01-31"},
			"idempotency_key[starts_with]": {"team-a:"},
		})
		_, _ = io.WriteString(w, `{"escalations":[`+escalationJSON+`]}`)
	})

	got, _, err := client.Escalations.List(context.Background(), &EscalationListOptions{
		ListOptions:    ListOptions{PageSize: 10, After: "esc0"},
		EscalationPath: Filter{"one_of": {"path1"}},
		Status:         Filter{"one_of": {"triggered", "acked"}},
		Urgency:        Filter{"not_in": {"urg2"}},
		Alert:          Filter{"one_of": {"al1"}},
		Incident:       Filter{"not_in": {"inc2"}},
		CreatedAt:      Filter{"gte": {"2024-01-01"}},
		UpdatedAt:      Filter{"date_range": {"2024-01-01~2024-01-31"}},
		IdempotencyKey: Filter{"starts_with": {"team-a:"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "esc1" {
		t.Errorf("unexpected escalations: %+v", got)
	}
}

func TestEscalationsService_Get(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalations/esc1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = io.WriteString(w, `{"escalation":`+escalationJSON+`}`)
	})

	e, _, err := client.Escalations.Get(context.Background(), "esc1")
	if err != nil {
		t.Fatal(err)
	}
	if e.Status != "acked" || e.EscalationPathID != "path1" || e.Urgency.ID != "urg1" || e.UpdatedAt.IsZero() {
		t.Errorf("unexpected escalation: %+v", e)
	}
	if e.Creator.Alert == nil || e.Creator.Alert.ID != "al1" {
		t.Errorf("creator not decoded: %+v", e.Creator)
	}
	if len(e.Events) != 2 || e.Events[0].InterruptionLevel != "high" || e.Events[0].Users[0].ID != "u1" ||
		e.Events[1].Channels[0].SlackChannelID != "C1" {
		t.Errorf("events not decoded: %+v", e.Events)
	}
	if len(e.RelatedIncidents) != 1 || e.RelatedIncidents[0].ExternalID != 123 {
		t.Errorf("related incidents not decoded: %+v", e.RelatedIncidents)
	}
	if len(e.RelatedAlerts) != 1 || e.RelatedAlerts[0].ID != "al1" {
		t.Errorf("related alerts not decoded: %+v", e.RelatedAlerts)
	}
}

func TestEscalationsService_Create(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalations", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "POST")
		testBody(t, r, map[string]any{
			"idempotency_key":    "key1",
			"title":              "Help",
			"description":        "Details",
			"escalation_path_id": "path1",
			"incident_id":        "inc1",
			"urgency_id":         "urg1",
		})
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"escalation":`+escalationJSON+`}`)
	})

	got, _, err := client.Escalations.Create(context.Background(), &CreateEscalationOptions{
		IdempotencyKey:   "key1",
		Title:            "Help",
		Description:      "Details",
		EscalationPathID: "path1",
		IncidentID:       "inc1",
		UrgencyID:        "urg1",
	})
	if err != nil || got.ID != "esc1" {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestEscalationsService_Create_GeneratesIdempotencyKey(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalations", func(w http.ResponseWriter, r *http.Request) {
		var body CreateEscalationOptions
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.IdempotencyKey == "" {
			t.Error("idempotency_key is empty")
		}
		if !reflect.DeepEqual(body.UserIDs, []string{"u1"}) {
			t.Errorf("user_ids = %v", body.UserIDs)
		}
		_, _ = io.WriteString(w, `{"escalation":`+escalationJSON+`}`)
	})

	opts := &CreateEscalationOptions{Title: "Help", UserIDs: []string{"u1"}}
	if _, _, err := client.Escalations.Create(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if opts.IdempotencyKey != "" {
		t.Error("Create modified the caller's options")
	}
}

func TestEscalationsService_Reassign(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalations/esc0/actions/reassign", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "POST")
		// An explicit false must be sent: the API defaults to true.
		testBody(t, r, map[string]any{"user_ids": []any{"u1"}, "resolve_original": false})
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"escalation":`+escalationJSON+`}`)
	})

	resolve := false
	got, _, err := client.Escalations.Reassign(context.Background(), "esc0", &ReassignEscalationOptions{
		UserIDs:         []string{"u1"},
		ResolveOriginal: &resolve,
	})
	if err != nil || got.ID != "esc1" {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestEscalationsService_Respond(t *testing.T) {
	tests := map[string]struct {
		opts *RespondEscalationOptions
		body map[string]any
	}{
		"ack": {
			&RespondEscalationOptions{Response: EscalationResponseAck},
			map[string]any{"response": "ack"},
		},
		"snooze": {
			&RespondEscalationOptions{
				Response: EscalationResponseSnooze,
				SnoozeDetails: &EscalationSnoozeDetails{
					SnoozeUntil: Timestamp{time.Date(2024, 1, 1, 9, 0, 0, 0, time.UTC)},
					Reason:      "Known issue",
				},
			},
			map[string]any{
				"response":       "snooze",
				"snooze_details": map[string]any{"snooze_until": "2024-01-01T09:00:00Z", "reason": "Known issue"},
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			client, mux, _, teardown := setup()
			defer teardown()

			called := false
			mux.HandleFunc("/v3/escalations/esc1/actions/respond", func(_ http.ResponseWriter, r *http.Request) {
				called = true
				testMethod(t, r, "POST")
				testBody(t, r, tt.body)
			})

			if _, err := client.Escalations.Respond(context.Background(), "esc1", tt.opts); err != nil {
				t.Fatal(err)
			}
			if !called {
				t.Error("endpoint was not called")
			}
		})
	}
}

func TestEscalationsService_Cancel(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	called := false
	mux.HandleFunc("/v3/escalations/esc1/actions/cancel", func(_ http.ResponseWriter, r *http.Request) {
		called = true
		testMethod(t, r, "POST")
	})

	if _, err := client.Escalations.Cancel(context.Background(), "esc1"); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("endpoint was not called")
	}
}

func TestEscalationsService_CheckPermissions(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalations/esc1/actions/check_permissions", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "POST")
		testBody(t, r, map[string]any{"user_ids": []any{"u1", "u2"}})
		_, _ = io.WriteString(w, `{"response_options": [
			{"user_id": "u1", "available_actions": ["ack", "snooze"]},
			{"user_id": "u2", "available_actions": []}
		]}`)
	})

	got, _, err := client.Escalations.CheckPermissions(context.Background(), "esc1", []string{"u1", "u2"})
	if err != nil {
		t.Fatal(err)
	}
	want := []*EscalationUserResponseOptions{
		{UserID: "u1", AvailableActions: []string{"ack", "snooze"}},
		{UserID: "u2", AvailableActions: []string{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
