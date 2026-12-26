package incidentio

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"testing"
	"time"
)

const incidentStatusJSON = `{
	"id": "st1", "name": "Closed", "description": "Fully mitigated", "category": "closed", "rank": 4,
	"created_at": "2024-01-01T00:00:00Z", "updated_at": "2024-01-02T00:00:00Z"
}`

func wantIncidentStatus() *IncidentStatus {
	return &IncidentStatus{
		ID: "st1", Name: "Closed", Description: "Fully mitigated", Category: "closed", Rank: 4,
		CreatedAt: Timestamp{time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)},
		UpdatedAt: Timestamp{time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)},
	}
}

func TestIncidentStatusesService_List(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v1/incident_statuses", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = io.WriteString(w, `{"incident_statuses":[`+incidentStatusJSON+`]}`)
	})

	got, _, err := client.IncidentStatuses.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []*IncidentStatus{wantIncidentStatus()}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestIncidentStatusesService_Get(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v1/incident_statuses/st1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = io.WriteString(w, `{"incident_status":`+incidentStatusJSON+`}`)
	})

	got, _, err := client.IncidentStatuses.Get(context.Background(), "st1")
	if err != nil {
		t.Fatal(err)
	}
	if want := wantIncidentStatus(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestIncidentStatusesService_Create(t *testing.T) {
	rank := 0
	tests := map[string]struct {
		rank *int
		body map[string]any
	}{
		"default rank": {nil, map[string]any{"name": "Closed", "description": "", "category": "closed"}},
		"rank zero":    {&rank, map[string]any{"name": "Closed", "description": "", "category": "closed", "rank": float64(0)}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			client, mux, _, teardown := setup()
			defer teardown()

			mux.HandleFunc("/v1/incident_statuses", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "POST")
				testBody(t, r, tt.body)
				w.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(w, `{"incident_status":`+incidentStatusJSON+`}`)
			})

			got, _, err := client.IncidentStatuses.Create(context.Background(), &CreateIncidentStatusOptions{
				Name:     "Closed",
				Category: IncidentStatusCategoryClosed,
				Rank:     tt.rank,
			})
			if err != nil || got.ID != "st1" {
				t.Fatalf("got %+v, err %v", got, err)
			}
		})
	}
}

func TestIncidentStatusesService_Update(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v1/incident_statuses/st1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "PUT")
		testBody(t, r, map[string]any{"name": "Closed", "description": "Fully mitigated", "rank": float64(4)})
		_, _ = io.WriteString(w, `{"incident_status":`+incidentStatusJSON+`}`)
	})

	rank := 4
	got, _, err := client.IncidentStatuses.Update(context.Background(), "st1", &UpdateIncidentStatusOptions{
		Name:        "Closed",
		Description: "Fully mitigated",
		Rank:        &rank,
	})
	if err != nil || got.ID != "st1" {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestIncidentStatusesService_Delete(t *testing.T) {
	client, mux, _, teardown := setup()
	defer teardown()

	mux.HandleFunc("/v1/incident_statuses/st1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "DELETE")
		w.WriteHeader(http.StatusAccepted)
	})

	if _, err := client.IncidentStatuses.Delete(context.Background(), "st1"); err != nil {
		t.Fatal(err)
	}
}
