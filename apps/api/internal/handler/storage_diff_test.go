package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sorolens/sorolens/apps/api/internal/store"
)

const diffContract = "CDIFFCONTRACT0000000000000000000000000000000000000000000000"

// seedDiffStore builds a fixture contract whose storage between ledgers 100
// and 200 has one entry of every diff kind:
//
//	counter   changed  (value 1 at 100, value 2 at 150)
//	ttl_bump  changed  (TTL extended at 150, same value)
//	owner     unchanged
//	new_key   created  (first written at 150)
//	session   expired  (temporary, live until 180)
//	removed   removed  (deleted at 150: written with a TTL that ended at 120)
func seedDiffStore(t *testing.T) *store.MockStore {
	t.Helper()
	ms := store.NewMockStore()
	if err := ms.UpsertContract(nil, store.Contract{ID: diffContract, Network: "testnet", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	entry := func(key, val, durability string, modified, liveUntil int64) store.StorageEntry {
		return store.StorageEntry{
			ContractID: diffContract, Network: "testnet",
			KeyXDR: key, KeyDecoded: key, ValueXDR: val, ValueDecoded: val,
			Durability: durability, LastModifiedLedger: modified, LiveUntilLedger: liveUntil,
			Status: "live",
		}
	}
	if err := ms.UpsertStorageEntries(nil, []store.StorageEntry{
		entry("counter", "1", "persistent", 100, 0),
		entry("counter", "2", "persistent", 150, 0),
		entry("ttl_bump", "x", "persistent", 100, 500),
		entry("ttl_bump", "x", "persistent", 150, 900),
		entry("owner", "GABC", "instance", 50, 0),
		entry("new_key", "hello", "persistent", 150, 0),
		entry("session", "tok", "temporary", 90, 180),
	}); err != nil {
		t.Fatal(err)
	}
	return ms
}

type diffBody struct {
	ContractID string `json:"contract_id"`
	FromLedger uint32 `json:"from_ledger"`
	ToLedger   uint32 `json:"to_ledger"`
	Truncated  bool   `json:"truncated"`
	Created    []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	} `json:"created"`
	Changed []struct {
		Key          string `json:"key"`
		OldValue     string `json:"old_value"`
		NewValue     string `json:"new_value"`
		OldLiveUntil int64  `json:"old_live_until"`
		NewLiveUntil int64  `json:"new_live_until"`
	} `json:"changed"`
	Removed []struct {
		Key string `json:"key"`
	} `json:"removed"`
	Expired []struct {
		Key             string `json:"key"`
		LiveUntilLedger int64  `json:"live_until_ledger"`
	} `json:"expired"`
}

func getDiff(t *testing.T, srv http.Handler, query string) (*httptest.ResponseRecorder, diffBody) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+diffContract+"/storage/diff?"+query, nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	var body diffBody
	if w.Code == http.StatusOK {
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode diff: %v", err)
		}
	}
	return w, body
}

func TestContractStorageDiff_Groups(t *testing.T) {
	srv := newTestHandler(seedDiffStore(t), true, true)

	w, body := getDiff(t, srv, "from=100&to=200")
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	if body.ContractID != diffContract || body.FromLedger != 100 || body.ToLedger != 200 {
		t.Errorf("unexpected header fields: %+v", body)
	}
	if len(body.Created) != 1 || body.Created[0].Key != "new_key" || body.Created[0].Value != "hello" {
		t.Errorf("created = %+v, want [new_key]", body.Created)
	}
	if len(body.Changed) != 2 {
		t.Fatalf("changed = %+v, want counter and ttl_bump", body.Changed)
	}
	for _, c := range body.Changed {
		switch c.Key {
		case "counter":
			if c.OldValue != "1" || c.NewValue != "2" {
				t.Errorf("counter change = %+v", c)
			}
		case "ttl_bump":
			if c.OldLiveUntil != 500 || c.NewLiveUntil != 900 {
				t.Errorf("ttl_bump change = %+v", c)
			}
		default:
			t.Errorf("unexpected changed key %q", c.Key)
		}
	}
	if len(body.Expired) != 1 || body.Expired[0].Key != "session" || body.Expired[0].LiveUntilLedger != 180 {
		t.Errorf("expired = %+v, want [session]", body.Expired)
	}
	if len(body.Removed) != 0 {
		t.Errorf("removed = %+v, want none", body.Removed)
	}
}

func TestContractStorageDiff_Filters(t *testing.T) {
	srv := newTestHandler(seedDiffStore(t), true, true)

	_, body := getDiff(t, srv, "from=100&to=200&durability=temporary")
	if len(body.Expired) != 1 || len(body.Created)+len(body.Changed)+len(body.Removed) != 0 {
		t.Errorf("durability filter: %+v", body)
	}

	_, body = getDiff(t, srv, "from=100&to=200&prefix=count")
	if len(body.Changed) != 1 || body.Changed[0].Key != "counter" || len(body.Created)+len(body.Expired) != 0 {
		t.Errorf("prefix filter: %+v", body)
	}
}

func TestContractStorageDiff_Empty(t *testing.T) {
	srv := newTestHandler(seedDiffStore(t), true, true)
	w, body := getDiff(t, srv, "from=100&to=100")
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", w.Code)
	}
	if len(body.Created)+len(body.Changed)+len(body.Removed)+len(body.Expired) != 0 {
		t.Errorf("same ledger should produce an empty diff: %+v", body)
	}
}

func TestContractStorageDiff_Validation(t *testing.T) {
	srv := newTestHandler(seedDiffStore(t), true, true)
	for _, q := range []string{"to=200", "from=100", "from=abc&to=200", "from=0&to=200", "from=300&to=200", "from=1&to=2&durability=bogus"} {
		w, _ := getDiff(t, srv, q)
		if w.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: want 422, got %d", q, w.Code)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/CUNKNOWN/storage/diff?from=1&to=2", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown contract: want 404, got %d", w.Code)
	}
}
