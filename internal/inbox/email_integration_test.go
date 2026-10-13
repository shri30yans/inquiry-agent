//go:build integration

package inbox

import (
	"context"
	"errors"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

func newTestEmailSyncer(t *testing.T, f *dbtest.Fixture) *EmailSyncer {
	t.Helper()
	box, err := secrets.NewRegistry(make([]byte, 32))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	files, err := blobstore.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	syncer, err := NewEmailSyncer(f.DB, box, email.Deps{}, files)
	if err != nil {
		t.Fatalf("NewEmailSyncer: %v", err)
	}
	return syncer
}

func TestIntegrationEmailSyncAllowsOneSyncPerAccount(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	first, second := newTestEmailSyncer(t, f), newTestEmailSyncer(t, f)
	accountID := ids.New()

	unlock, err := first.lockAccount(ctx, accountID)
	if err != nil {
		t.Fatalf("first lock: %v", err)
	}
	if _, err := second.lockAccount(ctx, accountID); !errors.Is(err, ErrSyncInProgress) {
		t.Fatalf("concurrent lock err = %v, want ErrSyncInProgress", err)
	}
	otherUnlock, err := second.lockAccount(ctx, ids.New())
	if err != nil {
		t.Fatalf("lock for a different account: %v", err)
	}
	otherUnlock()

	unlock()
	again, err := second.lockAccount(ctx, accountID)
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	again()
}

func TestIntegrationEmailSyncRejectsInactiveAccount(t *testing.T) {
	f := dbtest.New(t)
	syncer := newTestEmailSyncer(t, f)
	if _, err := syncer.SyncAccount(context.Background(), ids.New(), ids.New()); !errors.Is(err, ErrAccountNotSyncable) {
		t.Fatalf("SyncAccount for an unknown account err = %v, want ErrAccountNotSyncable", err)
	}
}
