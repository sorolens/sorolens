package poller

import (
	"context"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/sorolens/sorolens/services/indexer/internal/wasm"
)

// upgradeRPC serves contract-instance and contract-code entries from a mutable
// hash/code pair and lets a test fail either read.
type upgradeRPC struct {
	hash          []byte
	code          []byte
	failInstance  bool
	failCode      bool
	instanceCalls int
	codeCalls     int
}

func (r *upgradeRPC) GetLatestLedger(context.Context) (*LatestLedger, error) {
	return &LatestLedger{Sequence: 1}, nil
}

func (r *upgradeRPC) GetEvents(context.Context, uint32, uint32, []EventFilter) (*GetEventsResult, error) {
	return &GetEventsResult{}, nil
}

func (r *upgradeRPC) GetTransaction(context.Context, string) (*TransactionResult, error) {
	return &TransactionResult{}, nil
}

func (r *upgradeRPC) GetContractWasmHash(context.Context, string) (string, error) {
	return "", nil
}

func (r *upgradeRPC) GetLedgerEntries(_ context.Context, keys []string) (*GetLedgerEntriesResult, error) {
	if len(keys) == 0 {
		return &GetLedgerEntriesResult{}, nil
	}
	instKey, err := wasm.ContractInstanceKey(contractID())
	if err != nil {
		return nil, err
	}
	if keys[0] == instKey {
		r.instanceCalls++
		if r.failInstance {
			return nil, errors.New("transient instance read")
		}
		return &GetLedgerEntriesResult{Entries: []LedgerEntry{{Key: keys[0], XDR: instanceEntryXDR(r.hash)}}}, nil
	}
	r.codeCalls++
	if r.failCode {
		return nil, errors.New("transient code read")
	}
	codeKey, err := wasm.ContractCodeKey(hex.EncodeToString(r.hash))
	if err != nil {
		return nil, err
	}
	if keys[0] != codeKey {
		return &GetLedgerEntriesResult{}, nil
	}
	return &GetLedgerEntriesResult{Entries: []LedgerEntry{{Key: keys[0], XDR: codeEntryXDR(r.code, r.hash)}}}, nil
}

func TestCacheContractSpecRefreshesOnlyWhenHashChanges(t *testing.T) {
	code := wasmWithSpec(t)
	hashA := specHash()
	hashB := specHash()
	hashB[0] = 0xFF

	store := newSpecStore()
	rpc := &upgradeRPC{hash: hashA, code: code}
	p := &Poller{store: store, log: testLogger()}
	contract := Contract{ID: contractID(), Network: "testnet"}

	// A is fetched and parsed once; the second pass reuses it.
	p.cacheContractSpec(context.Background(), rpc, contract)
	p.cacheContractSpec(context.Background(), rpc, contract)
	if rpc.codeCalls != 1 {
		t.Fatalf("code fetches after two A passes = %d, want 1", rpc.codeCalls)
	}
	if store.upserts != 1 || store.saved[contract.ID].WasmHash != hex.EncodeToString(hashA) {
		t.Fatalf("after two A passes: upserts=%d hash=%q", store.upserts, store.saved[contract.ID].WasmHash)
	}

	// A successful B read refreshes the cached row.
	rpc.hash = hashB
	rpc.code = code
	p.cacheContractSpec(context.Background(), rpc, contract)
	if rpc.codeCalls != 2 {
		t.Fatalf("code fetches after B pass = %d, want 2", rpc.codeCalls)
	}
	if store.upserts != 2 || store.saved[contract.ID].WasmHash != hex.EncodeToString(hashB) {
		t.Fatalf("after B pass: upserts=%d hash=%q", store.upserts, store.saved[contract.ID].WasmHash)
	}

	// A subsequent B pass neither fetches nor rewrites.
	p.cacheContractSpec(context.Background(), rpc, contract)
	if rpc.codeCalls != 2 || store.upserts != 2 {
		t.Fatalf("repeated B pass fetched code (%d) or upserted (%d)", rpc.codeCalls, store.upserts)
	}
}

func TestCacheContractSpecKeepsLastUsableSpecOnFailedRefresh(t *testing.T) {
	code := wasmWithSpec(t)
	hashA := specHash()
	hashB := specHash()
	hashB[0] = 0xFF

	store := newSpecStore()
	rpc := &upgradeRPC{hash: hashA, code: code}
	p := &Poller{store: store, log: testLogger()}
	contract := Contract{ID: contractID()}

	p.cacheContractSpec(context.Background(), rpc, contract)
	if store.upserts != 1 {
		t.Fatalf("initial upserts = %d, want 1", store.upserts)
	}

	// B's code fetch fails: A stays in the cache and is not relabelled.
	rpc.hash = hashB
	rpc.failCode = true
	p.cacheContractSpec(context.Background(), rpc, contract)
	if store.upserts != 1 || store.saved[contract.ID].WasmHash != hex.EncodeToString(hashA) {
		t.Fatalf("failed B fetch changed cache: upserts=%d hash=%q", store.upserts, store.saved[contract.ID].WasmHash)
	}

	// Retrying B succeeds and replaces A.
	rpc.failCode = false
	p.cacheContractSpec(context.Background(), rpc, contract)
	if store.upserts != 2 || store.saved[contract.ID].WasmHash != hex.EncodeToString(hashB) {
		t.Fatalf("retry did not refresh cache: upserts=%d hash=%q", store.upserts, store.saved[contract.ID].WasmHash)
	}

	// A transient instance read also keeps the latest usable spec.
	rpc.failInstance = true
	rpc.hash = hashA
	p.cacheContractSpec(context.Background(), rpc, contract)
	if store.upserts != 2 || store.saved[contract.ID].WasmHash != hex.EncodeToString(hashB) {
		t.Fatalf("failed hash lookup changed cache: upserts=%d hash=%q", store.upserts, store.saved[contract.ID].WasmHash)
	}
}
