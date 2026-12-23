package profiles

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

func TestUpsertPlatformProfileVisibilityValidationAndPassThrough(t *testing.T) {
	t.Run("omitted visibility passes empty string to preserve or default in SQL", func(t *testing.T) {
		ctrl := mock.NewMockController(t)
		actorID := uuid.New()
		profiles := mock.Mock[ports.ProfileRepo](ctrl)
		captor := mock.Captor[models.ActorProfile]()
		mock.When(profiles.Upsert(mock.AnyContext(), captor.Capture())).ThenReturn(&models.ActorProfile{
			ActorID: actorID, Visibility: models.ProfileVisibilityPrivate,
		}, nil)

		schemas := mock.Mock[ports.ProfileSchemaRepo](ctrl)
		mock.When(schemas.Get(mock.AnyContext(), mock.Equal(models.ProfileSchemaScopeActor), mock.Any[*uuid.UUID]())).
			ThenReturn(nil, database.ErrNotFound)

		_, err := testOps(profiles, schemas, mock.Mock[ports.ActorRepo](ctrl), mock.Mock[ports.ProjectRepo](ctrl)).
			UpsertPlatformProfile(testIdentityFor(actorID), models.UpsertProfileInput{
				ActorID: actorID,
				Profile: json.RawMessage(`{"bio":"hi"}`),
			})
		if err != nil {
			t.Fatalf("UpsertPlatformProfile: %v", err)
		}
		if captor.Values()[0].Visibility != "" {
			t.Fatalf("omitted visibility must pass empty string to repo, got %q", captor.Values()[0].Visibility)
		}
	})

	t.Run("explicit visibility passes through", func(t *testing.T) {
		ctrl := mock.NewMockController(t)
		actorID := uuid.New()
		profiles := mock.Mock[ports.ProfileRepo](ctrl)
		captor := mock.Captor[models.ActorProfile]()
		mock.When(profiles.Upsert(mock.AnyContext(), captor.Capture())).ThenReturn(&models.ActorProfile{
			ActorID: actorID, Visibility: models.ProfileVisibilityPublic,
		}, nil)

		schemas := mock.Mock[ports.ProfileSchemaRepo](ctrl)
		mock.When(schemas.Get(mock.AnyContext(), mock.Equal(models.ProfileSchemaScopeActor), mock.Any[*uuid.UUID]())).
			ThenReturn(nil, database.ErrNotFound)

		pub := new(models.ProfileVisibilityPublic)
		_, err := testOps(profiles, schemas, mock.Mock[ports.ActorRepo](ctrl), mock.Mock[ports.ProjectRepo](ctrl)).
			UpsertPlatformProfile(testIdentityFor(actorID), models.UpsertProfileInput{
				ActorID:    actorID,
				Visibility: pub,
				Profile:    json.RawMessage(`{"bio":"hi"}`),
			})
		if err != nil {
			t.Fatalf("UpsertPlatformProfile: %v", err)
		}
		if captor.Values()[0].Visibility != models.ProfileVisibilityPublic {
			t.Fatalf("want public, got %q", captor.Values()[0].Visibility)
		}
	})

	t.Run("invalid visibility rejected", func(t *testing.T) {
		ctrl := mock.NewMockController(t)
		actorID := uuid.New()
		bad := new(models.ProfileVisibility("friends"))
		_, err := testOps(
			mock.Mock[ports.ProfileRepo](ctrl),
			mock.Mock[ports.ProfileSchemaRepo](ctrl),
			mock.Mock[ports.ActorRepo](ctrl),
			mock.Mock[ports.ProjectRepo](ctrl),
		).UpsertPlatformProfile(testIdentityFor(actorID), models.UpsertProfileInput{
			ActorID:    actorID,
			Visibility: bad,
			Profile:    json.RawMessage(`{}`),
		})
		if !errors.Is(err, errs.ErrInvalidProfileVisibility) {
			t.Fatalf("want ErrInvalidProfileVisibility, got %v", err)
		}
	})
}

func TestUpsertProjectProfileInvalidVisibilityRejected(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actorID := uuid.New()
	projectID := uuid.New()
	actors := mock.Mock[ports.ActorRepo](ctrl)
	mockProjectActor(actors, actorID, projectID)

	bad := new(models.ProfileVisibility("secret"))
	_, err := testOps(
		mock.Mock[ports.ProfileRepo](ctrl),
		mock.Mock[ports.ProfileSchemaRepo](ctrl),
		actors,
		mock.Mock[ports.ProjectRepo](ctrl),
	).UpsertProjectProfile(testIdentityFor(actorID), models.UpsertProfileInput{
		ActorID:    actorID,
		Visibility: bad,
		Profile:    json.RawMessage(`{}`),
	}, projectID)
	if !errors.Is(err, errs.ErrInvalidProfileVisibility) {
		t.Fatalf("want ErrInvalidProfileVisibility, got %v", err)
	}
}

func TestBatchGetPlatformProfilesDeduplicatesAndMigrates(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actorID := uuid.New()

	profiles := mock.Mock[ports.ProfileRepo](ctrl)
	idsCaptor := mock.Captor[[]uuid.UUID]()
	mock.When(profiles.ListPlatformByActorIDs(mock.AnyContext(), idsCaptor.Capture(), mock.Any[models.ProfileCaller]())).
		ThenReturn([]models.ActorProfile{{
			ActorID:       actorID,
			Visibility:    models.ProfileVisibilityPublic,
			Profile:       json.RawMessage(`{"full_name":"Jane","display_name":"JD"}`),
			SchemaVersion: 1,
		}}, nil)
	mock.When(profiles.SetMigrationState(mock.AnyContext(), mock.Equal(actorID), mock.Equal(2), mock.Equal(false))).
		ThenReturn(&models.ActorProfile{
			ActorID:       actorID,
			Visibility:    models.ProfileVisibilityPublic,
			Profile:       json.RawMessage(`{"full_name":"Jane","display_name":"JD"}`),
			SchemaVersion: 2,
		}, nil)

	schemas := mock.Mock[ports.ProfileSchemaRepo](ctrl)
	mock.When(schemas.Get(mock.AnyContext(), mock.Equal(models.ProfileSchemaScopeActor), mock.Any[*uuid.UUID]())).
		ThenReturn(schemaOf(nil, 2), nil)

	ops := testOps(profiles, schemas, mock.Mock[ports.ActorRepo](ctrl), mock.Mock[ports.ProjectRepo](ctrl))

	empty, err := ops.BatchGetPlatformProfiles(context.Background(), nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty batch want [], got %+v err=%v", empty, err)
	}

	got, err := ops.BatchGetPlatformProfiles(context.Background(), []uuid.UUID{actorID, actorID})
	if err != nil {
		t.Fatalf("BatchGetPlatformProfiles: %v", err)
	}
	if len(idsCaptor.Values()[0]) != 1 {
		t.Fatalf("expected deduplicated IDs, got %v", idsCaptor.Values()[0])
	}
	if len(got) != 1 || got[0].SchemaVersion != 2 {
		t.Fatalf("expected migrated profile v2, got %+v", got)
	}
}
