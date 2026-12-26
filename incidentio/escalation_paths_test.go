package incidentio

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

// Nodes shared by the request and response formats, which only differ in conditions.
const (
	escalationPathNodesFormat = `[
		{"id": "n1", "type": "if_else", "if_else": {
			"conditions": [%s],
			"then_path": [{"id": "n2", "type": "level", "level": {
				"targets": [{"type": "schedule", "id": "sch1", "interruption_level": "high",
					"schedule_mode": "currently_on_call_for_rota", "selected_rota_id": "rota1"}],
				"ack_mode": "first",
				"time_to_ack_seconds": 0,
				"retry_config": {"attempts": 3, "interval_seconds": 60},
				"round_robin_config": {"enabled": true, "rotate_after_seconds": 120}}}],
			"else_path": []}},
		{"id": "n3", "type": "notify_channel", "notify_channel": {
			"targets": [{"type": "slack_channel", "id": "C1", "interruption_level": "low"}],
			"time_to_ack_interval_condition": "active",
			"time_to_ack_weekday_interval_config_id": "wh1"}},
		{"id": "n4", "type": "delay", "delay": {"delay_seconds": 300}},
		{"id": "n5", "type": "repeat", "repeat": {"to_node": "n1", "repeat_times": 2}},
		{"id": "n6", "type": "escalation_path", "escalation_path": {"escalation_path_id": "path2"}}
	]`
	conditionResponseJSON = `{
		"subject": {"label": "Escalation → Urgency", "reference": "escalation.urgency"},
		"operation": {"label": "is one of", "value": "one_of"},
		"param_bindings": [{"array_value": [{"literal": "urg1"}]}]}`
	conditionRequestJSON = `{
		"subject": "escalation.urgency",
		"operation": "one_of",
		"param_bindings": [{"array_value": [{"literal": "urg1"}]}]}`
	workingHoursJSON = `[{"id": "wh1", "name": "Office", "timezone": "Europe/London",
		"weekday_intervals": [{"weekday": "monday", "start_time": "09:00", "end_time": "17:00"}]}]`
)

func escalationPathJSON() string {
	return `{
		"id": "path1", "name": "Urgent Support", "kind": "standalone",
		"path": ` + fmt.Sprintf(escalationPathNodesFormat, conditionResponseJSON) + `,
		"working_hours": ` + workingHoursJSON + `,
		"repeat_config": {"repeat_after_seconds": 1800, "delay_repeat_on_activity": true},
		"team_ids": ["team1"],
		"current_responders": [{"id": "u1", "name": "Lisa"}]
	}`
}

// decodeJSON decodes s into generic values, for comparing request bodies.
func decodeJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestEscalationPathsService_List(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalation_paths", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testQuery(t, r, url.Values{"page_size": {"5"}, "after": {"path0"}})
		_, _ = io.WriteString(w, `{"escalation_paths":[`+escalationPathJSON()+`]}`)
	})

	got, _, err := client.EscalationPaths.List(context.Background(), &EscalationPathListOptions{
		ListOptions: ListOptions{PageSize: 5, After: "path0"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "path1" {
		t.Errorf("unexpected escalation paths: %+v", got)
	}
}

func TestEscalationPathsService_Get(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalation_paths/path1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = io.WriteString(w, `{"escalation_path":`+escalationPathJSON()+`}`)
	})

	p, _, err := client.EscalationPaths.Get(context.Background(), "path1")
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != EscalationPathKindStandalone || p.TeamIDs[0] != "team1" || p.CurrentResponders[0].ID != "u1" ||
		!p.RepeatConfig.DelayRepeatOnActivity || p.WorkingHours[0].WeekdayIntervals[0].Weekday != "monday" {
		t.Errorf("unexpected escalation path: %+v", p)
	}
	if len(p.Path) != 5 {
		t.Fatalf("got %d nodes, want 5", len(p.Path))
	}

	branch := p.Path[0].IfElse
	want := &Condition{
		Subject:        "escalation.urgency",
		SubjectLabel:   "Escalation → Urgency",
		Operation:      "one_of",
		OperationLabel: "is one of",
		ParamBindings:  []*ParamBinding{{ArrayValue: []*ParamBindingValue{{Literal: "urg1"}}}},
	}
	if !reflect.DeepEqual(branch.Conditions[0], want) {
		t.Errorf("condition = %+v, want %+v", branch.Conditions[0], want)
	}
	level := branch.ThenPath[0].Level
	if level.Targets[0].SelectedRotaID != "rota1" || level.TimeToAckSeconds == nil || *level.TimeToAckSeconds != 0 ||
		level.RetryConfig.Attempts != 3 || *level.RoundRobinConfig.RotateAfterSeconds != 120 {
		t.Errorf("level not decoded: %+v", level)
	}
	if p.Path[1].NotifyChannel.TimeToAckWeekdayIntervalConfigID != "wh1" || *p.Path[2].Delay.DelaySeconds != 300 ||
		p.Path[3].Repeat.ToNode != "n1" || p.Path[4].EscalationPath.EscalationPathID != "path2" {
		t.Errorf("nodes not decoded: %+v", p.Path)
	}
}

// A path that was read from the API can be sent back without losing anything.
func TestEscalationPathsService_Update_RoundTrip(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalation_paths/path1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			testBody(t, r, decodeJSON(t, `{
				"name": "Renamed", "kind": "standalone",
				"path": `+fmt.Sprintf(escalationPathNodesFormat, conditionRequestJSON)+`,
				"working_hours": `+workingHoursJSON+`,
				"repeat_config": {"repeat_after_seconds": 1800, "delay_repeat_on_activity": true},
				"team_ids": ["team1"]
			}`))
		}
		_, _ = io.WriteString(w, `{"escalation_path":`+escalationPathJSON()+`}`)
	})

	ctx := context.Background()
	p, _, err := client.EscalationPaths.Get(ctx, "path1")
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := client.EscalationPaths.Update(ctx, "path1", &UpdateEscalationPathOptions{
		Name:         "Renamed",
		Kind:         p.Kind,
		Path:         p.Path,
		WorkingHours: p.WorkingHours,
		RepeatConfig: p.RepeatConfig,
		TeamIDs:      p.TeamIDs,
	})
	if err != nil || got.ID != "path1" {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestEscalationPathsService_Templated(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	calls := 0
	handler := func(method string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			calls++
			testMethod(t, r, method)
			testBody(t, r, map[string]any{
				"name": "Payments", "kind": "templated", "path": []any{}, "template_id": "tpl1",
				"param_bindings": map[string]any{"schedule": map[string]any{"value": map[string]any{"literal": "sch1"}}},
			})
			_, _ = io.WriteString(w, `{"escalation_path":{"id": "path1", "kind": "templated", "template_id": "tpl1",
				"param_bindings": {"schedule": {"value": {"literal": "sch1"}}}}}`)
		}
	}
	mux.HandleFunc("/v3/escalation_paths", handler("POST"))
	mux.HandleFunc("/v3/escalation_paths/path1", handler("PUT"))

	opts := CreateEscalationPathOptions{
		Name:          "Payments",
		Kind:          EscalationPathKindTemplated,
		TemplateID:    "tpl1",
		ParamBindings: map[string]*ParamBinding{"schedule": {Value: &ParamBindingValue{Literal: "sch1"}}},
	}
	ctx := context.Background()
	got, _, err := client.EscalationPaths.Create(ctx, &opts)
	if err != nil {
		t.Fatal(err)
	}
	if got.TemplateID != "tpl1" || got.ParamBindings["schedule"].Value.Literal != "sch1" {
		t.Errorf("unexpected escalation path: %+v", got)
	}

	update := UpdateEscalationPathOptions(opts)
	if _, _, err := client.EscalationPaths.Update(ctx, "path1", &update); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

// Leaving out the nodes of a standalone path must not remove them.
func TestEscalationPathsService_Update_MissingPath(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalation_paths/path1", func(w http.ResponseWriter, r *http.Request) {
		testBody(t, r, map[string]any{"name": "Renamed", "path": nil})
		w.WriteHeader(http.StatusUnprocessableEntity)
	})

	if _, _, err := client.EscalationPaths.Update(context.Background(), "path1", &UpdateEscalationPathOptions{Name: "Renamed"}); err == nil {
		t.Error("expected an error")
	}
}

func TestEscalationPathsService_Delete(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalation_paths/path1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "DELETE")
		w.WriteHeader(http.StatusNoContent)
	})

	if _, err := client.EscalationPaths.Delete(context.Background(), "path1"); err != nil {
		t.Fatal(err)
	}
}

func TestEscalationPathNodeIfElse_EmptyBranches(t *testing.T) {
	got, err := json.Marshal(&EscalationPathNode{ID: "n1", Type: EscalationPathNodeTypeIfElse, IfElse: &EscalationPathNodeIfElse{}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"n1","type":"if_else","if_else":{"then_path":[],"else_path":[]}}`; string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestCondition_JSON(t *testing.T) {
	t.Run("request format", func(t *testing.T) {
		var c Condition
		if err := json.Unmarshal([]byte(`{"subject": "escalation.urgency", "operation": "is_set"}`), &c); err != nil {
			t.Fatal(err)
		}
		if want := (Condition{Subject: "escalation.urgency", Operation: "is_set"}); !reflect.DeepEqual(c, want) {
			t.Errorf("got %+v, want %+v", c, want)
		}

		got, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"subject":"escalation.urgency","operation":"is_set","param_bindings":[]}`; string(got) != want {
			t.Errorf("got %s, want %s", got, want)
		}
	})

	t.Run("missing fields", func(t *testing.T) {
		var c Condition
		if err := json.Unmarshal([]byte(`{}`), &c); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(c, Condition{}) {
			t.Errorf("got %+v, want empty", c)
		}
	})

	for _, body := range []string{`[]`, `{"subject": 1}`, `{"operation": []}`} {
		t.Run("invalid "+strings.TrimSpace(body), func(t *testing.T) {
			var c Condition
			if err := json.Unmarshal([]byte(body), &c); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
