package incidentio

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

// collect drains seq, mapping each item to its ID.
func collect[T any](seq iter.Seq2[T, error], id func(T) string) ([]string, error) {
	var ids []string
	for item, err := range seq {
		if err != nil {
			return ids, err
		}
		ids = append(ids, id(item))
	}
	return ids, nil
}

func userID(u *User) string { return u.ID }

func TestListAll_Services(t *testing.T) {
	page := ListOptions{PageSize: 2}

	tests := []struct {
		name  string
		path  string
		key   string
		query url.Values // expected on every page, besides the cursor
		list  func(ctx context.Context, c *Client) ([]string, error)
	}{
		{
			"Incidents.ListAll", "/v2/incidents", "incidents",
			url.Values{"page_size": {"2"}, "status[one_of]": {"s1"}},
			func(ctx context.Context, c *Client) ([]string, error) {
				opts := &IncidentListOptions{ListOptions: page, Status: Filter{"one_of": {"s1"}}}
				return collect(c.Incidents.ListAll(ctx, opts), func(i *Incident) string { return i.ID })
			},
		},
		{
			"Alerts.ListAll", "/v2/alerts", "alerts",
			url.Values{"page_size": {"2"}, "status[one_of]": {"firing"}},
			func(ctx context.Context, c *Client) ([]string, error) {
				opts := &AlertListOptions{ListOptions: page, Status: Filter{"one_of": {"firing"}}}
				return collect(c.Alerts.ListAll(ctx, opts), func(a *Alert) string { return a.ID })
			},
		},
		{
			"Escalations.ListAll", "/v3/escalations", "escalations",
			url.Values{"page_size": {"2"}, "status[one_of]": {"triggered"}},
			func(ctx context.Context, c *Client) ([]string, error) {
				opts := &EscalationListOptions{ListOptions: page, Status: Filter{"one_of": {"triggered"}}}
				return collect(c.Escalations.ListAll(ctx, opts), func(e *Escalation) string { return e.ID })
			},
		},
		{
			"EscalationPaths.ListAll", "/v3/escalation_paths", "escalation_paths",
			url.Values{"page_size": {"2"}},
			func(ctx context.Context, c *Client) ([]string, error) {
				opts := &EscalationPathListOptions{ListOptions: page}
				return collect(c.EscalationPaths.ListAll(ctx, opts), func(p *EscalationPath) string { return p.ID })
			},
		},
		{
			"EscalationPathTemplates.ListAll", "/v3/escalation_path_templates", "escalation_path_templates",
			url.Values{"page_size": {"2"}, "search": {"team"}},
			func(ctx context.Context, c *Client) ([]string, error) {
				opts := &EscalationPathTemplateListOptions{ListOptions: page, Search: "team"}
				return collect(c.EscalationPathTemplates.ListAll(ctx, opts), func(p *EscalationPathTemplate) string { return p.ID })
			},
		},
		{
			"Schedules.ListAll", "/v2/schedules", "schedules",
			url.Values{"page_size": {"2"}},
			func(ctx context.Context, c *Client) ([]string, error) {
				opts := &ScheduleListOptions{ListOptions: page}
				return collect(c.Schedules.ListAll(ctx, opts), func(s *Schedule) string { return s.ID })
			},
		},
		{
			"Schedules.ListAllOverrides", "/v2/schedule_overrides", "overrides",
			url.Values{"page_size": {"2"}, "schedule_id": {"sch"}, "layer_id": {"l1"}},
			func(ctx context.Context, c *Client) ([]string, error) {
				opts := &ListOverridesOptions{ListOptions: page, LayerID: "l1"}
				return collect(c.Schedules.ListAllOverrides(ctx, "sch", opts), func(o *Override) string { return o.ID })
			},
		},
		{
			"Users.ListAll", "/v2/users", "users",
			url.Values{"page_size": {"2"}, "email": {"a@example.com"}},
			func(ctx context.Context, c *Client) ([]string, error) {
				opts := &UserListOptions{ListOptions: page, Email: "a@example.com"}
				return collect(c.Users.ListAll(ctx, opts), userID)
			},
		},
		{
			"Actions.ListAll", "/v3/actions", "actions",
			url.Values{"page_size": {"2"}, "incident_id": {"inc"}},
			func(ctx context.Context, c *Client) ([]string, error) {
				opts := &ActionListOptions{ListOptions: page, IncidentID: "inc"}
				return collect(c.Actions.ListAll(ctx, opts), func(a *Action) string { return a.ID })
			},
		},
		{
			"CatalogEntries.ListAll", "/v3/catalog_entries", "catalog_entries",
			url.Values{"page_size": {"2"}, "catalog_type_id": {"ct"}},
			func(ctx context.Context, c *Client) ([]string, error) {
				opts := &CatalogEntryListOptions{ListOptions: page, CatalogTypeID: "ct"}
				return collect(c.CatalogEntries.ListAll(ctx, opts), func(e *CatalogEntry) string { return e.ID })
			},
		},
		{
			"IncidentUpdates.ListAll", "/v2/incident_updates", "incident_updates",
			url.Values{"page_size": {"2"}, "incident_id": {"inc"}},
			func(ctx context.Context, c *Client) ([]string, error) {
				opts := &IncidentUpdateListOptions{ListOptions: page, IncidentID: "inc"}
				return collect(c.IncidentUpdates.ListAll(ctx, opts), func(u *IncidentUpdate) string { return u.ID })
			},
		},
		{
			"IncidentTimelineItems.ListAll", "/v2/incident_timeline_items", "incident_timeline_items",
			url.Values{"page_size": {"2"}, "incident_id": {"inc"}},
			func(ctx context.Context, c *Client) ([]string, error) {
				opts := &IncidentTimelineItemListOptions{ListOptions: page, IncidentID: "inc"}
				return collect(c.IncidentTimelineItems.ListAll(ctx, opts), func(i *IncidentTimelineItem) string { return i.ID })
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, mux, _, teardown := setup()
			defer teardown()

			requests := 0
			mux.HandleFunc(tt.path, func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				requests++

				// The cursor differs from the item IDs: it must come from pagination_meta.
				want := url.Values{}
				for k, v := range tt.query {
					want[k] = v
				}
				if requests == 1 {
					testQuery(t, r, want)
					_, _ = fmt.Fprintf(w, `{%q: [{"id": "1"}, {"id": "2"}], "pagination_meta": {"after": "cur", "page_size": 2}}`, tt.key)
					return
				}
				want.Set("after", "cur")
				testQuery(t, r, want)
				_, _ = fmt.Fprintf(w, `{%q: [{"id": "3"}], "pagination_meta": {"page_size": 2}}`, tt.key)
			})

			ids, err := tt.list(context.Background(), client)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if want := []string{"1", "2", "3"}; !reflect.DeepEqual(ids, want) {
				t.Errorf("ids = %v, want %v", ids, want)
			}
			if requests != 2 {
				t.Errorf("requests = %d, want 2", requests)
			}
		})
	}
}

func TestListAll_StopsEarlyAndRestarts(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	var cursors []string
	mux.HandleFunc("/v2/users", func(w http.ResponseWriter, r *http.Request) {
		after := r.URL.Query().Get("after")
		cursors = append(cursors, after)
		if after == "start" {
			_, _ = fmt.Fprint(w, `{"users": [{"id": "1"}], "pagination_meta": {"after": "1"}}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"users": [{"id": "2"}], "pagination_meta": {"after": "2"}}`)
	})

	seq := client.Users.ListAll(context.Background(), &UserListOptions{ListOptions: ListOptions{After: "start"}})
	if len(cursors) != 0 {
		t.Errorf("ListAll sent %d requests before iteration", len(cursors))
	}
	for range 2 {
		for u, err := range seq {
			if err != nil {
				t.Fatal(err)
			}
			if u.ID == "2" {
				break
			}
		}
	}
	if want := []string{"start", "1", "start", "1"}; !reflect.DeepEqual(cursors, want) {
		t.Errorf("cursors = %v, want %v", cursors, want)
	}
}

func TestListAll_Errors(t *testing.T) {
	const first = `{"users": [{"id": "1"}], "pagination_meta": {"after": "1"}}`

	tests := map[string]struct {
		status int
		second string
	}{
		"API error":            {http.StatusInternalServerError, `{"detail": "boom"}`},
		"invalid JSON":         {http.StatusOK, `{`},
		"invalid items":        {http.StatusOK, `{"users": {}}`},
		"invalid meta":         {http.StatusOK, `{"users": [], "pagination_meta": []}`},
		"cursor not advancing": {http.StatusOK, `{"users": [], "pagination_meta": {"after": "1"}}`},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			client, mux, _, teardown := setup()
			defer teardown()

			mux.HandleFunc("/v2/users", func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("after") == "" {
					_, _ = fmt.Fprint(w, first)
					return
				}
				w.WriteHeader(tt.status)
				_, _ = fmt.Fprint(w, tt.second)
			})

			var ids []string
			var errs []error
			for u, err := range client.Users.ListAll(context.Background(), nil) {
				if err != nil {
					errs = append(errs, err)
					continue
				}
				ids = append(ids, u.ID)
			}
			if want := []string{"1"}; !reflect.DeepEqual(ids, want) {
				t.Errorf("ids = %v, want %v", ids, want)
			}
			if len(errs) != 1 {
				t.Fatalf("errors = %v, want exactly one", errs)
			}
			var apiErr *ErrorResponse
			if got, want := errors.As(errs[0], &apiErr), tt.status != http.StatusOK; got != want {
				t.Errorf("errors.As(ErrorResponse) = %v, want %v (%v)", got, want, errs[0])
			}
		})
	}
}

func TestListAll_ContextCanceled(t *testing.T) {
	client, _, _, teardown := setup()
	defer teardown()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := collect(client.Users.ListAll(ctx, nil), userID); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
