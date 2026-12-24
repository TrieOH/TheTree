package tokens

import (
	"context"
	"testing"
	"time"

	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"
)

// Appending is the claim a rotation makes on a refresh token: only the first
// one adds the entry.
func TestAppendReportsWhetherItAddedTheEntry(t *testing.T) {
	w := testseed.New(t)
	entry := sqlc.AppendBlacklistEntryParams{Type: models.BlacklistEntryTypeToken, Target: "jti-1", ExpiresAt: new(time.Now().Add(time.Hour))}

	for i, want := range []int64{1, 0} {
		added, err := w.DB.AppendBlacklistEntry(context.Background(), entry)
		if err != nil || added != want {
			t.Fatalf("append %d: added=%d err=%v, want %d and no error", i+1, added, err, want)
		}
	}
}

// Putting restarts an entry that is already there, even with a null project.
func TestPutRestartsAnExistingEntry(t *testing.T) {
	w := testseed.New(t)
	ctx := context.Background()
	put := func() *models.BlacklistEntry {
		t.Helper()
		err := w.DB.PutBlacklistEntry(ctx, sqlc.PutBlacklistEntryParams{
			Type: models.BlacklistEntryTypeActor, Target: "actor-1", ExpiresAt: new(time.Now().Add(time.Hour)),
		})
		if err != nil {
			t.Fatalf("put: %v", err)
		}
		entry, err := w.DB.GetBlacklistEntryByTargetAndType(ctx, sqlc.GetBlacklistEntryByTargetAndTypeParams{
			Target: "actor-1", Type: models.BlacklistEntryTypeActor,
		})
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		return entry
	}

	first := put()
	time.Sleep(20 * time.Millisecond)
	second := put()
	if !second.CreatedAt.After(first.CreatedAt) {
		t.Fatalf("want created_at moved forward, got %v then %v", first.CreatedAt, second.CreatedAt)
	}
}
