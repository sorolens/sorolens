package partition

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// MaintainPartitions pre-creates partitions for the current month and up to
// monthsAhead future months if they do not exist.
func MaintainPartitions(ctx context.Context, store Store, monthsAhead int) error {
	if monthsAhead < 1 {
		monthsAhead = 6
	}
	now := time.Now()
	firstOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	for i := 0; i <= monthsAhead; i++ {
		t := firstOfMonth.AddDate(0, i, 0)
		if err := store.CreateMonthlyPartitionIfNotExists(ctx, t.Year(), int(t.Month())); err != nil {
			return err
		}
	}
	return nil
}

// EnsureNextMonthPartition ensures future monthly partitions exist.
// This is called on each indexer cycle.
func EnsureNextMonthPartition(ctx context.Context, store Store) error {
	return MaintainPartitions(ctx, store, 6)
}

// EnsureForTimes creates the monthly partition for every month the given
// timestamps fall in. Historical rows can predate the partitions the regular
// pass maintains. Zero times are ignored. Months are deduplicated in UTC and
// provisioned in chronological order, so the store calls (and the month at
// which a failure stops) do not depend on the input order.
func EnsureForTimes(ctx context.Context, store Store, times []time.Time) error {
	seen := make(map[[2]int]struct{})
	months := make([][2]int, 0, len(times))
	for _, t := range times {
		if t.IsZero() {
			continue
		}
		utc := t.UTC()
		key := [2]int{utc.Year(), int(utc.Month())}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		months = append(months, key)
	}
	sort.Slice(months, func(i, j int) bool {
		if months[i][0] != months[j][0] {
			return months[i][0] < months[j][0]
		}
		return months[i][1] < months[j][1]
	})
	for _, m := range months {
		if err := store.CreateMonthlyPartitionIfNotExists(ctx, m[0], m[1]); err != nil {
			return fmt.Errorf("ensure partition %04d-%02d: %w", m[0], m[1], err)
		}
	}
	return nil
}

// Store is the subset of the data store the partition checker needs.
type Store interface {
	CreateMonthlyPartitionIfNotExists(ctx context.Context, year int, month int) error
	CreateNextMonthPartition(ctx context.Context) error
}
