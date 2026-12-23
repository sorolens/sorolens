package handler_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sorolens/sorolens/apps/api/internal/config"
	"github.com/sorolens/sorolens/apps/api/internal/handler"
	"github.com/sorolens/sorolens/apps/api/internal/router"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

// testLogger returns a logger that discards output so failing assertions are
// not buried in request logs.
func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

// v2Addr builds a syntactically valid 56-character C-address from a repeated
// character, so seeded test contracts pass validateContractID.
func v2Addr(ch string) string { return "C" + strings.Repeat(ch, 55) }

func seedLiveStore(t *testing.T) (*store.MockStore, string, string, string) {
	t.Helper()
	ms := store.NewMockStore()
	a, b, c := v2Addr("A"), v2Addr("B"), v2Addr("C")
	now := time.Now().UTC()
	for _, ct := range []store.Contract{
		{ID: a, Network: "testnet", Label: "Alpha", Status: "active", AddedAt: now},
		{ID: b, Network: "testnet", Label: "Beta", Status: "active", AddedAt: now},
		{ID: c, Network: "mainnet", Status: "active", AddedAt: now},
	} {
		if err := ms.UpsertContract(context.Background(), ct); err != nil {
			t.Fatal(err)
		}
	}
	return ms, a, b, c
}

func getJSON(t *testing.T, srv http.Handler, path string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	var body map[string]any
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("GET %s: decode body: %v", path, err)
	}
	return w.Code, body
}

// TestV2ListPaginationEnvelope pins the v2 list contract: a `data` array plus a
// `pagination` object with an opaque cursor, on every list endpoint.
func TestV2ListPaginationEnvelope(t *testing.T) {
	ms, _, _, _ := seedLiveStore(t)
	srv := newTestHandler(ms, true, true)

	code, body := getJSON(t, srv, "/api/v2/contracts?limit=2")
	if code != http.StatusOK {
		t.Fatalf("want 200, got %d", code)
	}

	data, ok := body["data"].([]any)
	if !ok {
		t.Fatalf("want data array, got %T", body["data"])
	}
	if len(data) != 2 {
		t.Fatalf("want 2 items, got %d", len(data))
	}

	pg, ok := body["pagination"].(map[string]any)
	if !ok {
		t.Fatalf("want pagination object, got %T", body["pagination"])
	}
	if pg["has_more"] != true {
		t.Errorf("want has_more=true on a truncated page, got %v", pg["has_more"])
	}
	cursor, ok := pg["next_cursor"].(string)
	if !ok || cursor == "" {
		t.Fatalf("want non-empty next_cursor, got %v", pg["next_cursor"])
	}

	// The cursor must actually advance: the next page returns the remaining
	// contract and reports that it is the last page.
	code, body = getJSON(t, srv, "/api/v2/contracts?limit=2&cursor="+cursor)
	if code != http.StatusOK {
		t.Fatalf("want 200 on page 2, got %d", code)
	}
	data, _ = body["data"].([]any)
	if len(data) != 1 {
		t.Fatalf("want 1 item on page 2, got %d", len(data))
	}
	pg, _ = body["pagination"].(map[string]any)
	if pg["has_more"] != false {
		t.Errorf("want has_more=false on last page, got %v", pg["has_more"])
	}
	if pg["next_cursor"] != nil {
		t.Errorf("want next_cursor=null on last page, got %v", pg["next_cursor"])
	}
}

// TestV2TimestampsAreRFC3339 enforces convention 3: v2 never returns a unix
// epoch or a non-RFC3339 time.
func TestV2TimestampsAreRFC3339(t *testing.T) {
	ms, a, _, _ := seedLiveStore(t)
	srv := newTestHandler(ms, true, true)

	code, body := getJSON(t, srv, "/api/v2/contracts/"+a)
	if code != http.StatusOK {
		t.Fatalf("want 200, got %d", code)
	}

	addedAt, ok := body["added_at"].(string)
	if !ok {
		t.Fatalf("want added_at string, got %T", body["added_at"])
	}
	if _, err := time.Parse(time.RFC3339, addedAt); err != nil {
		t.Errorf("added_at %q is not RFC3339: %v", addedAt, err)
	}

	// Nullable timestamps stay present as explicit null (convention 4).
	if v, ok := body["backfill_complete_at"]; !ok {
		t.Error("backfill_complete_at key must always be present")
	} else if v != nil {
		t.Errorf("want null backfill_complete_at, got %v", v)
	}
	if body["label"] != "Alpha" {
		t.Errorf("want label Alpha, got %v", body["label"])
	}
}

// TestV2InvocationFieldRenames checks the documented v1 -> v2 renames, and that
// the ambiguous v1 names are gone.
func TestV2InvocationFieldRenames(t *testing.T) {
	ms, a, _, _ := seedLiveStore(t)
	ms.BatchInsertInvocations(context.Background(), []store.Invocation{{
		TxHash:             "tx1",
		ContractID:         a,
		Network:            "testnet",
		Ledger:             10,
		LedgerClosedAt:     time.Now().UTC(),
		Status:             "SUCCESS",
		FunctionName:       "transfer",
		ResourceFeeCharged: 1234,
		CPUInsn:            99,
		MemByte:            42,
		LedgerReadByte:     7,
		LedgerWriteByte:    8,
	}})
	srv := newTestHandler(ms, true, true)

	code, body := getJSON(t, srv, "/api/v2/contracts/"+a+"/invocations")
	if code != http.StatusOK {
		t.Fatalf("want 200, got %d", code)
	}
	rows, _ := body["data"].([]any)
	if len(rows) != 1 {
		t.Fatalf("want 1 invocation, got %d", len(rows))
	}
	inv, _ := rows[0].(map[string]any)

	for _, want := range []string{
		"resource_fee_charged_stroops",
		"cpu_instructions",
		"memory_bytes",
		"ledger_read_bytes",
		"ledger_write_bytes",
	} {
		if _, ok := inv[want]; !ok {
			t.Errorf("missing renamed v2 field %q", want)
		}
	}
	for _, gone := range []string{"resource_fee_charged", "cpu_insn", "mem_byte", "ledger_read_byte", "ledger_write_byte"} {
		if _, ok := inv[gone]; ok {
			t.Errorf("v1-only field %q must not appear in a v2 response", gone)
		}
	}
	if inv["ledger_closed_at"] == nil {
		t.Error("ledger_closed_at must be present")
	}
	if _, err := time.Parse(time.RFC3339, inv["ledger_closed_at"].(string)); err != nil {
		t.Errorf("ledger_closed_at is not RFC3339: %v", err)
	}
}

// TestV2EmptyListIsArrayNotNull covers convention 1 for the empty case: clients
// can always iterate `data` without a null check.
func TestV2EmptyListIsArrayNotNull(t *testing.T) {
	ms, a, _, _ := seedLiveStore(t)
	srv := newTestHandler(ms, true, true)

	code, body := getJSON(t, srv, "/api/v2/contracts/"+a+"/events")
	if code != http.StatusOK {
		t.Fatalf("want 200, got %d", code)
	}
	data, ok := body["data"].([]any)
	if !ok {
		t.Fatalf("want data to be a JSON array, got %T (%v)", body["data"], body["data"])
	}
	if len(data) != 0 {
		t.Fatalf("want empty data, got %d items", len(data))
	}
}

// TestV2ErrorsMatchV1Envelope keeps one error shape across both namespaces.
func TestV2ErrorsMatchV1Envelope(t *testing.T) {
	ms, _, _, _ := seedLiveStore(t)
	srv := newTestHandler(ms, true, true)

	code, body := getJSON(t, srv, "/api/v2/contracts/"+v2Addr("Z"))
	if code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", code)
	}
	errObj, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("want error object, got %T", body["error"])
	}
	if errObj["code"] != "NOT_FOUND" {
		t.Errorf("want code NOT_FOUND, got %v", errObj["code"])
	}
	if _, ok := errObj["request_id"]; !ok {
		t.Error("error envelope must carry request_id")
	}
}

// TestV2CoversEveryV1Route walks the live chi route table and asserts that every
// v1 route has a v2 counterpart. This is the acceptance criterion "all v1
// endpoints have a v2 equivalent", enforced mechanically rather than by hand.
func TestV2CoversEveryV1Route(t *testing.T) {
	routes, ok := newTestHandler(store.NewMockStore(), true, true).(chi.Routes)
	if !ok {
		t.Fatal("router does not implement chi.Routes")
	}

	seen := map[string]bool{}
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		seen[method+" "+strings.TrimSuffix(route, "/")] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// v1 routes that were added upstream after the v2 namespace was frozen.
	// v2 is a curated, envelope-stable surface (see ARCHITECTURE §5.5 and
	// docs/api-v2.md), so these stay v1-only until they are given the v2
	// envelope. Keeping the list explicit means a *new* v1 route without a v2
	// twin still fails this test.
	v2NotPorted := map[string]bool{
		"GET /api/v1/health":                               true,
		"GET /api/v1/events":                               true,
		"GET /api/v1/invocations":                          true,
		"GET /api/v1/contracts/{id}/invocations/{tx_hash}": true,
		"GET /api/v1/search":                               true,
		"GET /api/v1/compare":                              true,
		"GET /api/v1/labels":                               true,
		"POST /api/v1/labels":                              true,
		"GET /api/v1/resolve":                              true,
		"GET /api/v1/alerts":                               true,
		"GET /api/v1/dlq":                                  true,
		"POST /api/v1/dlq/{id}/requeue":                    true,
		"POST /api/v1/indexer/parked/requeue":              true,
		"GET /api/v1/contracts/{id}/storage/diff":          true,
		"POST /api/v1/contracts/{id}/invocations/simulate": true,
		"GET /api/v1/contracts/{id}/summary":               true,
		// Invocation resource aggregates (#531) are a v1 endpoint; latency
		// percentiles are tracked separately and are not part of this route.
		"GET /api/v1/contracts/{id}/invocations/stats": true,
		"GET /api/v1/contracts/{id}/snapshot.json":     true,
		"GET /api/v1/stream/events":                    true,
		// WebSocket stream (issue #126): no v2 twin yet.
		"GET /api/v1/subscribe":              true,
		"GET /api/v1/watchdog/subscriptions": true,
		// Cross-contract call graph (our addition): no v2 twin yet.
		"GET /api/v1/invocations/{tx_hash}/trace": true,
		// Signing-secret reveal/rotate (our addition): no v2 twin yet.
		"GET /api/v1/watchdog/subscriptions/{id}/signing-secret": true,
		"POST /api/v1/watchdog/subscriptions/{id}/rotate":        true,
		"POST /api/v1/watchdog/subscriptions":                    true,
		"DELETE /api/v1/watchdog/subscriptions/{id}":             true,
		"GET /api/v1/watchdog/contracts/{id}/uptime":             true,
		"GET /api/v1/reports/{contract_id}":                      true,
		"GET /api/v1/reports/{contract_id}/history":              true,
		"GET /api/v1/reports/{contract_id}/badge.svg":            true,
		// CSV export (#160): a bulk download over the same data as the v1
		// event listing. v2 exposes the JSON listing; the flat file follows
		// when the export is ported.
		"GET /api/v1/contracts/{id}/events.csv": true,
		// SEP-48 interface spec (issue #134): an additive read over cached
		// Wasm metadata with no v2 counterpart.
		"GET /api/v1/contracts/{id}/spec": true,
		// Contract tags (issue #459): contributor-scoped writes with no v2 twin.
		"POST /api/v1/contracts/{id}/tags":         true,
		"DELETE /api/v1/contracts/{id}/tags/{tag}": true,
		// Contract notes (issue #164): the same contributor-scoped write surface
		// as tags above, plus the reads that go with it, and no v2 twin for the
		// same reason — the note document has no v2 envelope defined. Declared
		// here alongside tags so the two stay in step.
		"GET /api/v1/contracts/{id}/notes":             true,
		"POST /api/v1/contracts/{id}/notes":            true,
		"PATCH /api/v1/contracts/{id}/notes/{noteID}":  true,
		"DELETE /api/v1/contracts/{id}/notes/{noteID}": true,
		// Wasm binary download (#162): raw application/wasm bytes, not a JSON
		// document, so it has no meaning under the v2 envelope. The v2
		// contract surface keeps its JSON twins only.
		"GET /api/v1/contracts/{id}/wasm": true,
		// Bulk untrack/tag (#176): a v1 write surface with no v2 twin yet.
		"POST /api/v1/contracts/batch": true,
		// Contract source verification (issue #263): submitting source runs a
		// compiler and returns a verdict document, and the read endpoint serves
		// the cached verdict. Both stay v1-only until they are given the v2
		// envelope.
		"POST /api/v1/contracts/{id}/verify":      true,
		"GET /api/v1/contracts/{id}/verification": true,
		// User-defined alert rules: the rule language surface (authoring,
		// validation, preview, catalog). It stays v1-only until the v2
		// envelope is defined for rule documents.
		"GET /api/v1/rules":           true,
		"GET /api/v1/rules/metrics":   true,
		"GET /api/v1/rules/library":   true,
		"POST /api/v1/rules":          true,
		"POST /api/v1/rules/validate": true,
		"POST /api/v1/rules/preview":  true,
		"PATCH /api/v1/rules/{id}":    true,
		"DELETE /api/v1/rules/{id}":   true,
		// Contract groups (#405): a per-user portfolio surface that has not
		// been given the v2 envelope yet.
		"GET /api/v1/groups":                                true,
		"POST /api/v1/groups":                               true,
		"GET /api/v1/groups/{id}":                           true,
		"PATCH /api/v1/groups/{id}":                         true,
		"DELETE /api/v1/groups/{id}":                        true,
		"GET /api/v1/groups/{id}/stats":                     true,
		"POST /api/v1/groups/{id}/contracts":                true,
		"DELETE /api/v1/groups/{id}/contracts":              true,
		"DELETE /api/v1/groups/{id}/contracts/{contractId}": true,
		// Workspace sessions (issue #518): the session mint endpoint has no v2
		// envelope; v2 clients use the same bearer token returned by v1.
		"POST /api/v1/auth/session": true,
		// Watched accounts (issue #123): contract-discovery administration
		// with no v2 envelope yet.
		"POST /api/v1/watched-accounts":        true,
		"GET /api/v1/watched-accounts":         true,
		"DELETE /api/v1/watched-accounts/{id}": true,
		// Audit trail (issue #122): admin-only introspection of request logs,
		// not part of the public v2 data surface.
		"GET /api/v1/admin/audit": true,
		// Email digest subscriptions (issue #330): a self-service email surface
		// with no v2 envelope yet.
		"POST /api/v1/reports/subscriptions":        true,
		"GET /api/v1/reports/subscriptions":         true,
		"DELETE /api/v1/reports/subscriptions/{id}": true,
		"GET /api/v1/reports/unsubscribe":           true,
		// Alert lifecycle and maintenance windows (issues #789, #790):
		// v1-only operational surfaces until v2 envelope is specified.
		"DELETE /api/v1/maintenance-windows/{id}": true,
		"GET /api/v1/alerts/counts":               true,
		"GET /api/v1/maintenance-windows":         true,
		"GET /api/v1/maintenance-windows/{id}":    true,
		"POST /api/v1/alerts/{id}/ack":            true,
		"POST /api/v1/alerts/{id}/resolve":        true,
		"POST /api/v1/alerts/{id}/snooze":         true,
		"POST /api/v1/maintenance-windows":        true,
		"PUT /api/v1/maintenance-windows/{id}":    true,
		// Wasm hash changelog (issues #276, #767): the feed and badge are Atom
		// XML and SVG for feed readers and READMEs, not JSON documents, and the
		// JSON history has no v2 envelope defined yet.
		"GET /api/v1/contracts/{id}/changelog":       true,
		"GET /api/v1/contracts/{id}/changelog/feed":  true,
		"GET /api/v1/contracts/{id}/changelog/badge": true,
		// Escalation policies (issue #791): v1-only operational surface until
		// the v2 envelope is specified.
		"GET /api/v1/escalation-policies":         true,
		"GET /api/v1/escalation-policies/{id}":    true,
		"POST /api/v1/escalation-policies":        true,
		"PUT /api/v1/escalation-policies/{id}":    true,
		"DELETE /api/v1/escalation-policies/{id}": true,
		// TTL history (issue #804): v1-only operational surface until the v2
		// envelope is specified.
		"GET /api/v1/contracts/{id}/ttl-history": true,
		// Event value search (issue #798) and webhook delivery log (issue
		// #828): v1-only until a v2 envelope is specified.
		"GET /api/v1/events/search":                                              true,
		"GET /api/v1/watchdog/subscriptions/{id}/deliveries":                     true,
		"GET /api/v1/watchdog/subscriptions/{id}/deliveries/{deliveryID}":        true,
		"POST /api/v1/watchdog/subscriptions/{id}/deliveries/{deliveryID}/retry": true,
	}

	var missing []string
	v1Count := 0
	for key := range seen {
		if !strings.Contains(key, "/api/v1/") {
			continue
		}
		v1Count++
		if v2NotPorted[key] {
			continue
		}
		v2Key := strings.Replace(key, "/api/v1/", "/api/v2/", 1)
		if !seen[v2Key] {
			missing = append(missing, key)
		}
	}

	// Guard against the walk silently finding nothing, which would make this
	// test pass without checking anything. v1 currently exposes 33 routes.
	const minV1Routes = 25
	if v1Count < minV1Routes {
		t.Fatalf("route walk found only %d v1 routes (want at least %d); the walk is not exercising the router", v1Count, minV1Routes)
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		t.Errorf("v1 routes with no v2 equivalent:\n  %s", strings.Join(missing, "\n  "))
	}
	t.Logf("checked %d v1 routes for v2 coverage", v1Count)
}

// stubColdReader serves a fixed archived event set.
type stubColdReader struct {
	events []store.Event
	calls  int
}

func (s *stubColdReader) Events(_ context.Context, _ string, from, to uint32, limit int) ([]store.Event, error) {
	s.calls++
	var out []store.Event
	for _, e := range s.events {
		if from != 0 && e.Ledger < from {
			continue
		}
		if to != 0 && e.Ledger > to {
			continue
		}
		out = append(out, e)
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// TestV2EventsFallBackToColdStorage covers issue #146 through the v2 namespace:
// when Postgres has nothing for an old ledger range, the archived copy is
// served instead of an empty page.
func TestV2EventsFallBackToColdStorage(t *testing.T) {
	ms, a, _, _ := seedLiveStore(t)
	cold := &stubColdReader{events: []store.Event{{
		ID:             "archived-1",
		ContractID:     a,
		Network:        "testnet",
		Ledger:         100,
		LedgerClosedAt: time.Now().UTC().Add(-100 * 24 * time.Hour),
		TxHash:         "tx-old",
		Type:           "contract",
	}}}
	srv := router.New(&handler.Handler{
		Store:       ms,
		DB:          &store.MockPinger{Healthy: true},
		Redis:       &store.MockPinger{Healthy: true},
		RedisClient: &mockRedisClient{},
		Logger:      testLogger(),
		Cold:        cold,
	}, config.DefaultRequestMaxBodyBytes)

	code, body := getJSON(t, srv, "/api/v2/contracts/"+a+"/events?from=100&to=200")
	if code != http.StatusOK {
		t.Fatalf("want 200, got %d", code)
	}
	data, _ := body["data"].([]any)
	if len(data) != 1 {
		t.Fatalf("want the archived event, got %d rows", len(data))
	}
	if cold.calls != 1 {
		t.Errorf("want 1 cold lookup, got %d", cold.calls)
	}

	// Without a `from` bound there is no archive lookup; the hot store answer
	// (empty) stands.
	cold.calls = 0
	if _, body = getJSON(t, srv, "/api/v2/contracts/"+a+"/events"); len(body["data"].([]any)) != 0 {
		t.Error("want empty hot result without a from bound")
	}
	if cold.calls != 0 {
		t.Errorf("want no cold lookup without a from bound, got %d", cold.calls)
	}
}
