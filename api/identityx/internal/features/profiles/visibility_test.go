package profiles

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/testseed"
	"IdentityX/models"
)

func TestUpsertPlatformProfileVisibility(t *testing.T) {
	upsert := func(w *world, visibility *models.ProfileVisibility) (*models.ActorProfile, error) {
		ctx := testseed.As(w.admin)
		return w.ops.UpsertPlatformProfile(ctx, testseed.Caller(ctx), models.UpsertProfileInput{
			ActorID: w.admin.ID, Visibility: visibility, Profile: json.RawMessage(`{"bio":"hi"}`),
		})
	}
	w := newWorld(t)

	// In order: each starts from what the one before stored.
	for _, step := range []struct {
		name string
		set  *models.ProfileVisibility
		want models.ProfileVisibility
	}{
		{"omitted on a new profile is private", nil, models.ProfileVisibilityPrivate},
		{"explicit is stored", new(models.ProfileVisibilityPublic), models.ProfileVisibilityPublic},
		{"omitted keeps what is there", nil, models.ProfileVisibilityPublic},
	} {
		got, err := upsert(w, step.set)
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if got.Visibility != step.want {
			t.Fatalf("%s: got %q, want %q", step.name, got.Visibility, step.want)
		}
	}

	_, err := upsert(w, new(models.ProfileVisibility("friends")))
	if !errors.Is(err, errs.ErrInvalidProfileVisibility) {
		t.Fatalf("want ErrInvalidProfileVisibility, got %v", err)
	}
}

func TestUpsertProjectProfileInvalidVisibilityRejected(t *testing.T) {
	w := newWorld(t)
	ctx := testseed.As(w.user)

	_, err := w.ops.UpsertProjectProfile(ctx, testseed.Caller(ctx), models.UpsertProfileInput{
		ActorID:    w.user.ID,
		Visibility: new(models.ProfileVisibility("secret")),
		Profile:    json.RawMessage(`{}`),
	}, w.project.ID)
	if !errors.Is(err, errs.ErrInvalidProfileVisibility) {
		t.Fatalf("want ErrInvalidProfileVisibility, got %v", err)
	}
}

func TestBatchGetPlatformProfilesDeduplicatesAndMigrates(t *testing.T) {
	w := newWorld(t)
	w.schemas(nil, schemaV1, schemaV2)
	w.profile(w.admin, fitsV2, 1, false)

	empty, err := w.ops.BatchGetPlatformProfiles(context.Background(), nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty batch want [], got %+v err=%v", empty, err)
	}

	got, err := w.ops.BatchGetPlatformProfiles(context.Background(), []uuid.UUID{w.admin.ID, w.admin.ID})
	if err != nil {
		t.Fatalf("BatchGetPlatformProfiles: %v", err)
	}
	if len(got) != 1 || got[0].SchemaVersion != 2 {
		t.Fatalf("expected migrated profile v2, got %+v", got)
	}
}
