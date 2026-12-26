package profiles_test

import (
	"errors"
	"testing"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"
)

// People and organizations take their handles from the same names.
func TestAPersonAndAnOrganizationCantShareAHandle(t *testing.T) {
	w := testseed.New(t)
	person := w.Actor("person@trieoh.com")
	take := func(handle string) error {
		_, err := w.DB.UpsertActorProfile(t.Context(), sqlc.UpsertActorProfileParams{
			ActorID: &person.ID, Handle: &handle, Visibility: new(string(models.ProfileVisibilityPrivate)), Profile: []byte(`{}`), SchemaVersion: 1,
		})
		return err
	}
	w.Org(person, "acme")
	err := take("acme")
	if !errors.Is(err, errs.ErrHandleTaken) {
		t.Errorf("a person took an organization's handle: %v", err)
	}
	err = take("jane")
	if err != nil {
		t.Fatalf("take a free handle: %v", err)
	}
	_, err = w.DB.CreateOrganization(t.Context(), sqlc.CreateOrganizationParams{
		OwnerID: &person.ID, Name: "Jane", Slug: "jane", Visibility: models.ProfileVisibilityPrivate,
	})
	if !errors.Is(err, errs.ErrOrgSlugTaken) {
		t.Errorf("an organization took a person's handle: %v", err)
	}
}
