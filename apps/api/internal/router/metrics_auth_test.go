package router_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// metricsTestToken is the scrape token the router tests configure so the
// existing exposition tests can read the gated /metrics endpoint.
const metricsTestToken = "router-test-scrape-token"

func TestMain(m *testing.M) {
	_ = os.Setenv("METRICS_TOKEN", metricsTestToken)
	os.Exit(m.Run())
}

// metricsRequest builds a GET /metrics carrying the test scrape token.
func metricsRequest() *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer "+metricsTestToken)
	return req
}

// TestMetricsGatedByDefault covers issue #775: /metrics is not public. An
// anonymous scrape and a wrong token are refused; the configured token works.
func TestMetricsGatedByDefault(t *testing.T) {
	srv := newMetricsTestRouter()

	cases := []struct {
		name string
		auth string
		want int
	}{
		{"anonymous", "", http.StatusForbidden},
		{"wrong token", "Bearer nope", http.StatusForbidden},
		{"scrape token", "Bearer " + metricsTestToken, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
			if tc.auth != "" {
				req.Header.Set("Authorization", tc.auth)
			}
			rr := httptest.NewRecorder()
			srv.ServeHTTP(rr, req)
			if rr.Code != tc.want {
				t.Fatalf("got %d, want %d (%s)", rr.Code, tc.want, rr.Body.String())
			}
		})
	}
}

// TestMetricsGateWithoutToken: with no token configured only admins pass.
func TestMetricsGateWithoutToken(t *testing.T) {
	t.Setenv("METRICS_TOKEN", "")
	srv := newMetricsTestRouter()
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, metricsRequest())
	if rr.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403", rr.Code)
	}
}

// TestMetricsPublicOptIn: METRICS_PUBLIC=true reopens the endpoint.
func TestMetricsPublicOptIn(t *testing.T) {
	t.Setenv("METRICS_PUBLIC", "true")
	srv := newMetricsTestRouter()
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rr.Code)
	}
}
