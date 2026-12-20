package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sorolens/sorolens/apps/api/internal/store"
)

var ctx = context.Background()

const testTxHash = "aabbccdd" + "00112233" + "44556677" + "8899aabb" + "ccddeeff" + "00112233" + "44556677" + "8899aabb"

func TestGetTransactionNotFound(t *testing.T) {
	srv := newTestHandler(store.NewMockStore(), true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transactions/"+testTxHash, nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body)
	}
}

func TestGetTransactionInvalidHash(t *testing.T) {
	srv := newTestHandler(store.NewMockStore(), true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transactions/not-a-hash", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body)
	}
}

func TestGetTransactionReturnsInvocationAndEvents(t *testing.T) {
	ms := store.NewMockStore()
	now := time.Now().UTC()
	inv := store.Invocation{
		TxHash:         testTxHash,
		ContractID:     v2Addr("I"),
		Network:        "testnet",
		Ledger:         42,
		LedgerClosedAt: now,
		Status:         "SUCCESS",
		FunctionName:   "transfer",
	}
	_ = ms.BatchInsertInvocations(ctx, []store.Invocation{inv})
	_ = ms.BatchInsertEvents(ctx, []store.Event{{
		ID:             "evt-1",
		ContractID:     v2Addr("I"),
		Network:        "testnet",
		Ledger:         42,
		LedgerClosedAt: now,
		TxHash:         testTxHash,
		Type:           "contract",
	}})

	srv := newTestHandler(ms, true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transactions/"+testTxHash, nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body)
	}
	var body map[string]any
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["tx_hash"] != testTxHash {
		t.Errorf("tx_hash: %v", body["tx_hash"])
	}
	events, ok := body["events"].([]any)
	if !ok || len(events) != 1 {
		t.Errorf("events: %v", body["events"])
	}
	if body["invocation"] == nil {
		t.Error("invocation must be set")
	}
}

func TestGetLedgerNotFound(t *testing.T) {
	srv := newTestHandler(store.NewMockStore(), true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ledgers/9999?network=testnet", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body)
	}
}

func TestGetLedgerInvalidSequence(t *testing.T) {
	srv := newTestHandler(store.NewMockStore(), true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ledgers/abc?network=testnet", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body)
	}
}

func TestGetLedgerReturnsSummary(t *testing.T) {
	ms := store.NewMockStore()
	now := time.Now().UTC()
	_ = ms.BatchInsertInvocations(ctx, []store.Invocation{{
		TxHash:         testTxHash,
		ContractID:     v2Addr("L"),
		Network:        "testnet",
		Ledger:         100,
		LedgerClosedAt: now,
		Status:         "SUCCESS",
	}})
	_ = ms.BatchInsertEvents(ctx, []store.Event{{
		ID:             "evt-led",
		ContractID:     v2Addr("L"),
		Network:        "testnet",
		Ledger:         100,
		LedgerClosedAt: now,
		TxHash:         testTxHash,
	}})

	srv := newTestHandler(ms, true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ledgers/100?network=testnet", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body)
	}
	var body map[string]any
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["sequence"] != float64(100) {
		t.Errorf("sequence: %v", body["sequence"])
	}
	if body["tx_count"] != float64(1) {
		t.Errorf("tx_count: %v", body["tx_count"])
	}
	if body["event_count"] != float64(1) {
		t.Errorf("event_count: %v", body["event_count"])
	}
}

func getTransaction(t *testing.T, ms *store.MockStore, query string) map[string]any {
	t.Helper()
	srv := newTestHandler(ms, true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transactions/"+testTxHash+query, nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body)
	}
	var body map[string]any
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return body
}

// assertSummary checks the compact shape and its counts.
func assertSummary(t *testing.T, body map[string]any, events, invocations, calls int) {
	t.Helper()
	for _, key := range []string{"events", "invocation", "trace"} {
		if _, ok := body[key]; ok {
			t.Errorf("summary response must omit %q", key)
		}
	}
	got, ok := body["summary"].(map[string]any)
	if !ok {
		t.Fatalf("summary: %v", body["summary"])
	}
	for key, want := range map[string]int{
		"event_count":      events,
		"invocation_count": invocations,
		"call_count":       calls,
	} {
		if got[key] != float64(want) {
			t.Errorf("%s = %v, want %d", key, got[key], want)
		}
	}
}

func TestGetTransactionSummaryMatchesDetail(t *testing.T) {
	ms := store.NewMockStore()
	now := time.Now().UTC()
	_ = ms.BatchInsertInvocations(ctx, []store.Invocation{{
		TxHash: testTxHash, ContractID: v2Addr("I"), Network: "testnet",
		Ledger: 42, LedgerClosedAt: now, Status: "SUCCESS", FunctionName: "swap",
	}})
	event := store.Event{
		ContractID: v2Addr("I"), Network: "testnet", Ledger: 42,
		LedgerClosedAt: now, TxHash: testTxHash, Type: "contract",
	}
	first, second := event, event
	first.ID, second.ID = "evt-1", "evt-2"
	_ = ms.BatchInsertEvents(ctx, []store.Event{first, second})
	_ = ms.BatchInsertCallEdges(ctx, []store.CallEdge{{
		TxHash: testTxHash, ParentSpanID: "0", ChildSpanID: "0.0",
		CalleeContractID: v2Addr("J"), FunctionName: "transfer",
		Depth: 1, Network: "testnet", Ledger: 42,
	}})

	detail := getTransaction(t, ms, "")
	if _, ok := detail["summary"]; ok {
		t.Error("default response must not carry a summary")
	}
	events := len(detail["events"].([]any))
	calls := int(detail["trace"].(map[string]any)["edge_count"].(float64))
	if events != 2 || calls != 1 || detail["invocation"] == nil {
		t.Fatalf("fixture: events=%d calls=%d invocation=%v", events, calls, detail["invocation"])
	}

	body := getTransaction(t, ms, "?summary=true")
	assertSummary(t, body, events, 1, calls)
	for _, key := range []string{"tx_hash", "ledger", "status", "network"} {
		if body[key] != detail[key] {
			t.Errorf("%s = %v, want %v", key, body[key], detail[key])
		}
	}
}

func TestGetTransactionSummaryWithoutEvents(t *testing.T) {
	ms := store.NewMockStore()
	_ = ms.BatchInsertInvocations(ctx, []store.Invocation{{
		TxHash: testTxHash, ContractID: v2Addr("I"), Network: "testnet",
		Ledger: 42, LedgerClosedAt: time.Now().UTC(), Status: "SUCCESS",
	}})
	assertSummary(t, getTransaction(t, ms, "?summary=true"), 0, 1, 0)
}

func TestGetTransactionSummaryInvalidValue(t *testing.T) {
	srv := newTestHandler(store.NewMockStore(), true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transactions/"+testTxHash+"?summary=maybe", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body)
	}
}
