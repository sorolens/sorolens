package coordinator

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// readOnlyStore fails the test on any write, so a preview that touches the
// store cannot pass unnoticed.
type readOnlyStore struct {
	Store
	t *testing.T
}

func (s readOnlyStore) fail(op string) error {
	s.t.Helper()
	s.t.Fatalf("PlanRebalance called %s; a preview must not write", op)
	return nil
}

func (s readOnlyStore) EnsureShard(context.Context, int) error { return s.fail("EnsureShard") }
func (s readOnlyStore) AssignShard(context.Context, int, string, time.Time) error {
	return s.fail("AssignShard")
}
func (s readOnlyStore) UnassignShard(context.Context, int) error { return s.fail("UnassignShard") }
func (s readOnlyStore) Heartbeat(context.Context, string, time.Time) error {
	return s.fail("Heartbeat")
}
func (s readOnlyStore) DeleteWorker(context.Context, string) error { return s.fail("DeleteWorker") }
func (s readOnlyStore) TryAdvisoryLock(context.Context, int64) (bool, error) {
	return false, s.fail("TryAdvisoryLock")
}
func (s readOnlyStore) ReleaseAdvisoryLock(context.Context, int64) error {
	return s.fail("ReleaseAdvisoryLock")
}

// cascadingStore behaves like pgstore: deleting a worker also clears the
// owner of its shards (indexer_shards.worker_id is ON DELETE SET NULL).
type cascadingStore struct{ *MemStore }

func (s cascadingStore) DeleteWorker(ctx context.Context, workerID string) error {
	owned, err := s.ShardsForWorker(ctx, workerID)
	if err != nil {
		return err
	}
	for _, id := range owned {
		if err := s.UnassignShard(ctx, id); err != nil {
			return err
		}
	}
	return s.MemStore.DeleteWorker(ctx, workerID)
}

type storeState struct {
	Shards  []Shard
	Workers []Worker
}

func stateOf(t *testing.T, s Store) storeState {
	t.Helper()
	ctx := context.Background()
	shards, err := s.ListShards(ctx)
	if err != nil {
		t.Fatalf("ListShards: %v", err)
	}
	workers, err := s.ListWorkers(ctx)
	if err != nil {
		t.Fatalf("ListWorkers: %v", err)
	}
	return storeState{Shards: shards, Workers: workers}
}

// departedFixture builds eight shards spread over workers a, b and c, then
// lets c go stale and leaves shard 7 pointing at "worker-gone", a worker that
// is no longer registered at all.
func departedFixture(t *testing.T, store *MemStore, wrap func(*MemStore) Store) (*Coordinator, *time.Time) {
	t.Helper()
	ctx := context.Background()
	now, clock := fixedClock(t, time.Unix(1_700_000_000, 0))
	c := New(wrap(store), nil, Config{ShardCount: 8, StaleAfter: 30 * time.Second, now: clock})
	if err := c.EnsureShards(ctx); err != nil {
		t.Fatalf("EnsureShards: %v", err)
	}
	for _, id := range []string{"worker-a", "worker-b", "worker-c"} {
		if err := store.Heartbeat(ctx, id, *now); err != nil {
			t.Fatalf("Heartbeat(%s): %v", id, err)
		}
	}
	if _, err := c.Rebalance(ctx); err != nil {
		t.Fatalf("initial Rebalance: %v", err)
	}
	if err := store.AssignShard(ctx, 7, "worker-gone", *now); err != nil {
		t.Fatalf("AssignShard: %v", err)
	}

	*now = now.Add(31 * time.Second)
	for _, id := range []string{"worker-a", "worker-b"} {
		if err := store.Heartbeat(ctx, id, *now); err != nil {
			t.Fatalf("Heartbeat(%s): %v", id, err)
		}
	}
	return c, now
}

func TestPlanRebalancePreviewsDepartedWorkerMovesWithoutWriting(t *testing.T) {
	ctx := context.Background()
	store := NewMemStore(contracts(40)...)
	_, now := departedFixture(t, store, func(m *MemStore) Store { return m })
	before := stateOf(t, store)

	preview := New(readOnlyStore{Store: store, t: t}, nil, Config{
		ShardCount: 8,
		StaleAfter: 30 * time.Second,
		now:        func() time.Time { return *now },
	})
	plan, err := preview.PlanRebalance(ctx)
	if err != nil {
		t.Fatalf("PlanRebalance: %v", err)
	}

	if after := stateOf(t, store); !reflect.DeepEqual(before, after) {
		t.Fatalf("preview changed the store:\nbefore %+v\nafter  %+v", before, after)
	}

	want := RebalancePlan{
		LiveWorkers:  []string{"worker-a", "worker-b"},
		StaleWorkers: []string{"worker-c"},
		// The first rebalance dealt shards 0..7 round-robin to a, b, c; shard
		// 7 was then handed to an unregistered worker. Orphans are dealt to
		// a, b in shard order: 2->a, 5->b, 7->a.
		Moves: []ShardMove{
			{ShardID: 2, OldOwner: "worker-c", NewOwner: "worker-a", Reason: ReasonOwnerStale},
			{ShardID: 5, OldOwner: "worker-c", NewOwner: "worker-b", Reason: ReasonOwnerStale},
			{ShardID: 7, OldOwner: "worker-gone", NewOwner: "worker-a", Reason: ReasonOwnerDeparted},
		},
	}
	if !reflect.DeepEqual(plan, want) {
		t.Fatalf("plan = %+v\nwant   %+v", plan, want)
	}
}

func TestRebalanceAppliesExactlyThePreviewedMoves(t *testing.T) {
	for name, wrap := range map[string]func(*MemStore) Store{
		"memstore":                   func(m *MemStore) Store { return m },
		"store that cascades delete": func(m *MemStore) Store { return cascadingStore{m} },
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			store := NewMemStore(contracts(40)...)
			c, _ := departedFixture(t, store, wrap)

			plan, err := c.PlanRebalance(ctx)
			if err != nil {
				t.Fatalf("PlanRebalance: %v", err)
			}
			before := stateOf(t, store)

			moved, err := c.Rebalance(ctx)
			if err != nil {
				t.Fatalf("Rebalance: %v", err)
			}
			if moved != len(plan.Moves) {
				t.Fatalf("Rebalance moved %d shards, preview listed %d", moved, len(plan.Moves))
			}

			// Each shard now has the previewed owner; every other shard kept its owner.
			wantOwner := make(map[int]string, len(before.Shards))
			for _, sh := range before.Shards {
				wantOwner[sh.ShardID] = sh.WorkerID
			}
			for _, m := range plan.Moves {
				wantOwner[m.ShardID] = m.NewOwner
			}
			for _, sh := range stateOf(t, store).Shards {
				if sh.WorkerID != wantOwner[sh.ShardID] {
					t.Errorf("shard %d owned by %q after Rebalance, preview said %q",
						sh.ShardID, sh.WorkerID, wantOwner[sh.ShardID])
				}
			}
			for _, w := range stateOf(t, store).Workers {
				for _, gone := range plan.StaleWorkers {
					if w.WorkerID == gone {
						t.Errorf("stale worker %s was not forgotten", gone)
					}
				}
			}

			// Applying the plan leaves nothing further to move.
			if again, _ := c.PlanRebalance(ctx); len(again.Moves) != 0 {
				t.Fatalf("plan after Rebalance still has moves: %+v", again.Moves)
			}
		})
	}
}

func TestPlanRebalanceReasons(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	fresh := now.Add(-5 * time.Second)
	old := now.Add(-time.Minute)

	cases := []struct {
		name    string
		workers []Worker
		shards  []Shard
		want    []ShardMove
	}{
		{
			name:    "unowned shards go to live workers in id order",
			workers: []Worker{{WorkerID: "b", HeartbeatAt: fresh}, {WorkerID: "a", HeartbeatAt: fresh}},
			shards:  []Shard{{ShardID: 1}, {ShardID: 0}},
			want: []ShardMove{
				{ShardID: 0, NewOwner: "a", Reason: ReasonUnowned},
				{ShardID: 1, NewOwner: "b", Reason: ReasonUnowned},
			},
		},
		{
			name:    "a live owner keeps its shard",
			workers: []Worker{{WorkerID: "a", HeartbeatAt: fresh}},
			shards:  []Shard{{ShardID: 0, WorkerID: "a"}},
			want:    nil,
		},
		{
			name:    "no live workers returns owned shards to the pool",
			workers: []Worker{{WorkerID: "a", HeartbeatAt: old}},
			shards:  []Shard{{ShardID: 0, WorkerID: "a"}, {ShardID: 1}, {ShardID: 2, WorkerID: "gone"}},
			want: []ShardMove{
				{ShardID: 0, OldOwner: "a", Reason: ReasonOwnerStale},
				{ShardID: 2, OldOwner: "gone", Reason: ReasonOwnerDeparted},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := planRebalance(now, 30*time.Second, tc.workers, tc.shards).Moves
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("moves = %+v\nwant    %+v", got, tc.want)
			}
		})
	}
}
