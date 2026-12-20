package handler_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/sorolens/sorolens/apps/api/internal/store"
)

// TestGlobalStatsApproximateHeader covers issue #1012: the header mirrors the
// body flag on fresh and cached responses and is absent on failures.
func TestGlobalStatsApproximateHeader(t *testing.T) {
	const header = "X-Approximate-Totals"

	for _, path := range []string{"/api/v1/stats/global", "/api/v2/stats/global"} {
		for _, tc := range []struct {
			name        string
			approximate bool
			want        string
		}{
			{"approximate", true, "true"},
			{"exact", false, "false"},
		} {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				ms := store.NewMockStore()
				ms.SetGlobalStats(store.GlobalStats{TrackedContracts: 3, TotalEvents: 100, Approximate: tc.approximate})
				srv := newCachedServer(t, ms)

				var firstBody string
				for _, xcache := range []string{"MISS", "HIT"} {
					w := doRequest(srv, http.MethodGet, path, "", "")
					if w.Code != http.StatusOK {
						t.Fatalf("%s: want 200, got %d: %s", xcache, w.Code, w.Body.String())
					}
					if got := w.Header().Get("X-Cache"); got != xcache {
						t.Fatalf("X-Cache: want %s, got %q", xcache, got)
					}
					if got := w.Header().Get(header); got != tc.want {
						t.Errorf("%s %s: want %q, got %q", xcache, header, tc.want, got)
					}
					var body struct {
						Approximate bool `json:"approximate"`
					}
					if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
						t.Fatal(err)
					}
					if body.Approximate != tc.approximate {
						t.Errorf("%s body approximate: want %v, got %v", xcache, tc.approximate, body.Approximate)
					}
					if firstBody == "" {
						firstBody = w.Body.String()
					} else if w.Body.String() != firstBody {
						t.Errorf("cached body differs: %q vs %q", w.Body.String(), firstBody)
					}
				}
			})
		}

		t.Run(path+"/failure", func(t *testing.T) {
			ms := store.NewMockStore()
			ms.SetGlobalStats(store.GlobalStats{Approximate: true})
			ms.GetGlobalStatsErr = errors.New("db down")

			w := doRequest(newCachedServer(t, ms), http.MethodGet, path, "", "")
			if w.Code != http.StatusInternalServerError {
				t.Fatalf("want 500, got %d", w.Code)
			}
			if got := w.Header().Values(header); len(got) != 0 {
				t.Errorf("failed request must not carry %s, got %q", header, got)
			}
			if w.Body.Len() == 0 {
				t.Error("error body was dropped")
			}
		})
	}
}
