package editions_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/testdb"

	"univents/internal/authz"
	"univents/internal/features/editions"
	"univents/internal/features/events"
	"univents/internal/openapi"
	"univents/internal/sqlc"
	"univents/internal/testrepos"
	"univents/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// wantFields checks a response body's fields, as JSON; an empty value is null.
func wantFields(t *testing.T, response any, want map[string]string) {
	t.Helper()
	raw, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	err = json.Unmarshal(raw, &body)
	if err != nil {
		t.Fatal(err)
	}
	for field, value := range want {
		got, _ := body[field].(string)
		if got != value {
			t.Errorf("%s = %q, want %q", field, got, value)
		}
	}
}

// A PATCH keeps the optional fields it leaves out and clears those sent as
// null, from the JSON body down to the row.
func TestPatch_KeepsWhatIsLeftOut(t *testing.T) {
	r := testrepos.New(sqlc.New(testdb.Postgres(t, "../../../db/migrations")))
	ownerID := uuid.New()
	ctx := idx.WithIdentity(context.Background(), &idx.Identity{Sub: idx.Subject{ID: ownerID}})
	az := authz.New(r.Events)

	event, err := r.Events.Create(ctx, &models.Event{OwnerID: ownerID, FullName: "Event", Slug: "event", Status: models.EventStatusActive})
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.Events.AddEventMember(ctx, event.ID, ownerID, models.EventMemberRoleOwner)
	if err != nil {
		t.Fatal(err)
	}
	edition, err := r.Editions.Create(ctx, &models.Edition{
		EventID: event.ID, Name: "Edition", Slug: "edition", CreatedBy: ownerID,
		StartsAt: time.Now(), EndsAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("event", func(t *testing.T) {
		h := events.NewHandlers(events.New(events.Deps{Events: r.Events, Authz: az}))
		patch := func(body string) openapi.PatchEventResponseObject {
			t.Helper()
			req := openapi.PatchEventRequestObject{EventId: event.ID, Body: new(openapi.PatchEventJSONRequestBody)}
			err := json.Unmarshal([]byte(body), req.Body)
			if err != nil {
				t.Fatal(err)
			}
			res, err := h.PatchEvent(ctx, req)
			if err != nil {
				t.Fatalf("patch %s: %v", body, err)
			}
			return res
		}

		all := map[string]string{
			"acronym": "EV", "description": "About", "logo_url": "https://x.test/l", "banner_url": "https://x.test/b", "contact_email": "a@x.test",
		}
		wantFields(t, patch(`{"full_name":"Event","slug":"event","acronym":"EV","description":"About",
			"logo_url":"https://x.test/l","banner_url":"https://x.test/b","contact_email":"a@x.test"}`), all)
		wantFields(t, patch(`{"full_name":"Renamed","slug":"event"}`), all)
		all["description"] = ""
		wantFields(t, patch(`{"full_name":"Renamed","slug":"event","description":null}`), all)
	})

	t.Run("edition", func(t *testing.T) {
		h := editions.NewHandlers(editions.New(editions.Deps{Events: r.Events, Editions: r.Editions, Authz: az}))
		patch := func(optional string) openapi.PatchEditionResponseObject {
			t.Helper()
			req := openapi.PatchEditionRequestObject{EditionId: edition.ID, Body: new(openapi.PatchEditionJSONRequestBody)}
			body := `{"name":"Edition","slug":"edition","starts_at":"2027-03-01T12:00:00Z","ends_at":"2027-03-02T12:00:00Z"` + optional + `}`
			err := json.Unmarshal([]byte(body), req.Body)
			if err != nil {
				t.Fatal(err)
			}
			res, err := h.PatchEdition(ctx, req)
			if err != nil {
				t.Fatalf("patch %s: %v", body, err)
			}
			return res
		}

		all := map[string]string{
			"tagline": "Go", "description": "About", "location_name": "Hall", "location_description": "Street 1",
			"logo_url": "https://x.test/l", "banner_url": "https://x.test/b", "contact_email": "a@x.test",
		}
		first := patch(`,"tagline":"Go","description":"About","location_name":"Hall","location_description":"Street 1",
			"logo_url":"https://x.test/l","banner_url":"https://x.test/b","contact_email":"a@x.test","registration_opens_at":"2027-01-01T12:00:00Z"`)
		wantFields(t, first, all)
		wantFields(t, patch(""), all)
		kept, err := r.Editions.GetByID(ctx, edition.ID)
		if err != nil {
			t.Fatal(err)
		}
		if opens := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC); kept.RegistrationOpensAt == nil || !kept.RegistrationOpensAt.Equal(opens) {
			t.Errorf("registration_opens_at = %v, want %s", kept.RegistrationOpensAt, opens)
		}

		all["tagline"], all["registration_opens_at"] = "", ""
		wantFields(t, patch(`,"tagline":null,"registration_opens_at":null`), all)
	})
}
