package handler_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestRequeueParkedTransactions(t *testing.T) {
	ms := seedRBACUsers(t)
	ms.SeedParkedTransaction("testnet", "tx1")
	ms.SeedParkedTransaction("testnet", "tx2")
	ms.SeedParkedTransaction("mainnet", "tx3")
	srv := newTestHandler(ms, true, true)

	w := doRequestAsUser(srv, http.MethodPost, "/api/v1/indexer/parked/requeue?network=testnet", "", adminUser, "{}")
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	var body struct {
		Requeued int64 `json:"requeued"`
		Parked   int64 `json:"parked"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Requeued != 2 || body.Parked != 2 {
		t.Errorf("body = %+v, want requeued=2 parked=2", body)
	}
	for _, pt := range ms.ParkedTransactions() {
		if pt.Requeued != (pt.Network == "testnet") {
			t.Errorf("%s requeued=%v", pt.TxHash, pt.Requeued)
		}
	}
}

func TestRequeueParkedTransactions_RequiresAdmin(t *testing.T) {
	srv := newTestHandler(seedRBACUsers(t), true, true)
	for _, user := range []string{"", viewerUser, contributorUser} {
		w := doRequestAsUser(srv, http.MethodPost, "/api/v1/indexer/parked/requeue", "", user, "{}")
		if w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
			t.Errorf("user %q: want 401/403, got %d", user, w.Code)
		}
	}
}
