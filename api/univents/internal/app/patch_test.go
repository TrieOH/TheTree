package app_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"testing"
	"time"

	"univents/internal/testsetup/api"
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

// instant is a JSON value, or the moment it names: the API answers a time in
// the server's zone.
func instant(v any) any {
	if s, ok := v.(string); ok {
		at, err := time.Parse(time.RFC3339, s)
		if err == nil {
			return at.UTC()
		}
	}
	return v
}

// A PATCH keeps the fields it leaves out and clears those sent as
// null, from the JSON body down to the row and back.
func TestPatch_KeepsWhatIsLeftOut(t *testing.T) {
	f := api.New(t)
	ana := f.Person()
	event := f.Event(ana)
	edition := f.Edition(ana, event)
	ticket, variant := f.Ticket(ana, edition, 0, nil), f.Product(ana, edition, 0, nil)
	program, occurrence := f.Program(ana, edition, models.ProgramKindActivity, nil)

	for name, c := range map[string]struct {
		path     string
		required string // the fields that always have a value
		optional string // all the optional fields
		cleared  string // some of them, cleared
	}{
		"event": {
			path:     api.Path("events", event.ID, ""),
			required: `"full_name":"Event","slug":"event"`,
			optional: `"acronym":"EV","description":"About","logo_url":"https://x.test/l","banner_url":"https://x.test/b","contact_email":"a@x.test"`,
			cleared:  `"description":null,"logo_url":null`,
		},
		"edition": {
			path:     api.Path("editions", edition.ID, ""),
			required: `"name":"Edition","slug":"edition","starts_at":"2027-03-01T12:00:00Z","ends_at":"2027-03-02T12:00:00Z"`,
			optional: `"tagline":"Go","description":"About","location_name":"Hall","location_description":"Street 1","logo_url":"https://x.test/l",
				"banner_url":"https://x.test/b","contact_email":"a@x.test"`,
			cleared: `"tagline":null,"banner_url":null`,
		},
		"ticket type": {
			path:     api.Path("ticket-types", ticket.ID, ""),
			required: `"name":"Ticket","access_level":1,"price_cents":100`,
			optional: `"description":"About","max_quantity":50`,
			cleared:  `"max_quantity":null`,
		},
		"product variant": {
			path:     api.Path("variants", variant.ID, ""),
			required: `"vendor_code":"V1","name":"Variant","price":100`,
			optional: `"description":"About","stock":0,"gallery_urls":["https://x.test/1"]`,
			cleared:  `"stock":null,"gallery_urls":[]`,
		},
		"product": {
			path:     api.Path("products", variant.ProductID, ""),
			required: `"vendor_code":"P1"`,
			optional: `"requires_registration":true`,
			cleared:  `"requires_registration":false`,
		},
		"occurrence": {
			path:     api.Path("occurrences", occurrence.ID, ""),
			required: `"starts_at":"2027-03-01T13:00:00Z","ends_at":"2027-03-01T14:00:00Z"`,
			optional: `"max_capacity":30`,
			cleared:  `"max_capacity":null`,
		},
		"program": {
			path:     api.Path("programs", program.ID, ""),
			required: `"kind":"activity","name":"Program"`,
			optional: `"description":"About","min_access_level":2,"staff_only":true,"banner_url":"https://x.test/b"`,
			cleared:  `"description":null,"min_access_level":null,"staff_only":false`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			// sendOnly patches with body and checks the answer against want.
			sendOnly := func(body string, want map[string]any) {
				t.Helper()
				got := ana.Call(http.MethodPatch, c.path, body).Read[map[string]any](http.StatusOK)
				for field, value := range want {
					if !reflect.DeepEqual(instant(got[field]), instant(value)) {
						t.Errorf("after %s: %s = %v, want %v", body, field, got[field], value)
					}
				}
			}

			send := func(fields string, want map[string]any) {
				t.Helper()
				body := "{" + c.required
				if fields != "" {
					body += "," + fields
				}
				sendOnly(body+"}", want)
			}

			all := *decode[map[string]any](t, "{"+c.optional+"}")
			send(c.optional, all)
			send("", all)
			maps.Copy(all, *decode[map[string]any](t, "{"+c.cleared+"}"))
			send(c.cleared, all)

			// Each field on its own changes, and leaves every other as it is.
			maps.Copy(all, *decode[map[string]any](t, "{"+c.required+"}"))
			for field, value := range *decode[map[string]any](t, "{"+c.required+","+c.optional+"}") {
				one, err := json.Marshal(map[string]any{field: value})
				if err != nil {
					t.Fatal(err)
				}
				all[field] = value
				sendOnly(string(one), all)
			}
			sendOnly("{}", all)
		})
	}

	t.Run("edition's registration opening", func(t *testing.T) {
		opens := new(time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
		for _, step := range []struct {
			field string
			want  *time.Time
		}{{`,"registration_opens_at":"2027-01-01T12:00:00Z"`, opens}, {``, opens}, {`,"registration_opens_at":null`, nil}} {
			body := `{"name":"Edition","slug":"edition","starts_at":"2027-03-01T12:00:00Z","ends_at":"2027-03-02T12:00:00Z"` + step.field + `}`
			got := ana.Call(http.MethodPatch, api.Path("editions", edition.ID, ""), body).Read[models.Edition](http.StatusOK).RegistrationOpensAt
			if (got == nil) != (step.want == nil) || got != nil && !got.Equal(*step.want) {
				t.Errorf("after %s: %v, want %v", body, got, step.want)
			}
		}
	})
}
