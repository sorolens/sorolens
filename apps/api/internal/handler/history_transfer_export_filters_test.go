package handler_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sorolens/sorolens/apps/api/internal/handler"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

func TestTTLHistoryKeyFilterPagination(t *testing.T) {
	ms := store.NewMockStore()
	contract := v2Addr("T")
	for i := 0; i < 4; i++ {
		for _, key := range []string{"AAAAAA==", "AAAABA=="} {
			if err := ms.RecordTTLOperation(ctx, store.TTLOperation{ContractID: contract, Network: "testnet", TxHash: fmt.Sprintf("tx-%d", i), Ledger: uint32(i + 1), KeyXDR: key, OpType: store.TTLOpExtend}); err != nil {
				t.Fatal(err)
			}
		}
	}
	srv := newTestHandler(ms, true, true)
	for _, key := range []string{"", "AAAAAA==", "AAAABA==", "absent"} {
		t.Run(key, func(t *testing.T) {
			seen := map[string]bool{}
			cursor := ""
			for page := 0; ; page++ {
				if page > 8 {
					t.Fatal("pagination did not terminate")
				}
				query := url.Values{"limit": {"2"}, "cursor": {cursor}}
				if key != "" {
					query.Set("key_xdr", key)
				}
				w := httptest.NewRecorder()
				srv.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/contracts/"+contract+"/ttl-history?"+query.Encode(), nil))
				if w.Code != 200 {
					t.Fatalf("status %d: %s", w.Code, w.Body)
				}
				var body struct {
					Operations []store.TTLOperation `json:"operations"`
					Next       string               `json:"next_cursor"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				for _, op := range body.Operations {
					if seen[op.ID] {
						t.Fatalf("duplicate operation %s", op.ID)
					}
					if key != "" && op.KeyXDR != key {
						t.Fatalf("wrong key %q", op.KeyXDR)
					}
					seen[op.ID] = true
				}
				cursor = body.Next
				if cursor == "" {
					break
				}
			}
			want := 4
			if key == "" {
				want = 8
			}
			if key == "absent" {
				want = 0
			}
			if len(seen) != want {
				t.Fatalf("got %d rows, want %d", len(seen), want)
			}
		})
	}
}

func TestTokenTransfersTransactionFilterPagination(t *testing.T) {
	ms := store.NewMockStore()
	contract := v2Addr("T")
	hash := strings.Repeat("a", 64)
	amount := "170141183460469231731687303715884105727"
	for i := 1; i <= 12; i++ {
		tx := hash
		if i%2 != 0 {
			tx = strings.Repeat("b", 64)
		}
		if err := ms.UpsertTokenTransfer(ctx, store.TokenTransfer{ContractID: contract, Network: "testnet", TxHash: tx, Ledger: uint32(i), EventID: fmt.Sprintf("event-%d", i), TransferType: "transfer", Amount: amount}); err != nil {
			t.Fatal(err)
		}
	}
	srv := newTestHandler(ms, true, true)
	var ids []int64
	cursor := ""
	for page := 0; ; page++ {
		if page > 6 {
			t.Fatal("pagination did not terminate")
		}
		query := url.Values{"tx_hash": {strings.ToUpper(hash)}, "network": {"testnet"}, "type": {"transfer"}, "from": {"2"}, "to": {"10"}, "limit": {"2"}, "cursor": {cursor}}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/contracts/"+contract+"/transfers?"+query.Encode(), nil))
		if w.Code != 200 {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		var body struct {
			Transfers []struct {
				ID     int64  `json:"id"`
				Hash   string `json:"tx_hash"`
				Amount string `json:"amount"`
			} `json:"transfers"`
			Next string `json:"next_cursor"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		for _, transfer := range body.Transfers {
			if transfer.Hash != hash || transfer.Amount != amount {
				t.Fatalf("unexpected transfer %+v", transfer)
			}
			ids = append(ids, transfer.ID)
		}
		cursor = body.Next
		if cursor == "" {
			break
		}
	}
	if !reflect.DeepEqual(ids, []int64{10, 8, 6, 4, 2}) {
		t.Fatalf("IDs %v", ids)
	}
}

func TestTokenTransferInvalidHashBeforeStore(t *testing.T) {
	// A nil store panics if validation ever reaches a query.
	h := &handler.Handler{}
	for _, hash := range []string{"", "short", strings.Repeat("g", 64), strings.Repeat("a", 63)} {
		w := httptest.NewRecorder()
		h.ListTokenTransfers(w, httptest.NewRequest("GET", "/?tx_hash="+hash, nil))
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("hash %q: status %d", hash, w.Code)
		}
	}
}

func TestHealthHistoryComputedAtCutoff(t *testing.T) {
	const contract = "CONTRACT_A"
	ms := seededHealthScoreStore(t, contract)
	cutoff := time.Date(2026, 7, 1, 10, 30, 0, 0, time.UTC)
	for i, at := range []time.Time{cutoff.Add(-time.Hour), cutoff, cutoff.Add(time.Hour)} {
		if err := ms.UpsertContractHealthScore(ctx, store.ContractHealthScore{ContractID: contract, Score: int32(70 + i), ComputedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	srv := newTestHandler(ms, true, true)
	for _, tc := range []struct {
		since string
		limit string
		want  []int32
	}{
		{cutoff.Format(time.RFC3339), "2", []int32{71, 72}},
		{cutoff.Format(time.RFC3339), "1", []int32{72}},
		{cutoff.Add(2 * time.Hour).Format(time.RFC3339), "2", []int32{}},
		{cutoff.Format(time.RFC3339), "", []int32{71, 72}},
	} {
		query := url.Values{"history_since": {tc.since}}
		if tc.limit != "" {
			query.Set("history_limit", tc.limit)
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/contracts/"+contract+"/health-score?"+query.Encode(), nil))
		if w.Code != 200 {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		var body struct {
			Score   int32                     `json:"score"`
			History []store.HealthScoreSample `json:"history"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		scores := make([]int32, 0, len(body.History))
		for _, sample := range body.History {
			scores = append(scores, sample.Score)
		}
		if body.Score != 72 || !reflect.DeepEqual(scores, tc.want) {
			t.Fatalf("score %d,history %v,want %v", body.Score, scores, tc.want)
		}
	}
	h := &handler.Handler{}
	for _, value := range []string{"", "yesterday", "2026-07-01"} {
		w := httptest.NewRecorder()
		h.GetContractHealthScore(w, httptest.NewRequest("GET", "/?history_since="+value, nil))
		if w.Code != 422 {
			t.Fatalf("invalid cutoff status %d", w.Code)
		}
	}
}

func TestEventsCSVSuccessfulCallMatchesPagedListing(t *testing.T) {
	ms := store.NewMockStore()
	for i := 1; i <= 6; i++ {
		err := ms.BatchInsertEvents(ctx, []store.Event{{ID: fmt.Sprintf("event-%d", i), ContractID: csvContractID, Network: "testnet", Ledger: uint32(i), LedgerClosedAt: csvClosedAt, Type: "contract", InSuccessfulCall: i%2 == 0}})
		if err != nil {
			t.Fatal(err)
		}
	}
	srv := newTestHandler(ms, true, true)
	for _, value := range []string{"", "true", "false"} {
		query := url.Values{"network": {"testnet"}, "type": {"contract"}, "from": {"1"}, "to": {"6"}}
		if value != "" {
			query.Set("in_successful_call", value)
		}
		w := getCSVRows(t, srv, "/api/v1/contracts/"+csvContractID+"/events.csv?"+query.Encode())
		if w.Code != 200 {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		rows := parseCSV(t, w.Body.String())
		if !reflect.DeepEqual(rows[0], csvEventColumns) {
			t.Fatalf("changed columns %v", rows[0])
		}
		csvIDs := []string{}
		for _, row := range rows[1:] {
			csvIDs = append(csvIDs, row[0])
		}
		listed := []string{}
		cursor := ""
		for page := 0; ; page++ {
			if page > 4 {
				t.Fatal("pagination did not terminate")
			}
			query.Set("limit", "2")
			query.Set("cursor", cursor)
			response := httptest.NewRecorder()
			srv.ServeHTTP(response, httptest.NewRequest("GET", "/api/v1/contracts/"+csvContractID+"/events?"+query.Encode(), nil))
			if response.Code != 200 {
				t.Fatalf("listing status %d: %s", response.Code, response.Body)
			}
			var body struct {
				Events []struct {
					ID string `json:"id"`
				} `json:"events"`
				Next string `json:"next_cursor"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			for _, event := range body.Events {
				listed = append(listed, event.ID)
			}
			cursor = body.Next
			if cursor == "" {
				break
			}
		}
		sort.Strings(csvIDs)
		sort.Strings(listed)
		want := 3
		if value == "" {
			want = 6
		}
		if len(csvIDs) != want || !reflect.DeepEqual(csvIDs, listed) {
			t.Fatalf("value %q: CSV %v, listing %v", value, csvIDs, listed)
		}
	}
	h := &handler.Handler{}
	for _, value := range []string{"1", "TRUE", "invalid"} {
		w := httptest.NewRecorder()
		h.ExportEventsCSV(w, httptest.NewRequest("GET", "/?in_successful_call="+value, nil))
		if w.Code != 422 || w.Header().Get("Content-Disposition") != "" || strings.HasPrefix(w.Header().Get("Content-Type"), "text/csv") {
			t.Fatalf("invalid value wrote CSV: %d %v", w.Code, w.Header())
		}
	}
}
