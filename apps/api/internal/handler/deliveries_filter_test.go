package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sorolens/sorolens/apps/api/internal/store"
)

// TestListDeliveriesFiltersByStatusClass is issue #1000's regression test:
// fixtures distinguish 204, 404, 503 and a transport failure (no response at
// all), and status_class narrows the page to just one of those.
func TestListDeliveriesFiltersByStatusClass(t *testing.T) {
	ms := seedRBACUsers(t)
	seedMonitored(t, ms)
	ctx := context.Background()
	now := time.Now().UTC()
	if err := ms.Create(ctx, store.AlertSubscription{
		ID: "sub_a", ContractID: "C1", WebhookURL: "https://example.com/h",
		ChannelType: "webhook", SeverityFilter: "Critical", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	status204 := 204
	status404 := 404
	status503 := 503
	transportErr := "connect: connection refused"

	deliveries := []store.WebhookDelivery{
		{ID: "del_204", SubscriptionID: "sub_a", AttemptNumber: 1, Status: "delivered", ResponseStatus: &status204, CreatedAt: now, UpdatedAt: now},
		{ID: "del_404", SubscriptionID: "sub_a", AttemptNumber: 1, Status: "failed", ResponseStatus: &status404, CreatedAt: now.Add(time.Second), UpdatedAt: now},
		{ID: "del_503", SubscriptionID: "sub_a", AttemptNumber: 1, Status: "failed", ResponseStatus: &status503, CreatedAt: now.Add(2 * time.Second), UpdatedAt: now},
		{ID: "del_timeout", SubscriptionID: "sub_a", AttemptNumber: 1, Status: "failed", LastError: &transportErr, CreatedAt: now.Add(3 * time.Second), UpdatedAt: now},
	}
	for _, d := range deliveries {
		if err := ms.UpsertDelivery(ctx, d); err != nil {
			t.Fatal(err)
		}
	}

	srv := newTestHandler(ms, true, true)
	base := "/api/v1/watchdog/subscriptions/sub_a/deliveries"

	cases := []struct {
		name  string
		class string
		want  []string
	}{
		{"2xx", "2xx", []string{"del_204"}},
		{"4xx", "4xx", []string{"del_404"}},
		{"5xx", "5xx", []string{"del_503"}},
		{"no response", "none", []string{"del_timeout"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := doRequestAsUser(srv, http.MethodGet, base+"?status_class="+tc.class, adminToken, contributorUser, "")
			if w.Code != http.StatusOK {
				t.Fatalf("status_class=%s: want 200, got %d (%s)", tc.class, w.Code, w.Body.String())
			}
			var body struct {
				Deliveries []struct {
					ID string `json:"id"`
				} `json:"deliveries"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if len(body.Deliveries) != len(tc.want) {
				t.Fatalf("status_class=%s: got %d deliveries, want %d (%s)", tc.class, len(body.Deliveries), len(tc.want), w.Body.String())
			}
			for i, id := range tc.want {
				if body.Deliveries[i].ID != id {
					t.Errorf("status_class=%s: delivery %d = %s, want %s", tc.class, i, body.Deliveries[i].ID, id)
				}
			}
		})
	}
}

// TestListDeliveriesRejectsAnUnsupportedStatusClass is issue #1000's other
// acceptance criterion: an unsupported class returns a useful validation
// response instead of an empty or confusing page.
func TestListDeliveriesRejectsAnUnsupportedStatusClass(t *testing.T) {
	ms := seedRBACUsers(t)
	seedMonitored(t, ms)
	ctx := context.Background()
	now := time.Now().UTC()
	if err := ms.Create(ctx, store.AlertSubscription{
		ID: "sub_a", ContractID: "C1", WebhookURL: "https://example.com/h",
		ChannelType: "webhook", SeverityFilter: "Critical", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	srv := newTestHandler(ms, true, true)
	w := doRequestAsUser(srv, http.MethodGet,
		"/api/v1/watchdog/subscriptions/sub_a/deliveries?status_class=1xx", adminToken, contributorUser, "")
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("want 422, got %d (%s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "status_class") {
		t.Errorf("error body does not name the offending parameter: %s", w.Body.String())
	}
}
