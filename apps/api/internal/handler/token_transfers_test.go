package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sorolens/sorolens/apps/api/internal/store"
)

func TestListTokenTransfersEmpty(t *testing.T) {
	srv := newTestHandler(store.NewMockStore(), true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+v2Addr("T")+"/transfers?network=testnet", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body)
	}
	var body map[string]any
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	transfers, ok := body["transfers"].([]any)
	if !ok || len(transfers) != 0 {
		t.Errorf("transfers: %v", body["transfers"])
	}
}

func TestListTokenTransfersReturnsData(t *testing.T) {
	ms := store.NewMockStore()
	contractID := v2Addr("T")
	now := time.Now().UTC()
	_ = ms.UpsertTokenTransfer(ctx, store.TokenTransfer{
		ContractID:     contractID,
		Network:        "testnet",
		TxHash:         testTxHash,
		Ledger:         10,
		LedgerClosedAt: now,
		EventID:        "evt-tok-1",
		TransferType:   "transfer",
		FromAddress:    "GABC",
		ToAddress:      "GDEF",
		Amount:         "1000000",
	})

	srv := newTestHandler(ms, true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+contractID+"/transfers?network=testnet", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body)
	}
	var body map[string]any
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	transfers, ok := body["transfers"].([]any)
	if !ok || len(transfers) != 1 {
		t.Fatalf("transfers: %v", body["transfers"])
	}
	tr := transfers[0].(map[string]any)
	if tr["transfer_type"] != "transfer" {
		t.Errorf("transfer_type: %v", tr["transfer_type"])
	}
	if tr["amount"] != "1000000" {
		t.Errorf("amount: %v", tr["amount"])
	}
}

func TestTokenAmountResponsesPreserveExactStrings(t *testing.T) {
	const (
		largeAmount  = "170141183460469231731687303715884105727"
		largeBalance = "9007199254740993" // 2^53 + 1, beyond JavaScript's safe integer range.
	)

	ms := store.NewMockStore()
	contractID := v2Addr("T")
	now := time.Now().UTC()

	for _, fixture := range []struct {
		eventID string
		amount  string
	}{
		{eventID: "evt-large-transfer", amount: largeAmount},
		{eventID: "evt-zero-transfer", amount: "0"},
	} {
		if err := ms.UpsertTokenTransfer(ctx, store.TokenTransfer{
			ContractID:     contractID,
			Network:        "testnet",
			TxHash:         testTxHash,
			Ledger:         10,
			LedgerClosedAt: now,
			EventID:        fixture.eventID,
			TransferType:   "transfer",
			FromAddress:    "GABC",
			ToAddress:      "GDEF",
			Amount:         fixture.amount,
		}); err != nil {
			t.Fatalf("upsert transfer %s: %v", fixture.eventID, err)
		}
	}

	for _, fixture := range []struct {
		holder  string
		balance string
	}{
		{holder: "GLARGE", balance: largeBalance},
		{holder: "GZERO", balance: "0"},
	} {
		if err := ms.UpsertTokenHolderBalance(ctx, contractID, "testnet", fixture.holder, fixture.balance); err != nil {
			t.Fatalf("upsert holder %s: %v", fixture.holder, err)
		}
	}

	srv := newTestHandler(ms, true, true)

	t.Run("transfers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+contractID+"/transfers?network=testnet", nil)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body)
		}

		var body struct {
			Transfers []map[string]json.RawMessage `json:"transfers"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode transfers: %v", err)
		}
		amounts := make(map[string]json.RawMessage, len(body.Transfers))
		for _, transfer := range body.Transfers {
			var eventID string
			if err := json.Unmarshal(transfer["event_id"], &eventID); err != nil {
				t.Fatalf("decode event_id: %v", err)
			}
			amounts[eventID] = transfer["amount"]
		}

		for eventID, want := range map[string]string{
			"evt-large-transfer": largeAmount,
			"evt-zero-transfer":  "0",
		} {
			raw, ok := amounts[eventID]
			if !ok {
				t.Fatalf("missing transfer %s", eventID)
			}
			got, ok := decodeJSONString(raw)
			if !ok {
				t.Fatalf("transfer %s amount is not a JSON string: %s", eventID, raw)
			}
			if got != want {
				t.Errorf("transfer %s amount = %s, want JSON string %q", eventID, raw, want)
			}
		}
	})

	t.Run("holders", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+contractID+"/holders?network=testnet", nil)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body)
		}

		var body struct {
			Holders []map[string]json.RawMessage `json:"holders"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode holders: %v", err)
		}
		balances := make(map[string]json.RawMessage, len(body.Holders))
		for _, holder := range body.Holders {
			var address string
			if err := json.Unmarshal(holder["holder"], &address); err != nil {
				t.Fatalf("decode holder: %v", err)
			}
			balances[address] = holder["balance"]
		}

		for address, want := range map[string]string{
			"GLARGE": largeBalance,
			"GZERO":  "0",
		} {
			raw, ok := balances[address]
			if !ok {
				t.Fatalf("missing holder %s", address)
			}
			got, ok := decodeJSONString(raw)
			if !ok {
				t.Fatalf("holder %s balance is not a JSON string: %s", address, raw)
			}
			if got != want {
				t.Errorf("holder %s balance = %s, want JSON string %q", address, raw, want)
			}
		}
	})
}

func decodeJSONString(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

func TestListTokenTransfersInvalidType(t *testing.T) {
	srv := newTestHandler(store.NewMockStore(), true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+v2Addr("T")+"/transfers?network=testnet&type=invalid", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", w.Code, w.Body)
	}
}

func TestListTokenHoldersEmpty(t *testing.T) {
	srv := newTestHandler(store.NewMockStore(), true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+v2Addr("H")+"/holders?network=testnet", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body)
	}
	var body map[string]any
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	holders, ok := body["holders"].([]any)
	if !ok || len(holders) != 0 {
		t.Errorf("holders: %v", body["holders"])
	}
}

func TestListTokenHoldersReturnsSorted(t *testing.T) {
	ms := store.NewMockStore()
	contractID := v2Addr("H")
	for _, h := range []struct{ holder, balance string }{
		{"GLOW", "500"},
		{"GHIGH", "9000"},
		{"GMID", "1000"},
	} {
		_ = ms.UpsertTokenHolderBalance(ctx, contractID, "testnet", h.holder, h.balance)
	}

	srv := newTestHandler(ms, true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+contractID+"/holders?network=testnet", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body)
	}
	var body map[string]any
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	holders, ok := body["holders"].([]any)
	if !ok || len(holders) != 3 {
		t.Fatalf("holders: %v", body["holders"])
	}
	// First holder should be GHIGH (highest balance = "9000").
	first := holders[0].(map[string]any)
	if first["holder"] != "GHIGH" {
		t.Errorf("first holder: %v (want GHIGH)", first["holder"])
	}
}
