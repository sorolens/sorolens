package handler

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

func TestIsValidContractID(t *testing.T) {
	tests := []struct {
		id       string
		expected bool
	}{
		{"CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", true},
		{"CBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB", true},
		{"GAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", false}, // Wrong prefix
		{"CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", false},  // Too short (55)
		{"caaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", false}, // Lowercase
		{"CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA1", false}, // '1' is not valid base32 in strkey
	}

	for _, tt := range tests {
		if got := isValidContractID(tt.id); got != tt.expected {
			t.Errorf("isValidContractID(%q) = %v, want %v", tt.id, got, tt.expected)
		}
	}
}

func TestContractGraphDirectionFiltering(t *testing.T) {
	const (
		rootID     = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		recipID    = "CBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
		outOnlyID  = "CDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD"
		isolatedID = "CEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEE"
	)

	ms := store.NewMockStore()
	for _, id := range []string{rootID, recipID, outOnlyID, isolatedID} {
		if err := ms.UpsertContract(nil, store.Contract{ID: id, Network: "testnet", Status: "active"}); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := ms.BatchInsertInvocations(nil, []store.Invocation{
		{
			ContractID:     rootID,
			TxHash:         "tx1",
			FunctionName:   "transfer",
			ArgsDecoded:    map[string]any{"to": outOnlyID},
			LedgerClosedAt: now,
		},
		{
			ContractID:     rootID,
			TxHash:         "tx2",
			FunctionName:   "on_callback",
			ArgsDecoded:    map[string]any{"caller": recipID},
			LedgerClosedAt: now.Add(time.Minute),
		},
	}); err != nil {
		t.Fatal(err)
	}

	h := &Handler{
		Store:  ms,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	r := chi.NewRouter()
	r.Get("/api/v1/contracts/{id}/graph", h.ContractGraph)

	type graphResp struct {
		Nodes []GraphNode `json:"nodes"`
		Edges []GraphEdge `json:"edges"`
	}

	assertNoDanglingEdges := func(t *testing.T, g graphResp) {
		t.Helper()
		nodeSet := make(map[string]bool, len(g.Nodes))
		for _, n := range g.Nodes {
			nodeSet[n.ID] = true
		}
		for _, e := range g.Edges {
			if !nodeSet[e.Source] || !nodeSet[e.Target] {
				t.Fatalf("dangling edge %+v not covered by nodes %+v", e, g.Nodes)
			}
		}
	}

	fetchGraph := func(t *testing.T, url string) graphResp {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, url, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: want 200, got %d (%s)", url, w.Code, w.Body.String())
		}
		var out graphResp
		if err := json.NewDecoder(w.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		assertNoDanglingEdges(t, out)
		return out
	}

	// Default (omitted direction) matches explicit direction=both.
	def := fetchGraph(t, "/api/v1/contracts/"+rootID+"/graph")
	both := fetchGraph(t, "/api/v1/contracts/"+rootID+"/graph?direction=both")
	if len(def.Edges) != 3 || len(both.Edges) != 3 {
		t.Fatalf("want 3 edges for default/both, got default=%d both=%d", len(def.Edges), len(both.Edges))
	}
	if len(def.Nodes) != 3 || len(both.Nodes) != 3 {
		t.Fatalf("want 3 nodes for default/both, got default=%d both=%d", len(def.Nodes), len(both.Nodes))
	}

	// Outgoing keeps only edges sourced at rootID (root->recip, root->outOnly).
	out := fetchGraph(t, "/api/v1/contracts/"+rootID+"/graph?direction=outgoing")
	if len(out.Edges) != 2 {
		t.Fatalf("outgoing edges = %+v, want 2", out.Edges)
	}
	for _, e := range out.Edges {
		if e.Source != rootID {
			t.Errorf("unexpected non-outgoing edge: %+v", e)
		}
	}
	if len(out.Nodes) != 3 {
		t.Fatalf("outgoing nodes = %+v, want 3", out.Nodes)
	}

	// Incoming keeps only edges targeting rootID (recip->root) and trims outOnlyID.
	inc := fetchGraph(t, "/api/v1/contracts/"+rootID+"/graph?direction=incoming")
	if len(inc.Edges) != 1 || inc.Edges[0].Source != recipID || inc.Edges[0].Target != rootID {
		t.Fatalf("incoming edges = %+v, want [%s -> %s]", inc.Edges, recipID, rootID)
	}
	if len(inc.Nodes) != 2 {
		t.Fatalf("incoming nodes = %+v, want root and recip only", inc.Nodes)
	}
	for _, n := range inc.Nodes {
		if n.ID == outOnlyID || n.ID == isolatedID {
			t.Errorf("unexpected node %s in incoming graph", n.ID)
		}
	}

	// Isolated root retains itself with zero edges under all directions.
	for _, dir := range []string{"both", "incoming", "outgoing"} {
		iso := fetchGraph(t, "/api/v1/contracts/"+isolatedID+"/graph?direction="+dir)
		if len(iso.Edges) != 0 {
			t.Fatalf("isolated %s edges = %+v, want empty", dir, iso.Edges)
		}
		if len(iso.Nodes) != 1 || iso.Nodes[0].ID != isolatedID {
			t.Fatalf("isolated %s nodes = %+v, want [%s]", dir, iso.Nodes, isolatedID)
		}
	}

	// Invalid direction is rejected.
	for _, bad := range []string{"", "sideways"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+rootID+"/graph?direction="+bad, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusUnprocessableEntity {
			t.Errorf("direction=%q: want 422, got %d", bad, w.Code)
		}
	}
}
