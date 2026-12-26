package incidentio

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"
)

const escalationPathTemplateJSON = `{
	"id": "tpl1", "name": "Standard", "description": "Page the team",
	"params": [{"name": "schedule", "label": "Schedule", "description": "Who to page", "type": "Schedule",
		"array": false, "optional": true, "default_value": {"value": {"literal": "sch1"}}, "allowed_value_types": ["literal"]}],
	"path": [{"id": "n1", "type": "level", "level": {"time_to_ack_seconds": 300, "targets": [
		{"type": "schedule", "interruption_level": "high", "schedule_mode": "currently_on_call",
		 "binding": {"value": {"reference": "params.schedule"}}}]}}],
	"expressions": [{"label": "Team"}],
	"repeat_config": {"repeat_after_seconds": 1800, "delay_repeat_on_activity": true},
	"has_historical_escalation_path_versions": true
}`

func TestEscalationPathTemplatesService_List(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalation_path_templates", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testQuery(t, r, url.Values{"page_size": {"5"}, "search": {"standard"}})
		_, _ = io.WriteString(w, `{"escalation_path_templates":[`+escalationPathTemplateJSON+`]}`)
	})

	got, _, err := client.EscalationPathTemplates.List(context.Background(), &EscalationPathTemplateListOptions{
		ListOptions: ListOptions{PageSize: 5},
		Search:      "standard",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "tpl1" {
		t.Errorf("unexpected templates: %+v", got)
	}
}

func TestEscalationPathTemplatesService_Get(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalation_path_templates/tpl1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = io.WriteString(w, `{"escalation_path_template":`+escalationPathTemplateJSON+`}`)
	})

	got, _, err := client.EscalationPathTemplates.Get(context.Background(), "tpl1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Standard" || !got.HasHistoricalEscalationPathVersions || string(got.Expressions) != `[{"label": "Team"}]` {
		t.Errorf("unexpected template: %+v", got)
	}
	if got.RepeatConfig == nil || got.RepeatConfig.RepeatAfterSeconds != 1800 {
		t.Errorf("repeat config not decoded: %+v", got.RepeatConfig)
	}
	if p := got.Params[0]; p.Name != "schedule" || !p.Optional || p.DefaultValue.Value.Literal != "sch1" {
		t.Errorf("params not decoded: %+v", p)
	}
	if target := got.Path[0].Level.Targets[0]; target.ID != "" || target.Binding.Value.Reference != "params.schedule" {
		t.Errorf("target not decoded: %+v", target)
	}
}

func TestEscalationPathTemplatesService_CreateAndUpdate(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	calls := 0
	handler := func(method string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			calls++
			testMethod(t, r, method)
			testBody(t, r, map[string]any{
				"name": "Standard",
				"params": []any{map[string]any{
					"name": "schedule", "label": "Schedule", "description": "", "type": "Schedule",
					"array": false, "optional": false,
				}},
				"path": []any{map[string]any{"id": "n1", "type": "level", "level": map[string]any{
					"targets": []any{map[string]any{
						"type": "schedule", "interruption_level": "high",
						"binding": map[string]any{"value": map[string]any{"reference": "params.schedule"}},
					}},
				}}},
				"expressions":   []any{},
				"repeat_config": map[string]any{"repeat_after_seconds": float64(1800), "delay_repeat_on_activity": false},
			})
			_, _ = io.WriteString(w, `{"escalation_path_template":`+escalationPathTemplateJSON+`}`)
		}
	}
	mux.HandleFunc("/v3/escalation_path_templates", handler("POST"))
	mux.HandleFunc("/v3/escalation_path_templates/tpl1", handler("PUT"))

	opts := CreateEscalationPathTemplateOptions{
		Name:   "Standard",
		Params: []*EscalationPathTemplateParam{{Name: "schedule", Label: "Schedule", Type: "Schedule"}},
		Path: []*EscalationPathNode{{
			ID:   "n1",
			Type: EscalationPathNodeTypeLevel,
			Level: &EscalationPathNodeLevel{Targets: []*EscalationPathTarget{{
				Type:              "schedule",
				InterruptionLevel: "high",
				Binding:           &ParamBinding{Value: &ParamBindingValue{Reference: "params.schedule"}},
			}}},
		}},
		Expressions:  json.RawMessage(`[]`),
		RepeatConfig: &EscalationPathRepeatConfig{RepeatAfterSeconds: 1800},
	}
	ctx := context.Background()
	if got, _, err := client.EscalationPathTemplates.Create(ctx, &opts); err != nil || got.ID != "tpl1" {
		t.Fatalf("Create: got %+v, err %v", got, err)
	}
	update := UpdateEscalationPathTemplateOptions(opts)
	if got, _, err := client.EscalationPathTemplates.Update(ctx, "tpl1", &update); err != nil || got.ID != "tpl1" {
		t.Fatalf("Update: got %+v, err %v", got, err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

func TestEscalationPathTemplatesService_Delete(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v3/escalation_path_templates/tpl1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "DELETE")
		w.WriteHeader(http.StatusNoContent)
	})

	if _, err := client.EscalationPathTemplates.Delete(context.Background(), "tpl1"); err != nil {
		t.Fatal(err)
	}
}
