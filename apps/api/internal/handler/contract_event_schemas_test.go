package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sorolens/sorolens/apps/api/internal/store"
)

func TestGetContractEventSchemas(t *testing.T) {
	ms := store.NewMockStore()
	id := "CDLZFC3SYJYDZT7K67VZ75HPJVIEUVNIXF47ZG2FB2RMQQVU2HHGCYSC"

	// 1. Unknown contract returns 404
	srv := newTestHandler(ms, true, true)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+id+"/event-schemas", nil))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown contract, got %d", rr.Code)
	}

	// 2. Track contract
	_ = ms.UpsertContract(context.Background(), store.Contract{
		ID:      id,
		Network: "testnet",
		Status:  "active",
	})

	// 3. Insert inferred event schema
	_ = ms.UpsertContractEventSchema(context.Background(), store.ContractEventSchema{
		ContractID:      id,
		EventName:       "swap",
		TopicArity:      3,
		TopicTypes:      []string{"string", "string", "string"},
		ValueShape:      "number",
		ObservedShapes:  []store.ObservedShape{{TopicArity: 3, TopicTypes: []string{"string", "string", "string"}, ValueType: "number", Count: 5}},
		FirstSeenLedger: 100,
		LastSeenLedger:  150,
		UpdatedAt:       time.Now(),
	})

	// 4. Seed declared SEP-48 spec (complements/takes precedence)
	tree := json.RawMessage(`{"functions":[{"name":"swap"}]}`)
	_ = ms.UpsertContractSpec(context.Background(), store.ContractSpec{
		ContractID: id,
		Spec:       tree,
	})

	rr2 := httptest.NewRecorder()
	srv.ServeHTTP(rr2, httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+id+"/event-schemas", nil))
	if rr2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr2.Code, rr2.Body.String())
	}

	body := rr2.Body.String()
	if !strings.Contains(body, `"event_name":"swap"`) || !strings.Contains(body, `"declared_spec":`) {
		t.Errorf("missing expected schema fields in response: %s", body)
	}
}

func TestGetContractEventSchemasFiltersExactTopic(t *testing.T) {
	ctx := context.Background()
	ms := store.NewMockStore()
	id := "CDLZFC3SYJYDZT7K67VZ75HPJVIEUVNIXF47ZG2FB2RMQQVU2HHGCYSC"
	_ = ms.UpsertContract(ctx, store.Contract{ID: id, Network: "testnet", Status: "active"})
	for i, name := range []string{"swap", "swaps", "Swap"} {
		if err := ms.UpsertContractEventSchema(ctx, store.ContractEventSchema{
			ContractID:      id,
			EventName:       name,
			TopicArity:      3,
			TopicTypes:      []string{"string", "string", "number"},
			ValueShape:      "number",
			ObservedShapes:  []store.ObservedShape{{TopicArity: 3, TopicTypes: []string{"string", "string", "number"}, ValueType: "number", Count: int64(i + 1)}},
			FirstSeenLedger: uint32(100 + i),
			LastSeenLedger:  uint32(150 + i),
			UpdatedAt:       time.Unix(1700000000, 0).UTC(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	srv := newTestHandler(ms, true, true)

	get := func(query string) []store.ContractEventSchema {
		t.Helper()
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+id+"/event-schemas"+query, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", query, rr.Code, rr.Body.String())
		}
		var resp ContractEventSchemasResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.EventSchemas == nil {
			t.Fatalf("%s: event_schemas is null, want an array", query)
		}
		return resp.EventSchemas
	}

	all := get("")
	if len(all) != 3 {
		t.Fatalf("unfiltered schemas = %d, want 3", len(all))
	}
	exact := get("?topic=swap")
	if len(exact) != 1 || exact[0].EventName != "swap" || exact[0].TopicArity != 3 || len(exact[0].ObservedShapes) != 1 {
		t.Fatalf("topic=swap = %+v", exact)
	}
	if got := get("?topic=swa"); len(got) != 0 {
		t.Fatalf("similar name matched: %+v", got)
	}
	if got := get("?topic=Swap"); len(got) != 1 || got[0].EventName != "Swap" {
		t.Fatalf("case-insensitive match: %+v", got)
	}
	if got := get("?topic=unknown"); len(got) != 0 {
		t.Fatalf("unknown topic = %+v, want empty", got)
	}
}

// ContractEventSchemasResponse mirrors the handler response for decoding in tests.
type ContractEventSchemasResponse struct {
	ContractID   string                      `json:"contract_id"`
	EventSchemas []store.ContractEventSchema `json:"event_schemas"`
	DeclaredSpec *json.RawMessage            `json:"declared_spec,omitempty"`
}
