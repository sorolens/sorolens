package handler_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/sorolens/sorolens/apps/api/internal/middleware"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

const simulateContract = "CSIMULATEFIXTURE000000000000000000000000000000000000000000"

func simulatePath(id string) string { return "/api/v1/contracts/" + id + "/invocations/simulate" }

// seedSimulateStore builds the fixture contract: a counter contract with an
// exported "increment" function, one instance entry and one persistent entry.
func seedSimulateStore(t *testing.T) *store.MockStore {
	t.Helper()
	ms := seedRBACUsers(t)
	if err := ms.UpsertContract(nil, store.Contract{ID: simulateContract, Network: "testnet", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertContractSpec(nil, store.ContractSpec{
		ContractID: simulateContract,
		Spec:       json.RawMessage(`{"functions":[{"name":"increment"},{"name":"get"}]}`),
	}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertStorageEntries(nil, []store.StorageEntry{
		{ContractID: simulateContract, Network: "testnet", KeyXDR: "admin", KeyDecoded: "admin",
			ValueXDR: "GADMIN", Durability: "instance", LastModifiedLedger: 10, Status: "live"},
		{ContractID: simulateContract, Network: "testnet", KeyXDR: "counter", KeyDecoded: "counter",
			ValueXDR: "AAAAAQ==", Durability: "persistent", LastModifiedLedger: 20, Status: "live"},
	}); err != nil {
		t.Fatal(err)
	}
	return ms
}

type simulateBody struct {
	Simulation      bool           `json:"simulation"`
	Function        string         `json:"function"`
	Result          map[string]any `json:"result"`
	ResourceFee     string         `json:"resource_fee"`
	CPUInstructions int64          `json:"cpu_instructions"`
	MemoryBytes     int64          `json:"memory_bytes"`
	Footprint       struct {
		ReadOnly  []map[string]string `json:"read_only"`
		ReadWrite []map[string]string `json:"read_write"`
	} `json:"footprint"`
	Limitations []string `json:"limitations"`
}

func TestSimulateInvocation_Deterministic(t *testing.T) {
	srv := newTestHandler(seedSimulateStore(t), true, true)
	body := `{"function":"increment","args":[{"type":"u32","value":1}]}`

	var first simulateBody
	for i := 0; i < 2; i++ {
		w := doRequestAsUser(srv, http.MethodPost, simulatePath(simulateContract), "", contributorUser, body)
		if w.Code != http.StatusOK {
			t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
		}
		var got simulateBody
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if !got.Simulation || got.Result["status"] != "success" || got.Function != "increment" {
			t.Fatalf("unexpected simulation: %+v", got)
		}
		if len(got.Footprint.ReadOnly) != 1 || len(got.Footprint.ReadWrite) != 1 {
			t.Errorf("footprint = %+v, want one read-only and one read-write entry", got.Footprint)
		}
		if len(got.Limitations) == 0 {
			t.Error("limitations must be reported")
		}
		if i == 0 {
			first = got
			continue
		}
		if got.CPUInstructions != first.CPUInstructions || got.MemoryBytes != first.MemoryBytes || got.ResourceFee != first.ResourceFee {
			t.Errorf("simulation is not deterministic: %+v vs %+v", first, got)
		}
	}
}

func TestSimulateInvocation_OutOfBudget(t *testing.T) {
	srv := newTestHandler(seedSimulateStore(t), true, true)
	w := doRequestAsUser(srv, http.MethodPost, simulatePath(simulateContract), "", contributorUser,
		`{"function":"increment","max_cpu_instructions":10}`)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var got simulateBody
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Result["status"] != "failed" {
		t.Errorf("want failed out-of-budget result, got %+v", got.Result)
	}
}

func TestSimulateInvocation_Failures(t *testing.T) {
	srv := newTestHandler(seedSimulateStore(t), true, true)
	cases := []struct {
		name string
		id   string
		body string
		want int
	}{
		{"missing function", simulateContract, `{"args":[]}`, http.StatusUnprocessableEntity},
		{"malformed body", simulateContract, `{`, http.StatusUnprocessableEntity},
		{"unknown function", simulateContract, `{"function":"nope"}`, http.StatusUnprocessableEntity},
		{"unknown contract", "CUNKNOWNSIMULATE", `{"function":"increment"}`, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := doRequestAsUser(srv, http.MethodPost, simulatePath(tc.id), "", contributorUser, tc.body)
			if w.Code != tc.want {
				t.Fatalf("want %d, got %d (%s)", tc.want, w.Code, w.Body.String())
			}
		})
	}
}

func TestSimulateInvocation_RequiresAuth(t *testing.T) {
	srv := newTestHandler(seedSimulateStore(t), true, true)
	w := doRequestAsUser(srv, http.MethodPost, simulatePath(simulateContract), "", "", `{"function":"increment"}`)
	if w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
		t.Fatalf("anonymous simulate: want 401/403, got %d", w.Code)
	}
}

func TestSimulateInvocation_Scope(t *testing.T) {
	scope, ok := middleware.RequiredScope(http.MethodPost, "/api/v1/contracts/{id}/invocations/simulate")
	if !ok {
		t.Fatal("missing required scope mapping for POST /api/v1/contracts/{id}/invocations/simulate")
	}
	if scope != middleware.ScopeWriteContracts {
		t.Errorf("want %q, got %q", middleware.ScopeWriteContracts, scope)
	}
}
