package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sorolens/sorolens/apps/api/internal/store"
)

func seededUpgradeStore(t *testing.T) *store.MockStore {
	t.Helper()
	ms := store.NewMockStore()
	if err := ms.UpsertContract(nil, store.Contract{ID: "CONTRACT_A", Network: "testnet", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	for _, u := range []store.ContractUpgrade{
		{ContractID: "CONTRACT_A", FromHash: "aaa", ToHash: "bbb", Ledger: 300, TxHash: "tx_older", At: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
		{ContractID: "CONTRACT_A", FromHash: "bbb", ToHash: "ccc", Ledger: 500, TxHash: "tx_newer", At: time.Date(2025, 1, 3, 0, 0, 0, 0, time.UTC)},
	} {
		if err := ms.InsertContractUpgrade(nil, u); err != nil {
			t.Fatal(err)
		}
	}
	return ms
}

func TestListContractUpgrades(t *testing.T) {
	srv := newTestHandler(seededUpgradeStore(t), true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/CONTRACT_A/upgrades", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}

	var body struct {
		Upgrades []struct {
			ContractID string    `json:"contract_id"`
			FromHash   string    `json:"from_hash"`
			ToHash     string    `json:"to_hash"`
			Ledger     int64     `json:"ledger"`
			TxHash     string    `json:"tx_hash"`
			At         time.Time `json:"at"`
		} `json:"upgrades"`
	}
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Upgrades) != 2 {
		t.Fatalf("want 2 upgrades, got %d", len(body.Upgrades))
	}
	// Reverse-chronological order: newest ledger first.
	if body.Upgrades[0].ToHash != "ccc" {
		t.Errorf("want newest first (ccc), got %s", body.Upgrades[0].ToHash)
	}
	if body.Upgrades[1].ToHash != "bbb" {
		t.Errorf("want second newest (bbb), got %s", body.Upgrades[1].ToHash)
	}
}

func TestListContractUpgrades_NotFound(t *testing.T) {
	srv := newTestHandler(store.NewMockStore(), true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/CNOTRACKED/upgrades", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d (%s)", w.Code, w.Body.String())
	}
	var env map[string]any
	if err := json.NewDecoder(w.Body).Decode(&env); err != nil {
		t.Fatal(err)
	}
	errObj, ok := env["error"].(map[string]any)
	if !ok {
		t.Fatalf("missing error envelope: %v", env)
	}
	if errObj["code"] != "NOT_FOUND" {
		t.Errorf("want code NOT_FOUND, got %v", errObj["code"])
	}
}

func TestListContractUpgrades_EmptyHistory(t *testing.T) {
	ms := store.NewMockStore()
	if err := ms.UpsertContract(nil, store.Contract{ID: "CONTRACT_A", Network: "testnet", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	srv := newTestHandler(ms, true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/CONTRACT_A/upgrades", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var body struct {
		Upgrades []any `json:"upgrades"`
	}
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Upgrades) != 0 {
		t.Fatalf("want empty list, got %v", body.Upgrades)
	}
}

func TestListContractUpgrades_WasmHashFilter(t *testing.T) {
	hashA := strings.Repeat("a", 64)
	hashB := strings.Repeat("b", 64)
	hashUnused := strings.Repeat("c", 64)

	ms := store.NewMockStore()
	if err := ms.UpsertContract(nil, store.Contract{ID: "CONTRACT_A", Network: "testnet", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	// A -> B -> A deployment sequence.
	for _, u := range []store.ContractUpgrade{
		{ContractID: "CONTRACT_A", FromHash: "", ToHash: hashA, Ledger: 100, TxHash: "tx1", At: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		{ContractID: "CONTRACT_A", FromHash: hashA, ToHash: hashB, Ledger: 200, TxHash: "tx2", At: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
		{ContractID: "CONTRACT_A", FromHash: hashB, ToHash: hashA, Ledger: 300, TxHash: "tx3", At: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)},
	} {
		if err := ms.InsertContractUpgrade(nil, u); err != nil {
			t.Fatal(err)
		}
	}

	srv := newTestHandler(ms, true, true)

	// Filtering by hashA (uppercase input normalized) returns both deployments of A, newest first.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/CONTRACT_A/upgrades?wasm_hash="+strings.ToUpper(hashA), nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var body struct {
		Upgrades []struct {
			FromHash string `json:"from_hash"`
			ToHash   string `json:"to_hash"`
			Ledger   int64  `json:"ledger"`
		} `json:"upgrades"`
	}
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Upgrades) != 2 {
		t.Fatalf("want 2 upgrades to hashA, got %d (%+v)", len(body.Upgrades), body.Upgrades)
	}
	if body.Upgrades[0].Ledger != 300 || body.Upgrades[1].Ledger != 100 {
		t.Errorf("chronological order not preserved: got ledgers [%d, %d], want [300, 100]", body.Upgrades[0].Ledger, body.Upgrades[1].Ledger)
	}

	// Filtering by unused hash returns empty slice.
	reqEmpty := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/CONTRACT_A/upgrades?wasm_hash="+hashUnused, nil)
	wEmpty := httptest.NewRecorder()
	srv.ServeHTTP(wEmpty, reqEmpty)
	if wEmpty.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", wEmpty.Code)
	}
	var emptyBody struct {
		Upgrades []any `json:"upgrades"`
	}
	if err := json.NewDecoder(wEmpty.Body).Decode(&emptyBody); err != nil {
		t.Fatal(err)
	}
	if len(emptyBody.Upgrades) != 0 {
		t.Fatalf("want 0 upgrades for unused hash, got %d", len(emptyBody.Upgrades))
	}

	// Malformed hashes are rejected with 422 on both v1 and v2.
	for _, bad := range []string{"", "abc", strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("g", 64)} {
		for _, base := range []string{"/api/v1/contracts/CONTRACT_A/upgrades", "/api/v2/contracts/CONTRACT_A/upgrades"} {
			badReq := httptest.NewRequest(http.MethodGet, base+"?wasm_hash="+bad, nil)
			badW := httptest.NewRecorder()
			srv.ServeHTTP(badW, badReq)
			if badW.Code != http.StatusUnprocessableEntity {
				t.Errorf("%s?wasm_hash=%q: want 422, got %d", base, bad, badW.Code)
			}
		}
	}
}
