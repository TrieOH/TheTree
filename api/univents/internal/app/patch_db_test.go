package app_test

import (
	"encoding/json"
	"maps"
	"reflect"
	"testing"
	"time"

	"univents/internal/features/editions"
	"univents/internal/features/events"
	"univents/internal/features/products"
	"univents/internal/features/programs"
	"univents/internal/features/ticket_types"
	"univents/internal/openapi"
	"univents/internal/testseed"
	"univents/models"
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
	w := testseed.New(t)
	event := w.Event()
	edition := w.Edition(event)
	ticket := w.Ticket(edition, 0, nil)
	variant := w.Variant(edition, 0, nil)
	program := w.Program(edition, models.ProgramKindActivity)
	ctx := testseed.As(event.OwnerID)

	eventsH := events.NewHandlers(events.New(events.Deps{DB: w.DB, Authz: w.Authz}))
	editionsH := editions.NewHandlers(editions.New(editions.Deps{DB: w.DB, Authz: w.Authz}))
	ticketsH := ticket_types.NewHandlers(ticket_types.New(ticket_types.Deps{DB: w.DB, Authz: w.Authz}))
	productsH := products.NewHandlers(products.New(products.Deps{DB: w.DB, Authz: w.Authz}))
	programsH := programs.NewHandlers(programs.New(programs.Deps{DB: w.DB, Authz: w.Authz}))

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
			if err != nil {
				t.Fatal(err)
			}
			saved, err := w.DB.GetEditionByID(ctx, edition.ID)
			if err != nil {
				t.Fatal(err)
			}
			got := saved.RegistrationOpensAt
			if (got == nil) != (step.want == nil) || got != nil && !got.Equal(*step.want) {
				t.Errorf("after %s: %v, want %v", body, got, step.want)
			}
		}
	})
}
