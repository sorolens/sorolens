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

func TestGetContractSpecReturnsParsedTree(t *testing.T) {
	ms := store.NewMockStore()
	id := "CDLZFC3SYJYDZT7K67VZ75HPJVIEUVNIXF47ZG2FB2RMQQVU2HHGCYSC"

	tree := json.RawMessage(`{"functions":[{"name":"transfer","inputs":[{"name":"to","type":{"kind":"address"}}],"outputs":[{"kind":"void"}]}]}`)
	if err := ms.UpsertContractSpec(context.Background(), store.ContractSpec{
		ContractID: id,
		Spec:       tree,
		WasmHash:   "a1b2c3d4",
		ParsedAt:   time.Date(2026, 7, 1, 10, 6, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("seed spec: %v", err)
	}

	srv := newTestHandler(ms, true, true)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+id+"/spec", nil))

	if rr.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200; body: %s", rr.Code, rr.Body.String())
	}

	body := rr.Body.String()
	for _, want := range []string{
		`"contract_id":"` + id + `"`,
		`"wasm_hash":"a1b2c3d4"`,
		`"spec":`,
		`"kind":"address"`,
		`"name":"transfer"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("response missing %s; body: %s", want, body)
		}
	}
}

// TestGetContractSpecNotFound covers both 404 flavours: an unknown contract,
// and a tracked contract whose spec has not been parsed yet. The messages must
// differ so an operator can tell the two apart.
func TestGetContractSpecNotFound(t *testing.T) {
	const unknown = "CDLZFC3SYJYDZT7K67VZ75HPJVIEUVNIXF47ZG2FB2RMQQVU2HHGCYSC"
	const tracked = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAD2KM"

	ms := store.NewMockStore()
	if err := ms.UpsertContract(context.Background(), store.Contract{
		ID:      tracked,
		Network: "testnet",
	}); err != nil {
		t.Fatalf("seed contract: %v", err)
	}

	srv := newTestHandler(ms, true, true)

	t.Run("unknown contract", func(t *testing.T) {
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+unknown+"/spec", nil))

		if rr.Code != http.StatusNotFound {
			t.Fatalf("got status %d, want 404", rr.Code)
		}
		if !strings.Contains(rr.Body.String(), "contract not found") {
			t.Errorf("body = %s, want a %q message", rr.Body.String(), "contract not found")
		}
	})

	t.Run("tracked but unparsed", func(t *testing.T) {
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+tracked+"/spec", nil))

		if rr.Code != http.StatusNotFound {
			t.Fatalf("got status %d, want 404", rr.Code)
		}
		if !strings.Contains(rr.Body.String(), "no parsed interface spec") {
			t.Errorf("body = %s, want a %q message", rr.Body.String(), "no parsed interface spec")
		}
	})
}

// TestGetContractSpecMetadataView compares the default full response with the
// opt-in metadata-only projection (?metadata=true) of the same fixture: the
// projection keeps contract_id, wasm_hash and parsed_at but omits spec.
func TestGetContractSpecMetadataView(t *testing.T) {
	ms := store.NewMockStore()
	id := "CDLZFC3SYJYDZT7K67VZ75HPJVIEUVNIXF47ZG2FB2RMQQVU2HHGCYSC"

	tree := json.RawMessage(`{"functions":[{"name":"transfer","inputs":[{"name":"to","type":{"kind":"address"}}],"outputs":[{"kind":"void"}]}]}`)
	parsedAt := time.Date(2026, 7, 1, 10, 6, 0, 0, time.UTC)
	if err := ms.UpsertContractSpec(context.Background(), store.ContractSpec{
		ContractID: id,
		Spec:       tree,
		WasmHash:   "a1b2c3d4",
		ParsedAt:   parsedAt,
	}); err != nil {
		t.Fatalf("seed spec: %v", err)
	}

	srv := newTestHandler(ms, true, true)

	t.Run("metadata-only omits the spec tree", func(t *testing.T) {
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet,
			"/api/v1/contracts/"+id+"/spec?metadata=true", nil))

		if rr.Code != http.StatusOK {
			t.Fatalf("got status %d, want 200; body: %s", rr.Code, rr.Body.String())
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if _, ok := body["spec"]; ok {
			t.Errorf("metadata view must omit spec; body: %s", rr.Body.String())
		}
		for _, field := range []string{"contract_id", "wasm_hash", "parsed_at"} {
			if _, ok := body[field]; !ok {
				t.Errorf("metadata view must keep %s; body: %s", field, rr.Body.String())
			}
		}
		var contractID, wasmHash string
		var gotParsedAt time.Time
		if err := json.Unmarshal(body["contract_id"], &contractID); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(body["wasm_hash"], &wasmHash); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(body["parsed_at"], &gotParsedAt); err != nil {
			t.Fatal(err)
		}
		if contractID != id || wasmHash != "a1b2c3d4" || !gotParsedAt.Equal(parsedAt) {
			t.Errorf("metadata fields changed: %s", rr.Body.String())
		}
	})

	t.Run("full view still embeds the spec tree", func(t *testing.T) {
		for _, query := range []string{"", "?metadata=false"} {
			rr := httptest.NewRecorder()
			srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet,
				"/api/v1/contracts/"+id+"/spec"+query, nil))

			if rr.Code != http.StatusOK {
				t.Fatalf("query %q: got status %d, want 200; body: %s", query, rr.Code, rr.Body.String())
			}
			body := rr.Body.String()
			for _, want := range []string{`"spec":`, `"kind":"address"`, `"name":"transfer"`} {
				if !strings.Contains(body, want) {
					t.Errorf("query %q: response missing %s; body: %s", query, want, body)
				}
			}
		}
	})

	t.Run("invalid metadata value is rejected", func(t *testing.T) {
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet,
			"/api/v1/contracts/"+id+"/spec?metadata=maybe", nil))

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("got status %d, want 400; body: %s", rr.Code, rr.Body.String())
		}
	})
}

// TestGetContractSpecMetadataViewNotFound pins the missing-spec error shape to
// the metadata view too: an unparsed spec stays a 404 regardless of the flag.
func TestGetContractSpecMetadataViewNotFound(t *testing.T) {
	const tracked = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAD2KM"

	ms := store.NewMockStore()
	if err := ms.UpsertContract(context.Background(), store.Contract{
		ID:      tracked,
		Network: "testnet",
	}); err != nil {
		t.Fatalf("seed contract: %v", err)
	}

	srv := newTestHandler(ms, true, true)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet,
		"/api/v1/contracts/"+tracked+"/spec?metadata=true", nil))

	if rr.Code != http.StatusNotFound {
		t.Fatalf("got status %d, want 404", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "no parsed interface spec") {
		t.Errorf("body = %s, want a %q message", rr.Body.String(), "no parsed interface spec")
	}
}
