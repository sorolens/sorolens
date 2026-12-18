package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sorolens/sorolens/apps/api/internal/handler"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

func TestBatchContractsPreview(t *testing.T) {
	for _, action := range []string{"tag", "untrack"} {
		t.Run(action, func(t *testing.T) {
			ms := seedBatchStore(t)
			// Any mutation call would fail, including a write that happened to leave the same data.
			ms.DeleteContractsErr, ms.SetContractLabelErr = errors.New("unexpected delete"), errors.New("unexpected tag")
			missing := "C" + strings.Repeat("D", 55)
			body, _ := json.Marshal(map[string]any{"ids": []string{batchIDTwo, missing, batchIDTwo, batchIDOne}, "action": action, "args": map[string]string{"label": "new"}, "preview": true})
			w := doRequestAsUser(newTestHandler(ms, true, true), "POST", "/api/v1/contracts/batch", "", contributorUser, string(body))
			if w.Code != 200 {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
			var result struct {
				Preview   bool     `json:"preview"`
				Requested int      `json:"requested"`
				Affected  int      `json:"affected"`
				Eligible  []string `json:"eligible_ids"`
				Skipped   []string `json:"skipped_ids"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if !result.Preview || result.Requested != 3 || result.Affected != 0 || !reflect.DeepEqual(result.Eligible, []string{batchIDTwo, batchIDOne}) || !reflect.DeepEqual(result.Skipped, []string{missing}) {
				t.Fatalf("preview %+v", result)
			}
			for _, id := range []string{batchIDOne, batchIDTwo} {
				c, err := ms.GetContract(context.Background(), id)
				if err != nil || c.Label != "old" {
					t.Fatalf("preview mutated %s: %+v %v", id, c, err)
				}
			}
		})
	}
}

func TestBatchPreviewUsesExistingValidation(t *testing.T) {
	tooMany := make([]string, 101)
	for i := range tooMany {
		tooMany[i] = batchIDOne
	}
	for _, body := range []map[string]any{
		{"ids": []string{batchIDOne}, "action": "tag"},
		{"ids": []string{batchIDOne}, "action": "tag", "args": map[string]string{"label": " "}},
		{"ids": []string{batchIDOne}, "action": "unknown"},
		{"ids": []string{"invalid"}, "action": "untrack"},
		{"ids": tooMany, "action": "untrack"},
	} {
		body["preview"] = true
		encoded, _ := json.Marshal(body)
		w := httptest.NewRecorder()
		(&handler.Handler{}).BatchContracts(w, httptest.NewRequest("POST", "/", strings.NewReader(string(encoded))))
		if w.Code != 422 {
			t.Fatalf("body %s: status %d", encoded, w.Code)
		}
	}
}

func TestFlatAlertLedgerRangePagination(t *testing.T) {
	ms := store.NewMockStore()
	if err := ms.UpsertMonitoredContract(ctx, store.MonitoredContract{ContractID: batchIDOne, Network: "testnet", Name: "fixture", Status: "Healthy"}); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	for i, ledger := range []int64{9, 10, 11, 12, 13, 11} {
		severity := "Critical"
		if i == 5 {
			severity = "Info"
		}
		if err := ms.InsertContractAlert(ctx, store.ContractAlert{ContractID: batchIDOne, Ledger: ledger, TxHash: fmt.Sprint(i), Severity: severity, Timestamp: base.Add(time.Duration(i) * time.Minute), Message: fmt.Sprint(i)}); err != nil {
			t.Fatal(err)
		}
	}
	srv := newTestHandler(ms, true, true)
	var ledgers []int64
	cursor := ""
	for page := 0; ; page++ {
		if page > 3 {
			t.Fatal("pagination did not terminate")
		}
		q := url.Values{"flat": {"true"}, "from": {"10"}, "to": {"12"}, "severity": {"critical"}, "network": {"testnet"}, "limit": {"2"}, "cursor": {cursor}}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/alerts?"+q.Encode(), nil))
		if w.Code != 200 {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		var result struct {
			Alerts []struct {
				Ledger int64 `json:"ledger"`
			} `json:"alerts"`
			Next string `json:"next_cursor"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		for _, row := range result.Alerts {
			ledgers = append(ledgers, row.Ledger)
		}
		if result.Next == "" {
			break
		}
		cursor = result.Next
	}
	if !reflect.DeepEqual(ledgers, []int64{12, 11, 10}) {
		t.Fatalf("ledgers %v", ledgers)
	}
	for _, query := range []string{"from=12&to=10", "from=-1", "to=invalid"} {
		w := httptest.NewRecorder()
		(&handler.Handler{}).ListAlerts(w, httptest.NewRequest("GET", "/?flat=true&"+query, nil))
		if w.Code != 422 {
			t.Fatalf("%s: status %d", query, w.Code)
		}
	}
}

func TestStorageExpiringWithinBeforePagination(t *testing.T) {
	ms := store.NewMockStore()
	if err := ms.UpsertSyncState(ctx, store.SyncState{ContractID: batchIDOne, LastLedger: 100}); err != nil {
		t.Fatal(err)
	}
	entries := []store.StorageEntry{}
	for i, ledger := range []int64{1000, 100, 110, 111, 99, 100, 0} {
		status := "live"
		if i == 5 {
			status = "archived"
		}
		entries = append(entries, store.StorageEntry{ContractID: batchIDOne, Network: "testnet", KeyXDR: fmt.Sprintf("key-%d", i), LiveUntilLedger: ledger, Status: status, Durability: "persistent"})
	}
	if err := ms.UpsertStorageEntries(ctx, entries); err != nil {
		t.Fatal(err)
	}
	srv := newTestHandler(ms, true, true)
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"expiring_within=10&limit=1", []string{"key-1", "key-2"}},
		{"expiring_within=0&limit=1", []string{"key-1"}},
		{"expiring_within=10&status=archived", []string{}},
		{"limit=200", []string{"key-0", "key-1", "key-2", "key-3", "key-4", "key-5", "key-6"}},
	} {
		keys := []string{}
		cursor := ""
		for page := 0; ; page++ {
			if page > 8 {
				t.Fatal("pagination did not terminate")
			}
			w := httptest.NewRecorder()
			srv.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/contracts/"+batchIDOne+"/storage?"+tc.query+"&cursor="+url.QueryEscape(cursor), nil))
			if w.Code != 200 {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
			var result struct {
				Storage []struct {
					Key string `json:"key_xdr"`
				} `json:"storage"`
				Next string `json:"next_cursor"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			for _, row := range result.Storage {
				keys = append(keys, row.Key)
			}
			if result.Next == "" {
				break
			}
			cursor = result.Next
		}
		if !reflect.DeepEqual(keys, tc.want) {
			t.Fatalf("%s: keys %v, want %v", tc.query, keys, tc.want)
		}
	}
	for _, value := range []string{"", "-1", "1.5", "4294967296", "bad"} {
		w := httptest.NewRecorder()
		(&handler.Handler{}).ListStorageEntries(w, httptest.NewRequest("GET", "/?expiring_within="+value, nil))
		if w.Code != 422 {
			t.Fatalf("%q: status %d", value, w.Code)
		}
	}
	// No sync state means there is no known current ledger to anchor the horizon.
	if err := ms.UpsertStorageEntries(ctx, []store.StorageEntry{{ContractID: batchIDTwo, KeyXDR: "unknown", LiveUntilLedger: 1, Status: "live"}}); err != nil {
		t.Fatal(err)
	}
	zero := uint32(10)
	rows, _, err := ms.ListStorageEntries(ctx, batchIDTwo, "", 1, store.StorageFilters{ExpiringWithin: &zero})
	if err != nil || len(rows) != 0 {
		t.Fatalf("missing sync: %+v %v", rows, err)
	}
}
