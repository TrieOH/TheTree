package app_test

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"testing"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/testdb"

	"univents/internal/authz"
	"univents/internal/features/editions"
	"univents/internal/features/events"
	"univents/internal/features/products"
	"univents/internal/features/programs"
	"univents/internal/features/ticket_types"
	"univents/internal/openapi"
	"univents/internal/sqlc"
	"univents/internal/testrepos"
	"univents/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// decode reads a request body the way the server does.
func decode[T any](t *testing.T, body string) *T {
	t.Helper()
	v := new(T)
	err := json.Unmarshal([]byte(body), v)
	if err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return v
}

// A PATCH keeps the optional fields it leaves out and clears those sent as
// null, from the JSON body down to the row and back.
func TestPatch_KeepsWhatIsLeftOut(t *testing.T) {
	r := testrepos.New(sqlc.New(testdb.Postgres(t, "../../db/migrations")))
	ownerID := uuid.New()
	ctx := idx.WithIdentity(context.Background(), &idx.Identity{Sub: idx.Subject{ID: ownerID}})
	az := authz.New(r.Events)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	event, err := r.Events.Create(ctx, &models.Event{OwnerID: ownerID, FullName: "Event", Slug: "event", Status: models.EventStatusActive})
	must(err)
	_, err = r.Events.AddEventMember(ctx, event.ID, ownerID, models.EventMemberRoleOwner)
	must(err)
	edition, err := r.Editions.Create(ctx, &models.Edition{
		EventID: event.ID, Name: "Edition", Slug: "edition", CreatedBy: ownerID, StartsAt: time.Now(), EndsAt: time.Now().Add(time.Hour),
	})
	must(err)
	ticket, err := r.TicketTypes.Create(ctx, &models.TicketType{EditionID: edition.ID, Name: "Ticket"})
	must(err)
	product, err := r.Products.CreateProduct(ctx, &models.Product{EditionID: edition.ID, VendorCode: "P1"})
	must(err)
	variant, err := r.Products.CreateVariant(ctx, &models.ProductVariant{EditionID: edition.ID, ProductID: product.ID, VendorCode: "V1", Name: "Variant"})
	must(err)
	program, err := r.Programs.Create(ctx, &models.Program{EditionID: edition.ID, Kind: models.ProgramKindActivity, Name: "Program"})
	must(err)

	eventsH := events.NewHandlers(events.New(events.Deps{Events: r.Events, Authz: az}))
	editionsH := editions.NewHandlers(editions.New(editions.Deps{Events: r.Events, Editions: r.Editions, Authz: az}))
	ticketsH := ticket_types.NewHandlers(ticket_types.New(ticket_types.Deps{Events: r.Events, Editions: r.Editions, TicketTypes: r.TicketTypes, Authz: az}))
	productsH := products.NewHandlers(products.New(products.Deps{Events: r.Events, Editions: r.Editions, Products: r.Products, Authz: az}))
	programsH := programs.NewHandlers(programs.New(programs.Deps{Programs: r.Programs, Occurrences: r.Occurrences, Editions: r.Editions, Authz: az}))

	for name, c := range map[string]struct {
		patch    func(body string) (any, error)
		required string // the fields every request carries
		optional string // all the optional fields
		cleared  string // some of them, cleared
	}{
		"event": {
			patch: func(body string) (any, error) {
				return eventsH.PatchEvent(ctx, openapi.PatchEventRequestObject{EventId: event.ID, Body: decode[openapi.PatchEventJSONRequestBody](t, body)})
			},
			required: `"full_name":"Event","slug":"event"`,
			optional: `"acronym":"EV","description":"About","logo_url":"https://x.test/l","banner_url":"https://x.test/b","contact_email":"a@x.test"`,
			cleared:  `"description":null,"logo_url":null`,
		},
		"edition": {
			patch: func(body string) (any, error) {
				return editionsH.PatchEdition(ctx, openapi.PatchEditionRequestObject{EditionId: edition.ID, Body: decode[openapi.PatchEditionJSONRequestBody](t, body)})
			},
			required: `"name":"Edition","slug":"edition","starts_at":"2027-03-01T12:00:00Z","ends_at":"2027-03-02T12:00:00Z"`,
			optional: `"tagline":"Go","description":"About","location_name":"Hall","location_description":"Street 1","logo_url":"https://x.test/l",
				"banner_url":"https://x.test/b","contact_email":"a@x.test"`,
			cleared: `"tagline":null,"banner_url":null`,
		},
		"ticket type": {
			patch: func(body string) (any, error) {
				return ticketsH.PatchTicketType(ctx, openapi.PatchTicketTypeRequestObject{TicketTypeId: ticket.ID, Body: decode[openapi.PatchTicketTypeJSONRequestBody](t, body)})
			},
			required: `"name":"Ticket","access_level":1,"price_cents":100`,
			optional: `"description":"About","max_quantity":50`,
			cleared:  `"max_quantity":null`,
		},
		"product variant": {
			patch: func(body string) (any, error) {
				return productsH.PatchProductVariant(ctx, openapi.PatchProductVariantRequestObject{VariantId: variant.ID, Body: decode[openapi.PatchProductVariantJSONRequestBody](t, body)})
			},
			required: `"vendor_code":"V1","name":"Variant","price":100`,
			optional: `"description":"About","stock":0,"gallery_urls":["https://x.test/1"]`,
			cleared:  `"stock":null,"gallery_urls":[]`,
		},
		// Its description isn't here: left out, it is cleared.
		"program": {
			patch: func(body string) (any, error) {
				return programsH.PatchProgram(ctx, openapi.PatchProgramRequestObject{ProgramId: program.ID, Body: decode[openapi.PatchProgramJSONRequestBody](t, body)})
			},
			required: `"kind":"activity","name":"Program"`,
			optional: `"min_access_level":2,"staff_only":true,"banner_url":"https://x.test/b"`,
			cleared:  `"min_access_level":null,"staff_only":false`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			// send patches with fields and checks the answer against want.
			send := func(fields string, want map[string]any) {
				t.Helper()
				body := "{" + c.required
				if fields != "" {
					body += "," + fields
				}
				res, err := c.patch(body + "}")
				if err != nil {
					t.Fatalf("patch %s: %v", body, err)
				}
				raw, err := json.Marshal(res)
				if err != nil {
					t.Fatal(err)
				}
				got := *decode[map[string]any](t, string(raw))
				for field, value := range want {
					if !reflect.DeepEqual(got[field], value) {
						t.Errorf("after %s}: %s = %v, want %v", body, field, got[field], value)
					}
				}
			}

			all := *decode[map[string]any](t, "{"+c.optional+"}")
			send(c.optional, all)
			send("", all)
			maps.Copy(all, *decode[map[string]any](t, "{"+c.cleared+"}"))
			send(c.cleared, all)
		})
	}

	t.Run("edition's registration opening", func(t *testing.T) {
		opens := new(time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
		for _, step := range []struct {
			field string
			want  *time.Time
		}{{`,"registration_opens_at":"2027-01-01T12:00:00Z"`, opens}, {``, opens}, {`,"registration_opens_at":null`, nil}} {
			body := `{"name":"Edition","slug":"edition","starts_at":"2027-03-01T12:00:00Z","ends_at":"2027-03-02T12:00:00Z"` + step.field + `}`
			_, err := editionsH.PatchEdition(ctx, openapi.PatchEditionRequestObject{EditionId: edition.ID, Body: decode[openapi.PatchEditionJSONRequestBody](t, body)})
			must(err)
			saved, err := r.Editions.GetByID(ctx, edition.ID)
			must(err)
			got := saved.RegistrationOpensAt
			if (got == nil) != (step.want == nil) || got != nil && !got.Equal(*step.want) {
				t.Errorf("after %s: %v, want %v", body, got, step.want)
			}
		}
	})
}
