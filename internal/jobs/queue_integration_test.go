//go:build integration

package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationQueueIdempotencyLeasesAndDeadLetters(t *testing.T) {
	f := dbtest.New(t)
	now := time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC)
	clk := clock.NewFake(now)
	queue, err := New(f.Pool, f.DB, clk)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	suffix := ids.New()
	input := Input{Type: "email.sync", Payload: json.RawMessage(`{"account":"one"}`), IdempotencyKey: "sync:account:one:" + suffix, MaxAttempts: 3}
	job, err := queue.Enqueue(ctx, input)
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	t.Cleanup(func() {
		_, _ = f.Pool.Exec(context.Background(), `DELETE FROM background_jobs WHERE id=$1::uuid`, job.ID)
	})
	duplicate, err := queue.Enqueue(ctx, input)
	if err != nil || duplicate.ID != job.ID {
		t.Fatalf("duplicate=%+v err=%v", duplicate, err)
	}
	conflict := input
	conflict.Payload = json.RawMessage(`{"account":"two"}`)
	if _, err := queue.Enqueue(ctx, conflict); !errors.Is(err, ErrIdempotencyReuse) {
		t.Fatalf("conflicting enqueue error=%v", err)
	}
	rolledBackKey := "rollback:" + suffix
	rollbackCause := errors.New("rollback test")
	err = f.DB.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if _, err := queue.EnqueueWith(ctx, tx, Input{Type: "transactional", IdempotencyKey: rolledBackKey}); err != nil {
			return err
		}
		return rollbackCause
	})
	if !errors.Is(err, rollbackCause) {
		t.Fatalf("transactional enqueue rollback error=%v", err)
	}
	var exists bool
	if err := f.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM background_jobs WHERE idempotency_key=$1)`, rolledBackKey).Scan(&exists); err != nil || exists {
		t.Fatalf("rolled back job exists=%v err=%v", exists, err)
	}

	claimed, err := queue.Claim(ctx, "worker-a", 10, 10*time.Second)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("first claim=%+v err=%v", claimed, err)
	}
	if _, err := queue.Claim(ctx, "worker-b", 10, 10*time.Second); err != nil {
		t.Fatal(err)
	} else if again, _ := queue.Claim(ctx, "worker-b", 10, 10*time.Second); len(again) != 0 {
		t.Fatalf("live lease claimed twice: %+v", again)
	}
	clk.Advance(11 * time.Second)
	reclaimed, err := queue.Claim(ctx, "worker-b", 10, 10*time.Second)
	if err != nil || len(reclaimed) != 1 {
		t.Fatalf("expired lease reclaim=%+v err=%v", reclaimed, err)
	}
	if reclaimed[0].LeaseToken == claimed[0].LeaseToken || reclaimed[0].Attempts != 2 {
		t.Fatalf("reclaim did not fence old lease: old=%+v new=%+v", claimed[0], reclaimed[0])
	}
	if err := queue.Complete(ctx, claimed[0].ID, claimed[0].LeaseToken); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("stale completion error=%v", err)
	}
	if err := queue.Extend(ctx, reclaimed[0], 20*time.Second); err != nil {
		t.Fatalf("extend lease: %v", err)
	}
	if err := queue.Complete(ctx, reclaimed[0].ID, reclaimed[0].LeaseToken); err != nil {
		t.Fatalf("complete: %v", err)
	}
	completed, err := queue.Get(ctx, job.ID)
	if err != nil || completed.Status != "completed" {
		t.Fatalf("completed job=%+v err=%v", completed, err)
	}

	retrying, err := queue.Enqueue(ctx, Input{Type: "failing", Payload: json.RawMessage(`{}`), IdempotencyKey: "failing:one:" + suffix, MaxAttempts: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = f.Pool.Exec(context.Background(), `DELETE FROM background_jobs WHERE id=$1::uuid`, retrying.ID)
	})
	first, err := queue.Claim(ctx, "worker-a", 1, 10*time.Second)
	if err != nil || len(first) != 1 || first[0].ID != retrying.ID {
		t.Fatalf("first failure claim=%+v err=%v", first, err)
	}
	if err := queue.Fail(ctx, first[0], errors.New("temporary provider failure")); err != nil {
		t.Fatal(err)
	}
	queued, err := queue.Get(ctx, retrying.ID)
	if err != nil || queued.Status != "retry" || !queued.AvailableAt.Equal(now.Add(12*time.Second)) {
		t.Fatalf("retry state=%+v err=%v", queued, err)
	}
	clk.Advance(time.Second)
	second, err := queue.Claim(ctx, "worker-a", 1, 10*time.Second)
	if err != nil || len(second) != 1 {
		t.Fatalf("second failure claim=%+v err=%v", second, err)
	}
	if err := queue.Fail(ctx, second[0], errors.New("second failure")); err != nil {
		t.Fatal(err)
	}
	dead, err := queue.Dead(ctx, 10)
	if err != nil || len(dead) != 1 || dead[0].ID != retrying.ID || dead[0].Attempts != 2 {
		t.Fatalf("dead letters=%+v err=%v", dead, err)
	}
	if _, err := f.Pool.Exec(ctx, `DELETE FROM background_jobs WHERE id=$1::uuid`, job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Pool.Exec(ctx, `DELETE FROM background_jobs WHERE id=$1::uuid`, retrying.ID); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 12; i++ {
		queued, err := queue.Enqueue(ctx, Input{Type: "parallel", IdempotencyKey: fmt.Sprintf("parallel:%s:%02d", suffix, i)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = f.Pool.Exec(context.Background(), `DELETE FROM background_jobs WHERE id=$1::uuid`, queued.ID)
		})
	}
	var wg sync.WaitGroup
	var lock sync.Mutex
	all := []Job{}
	for _, worker := range []string{"worker-c", "worker-d"} {
		wg.Add(1)
		go func(worker string) {
			defer wg.Done()
			jobs, err := queue.Claim(ctx, worker, 6, time.Minute)
			if err != nil {
				t.Errorf("parallel claim for %s: %v", worker, err)
				return
			}
			lock.Lock()
			all = append(all, jobs...)
			lock.Unlock()
		}(worker)
	}
	wg.Wait()
	seen := map[string]bool{}
	for _, claimed := range all {
		if seen[claimed.ID] {
			t.Fatalf("job claimed by two workers: %s", claimed.ID)
		}
		seen[claimed.ID] = true
	}
	if len(seen) != 12 {
		t.Fatalf("parallel workers claimed %d of 12 jobs", len(seen))
	}
}
