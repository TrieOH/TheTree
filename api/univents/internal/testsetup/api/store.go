package api

import (
	"net/http"
	"time"
	"uuid"

	"univents/models"
)

// Path is where something is, with the rest of the path after it, like
// Path("events", event.ID, "/members").
func Path(kind string, id uuid.UUID, rest string) string {
	return "/" + kind + "/" + id.String() + rest
}

// Event makes an event of somebody's, and publishes it.
func (f *API) Event(owner *Person) *models.Event {
	f.T.Helper()
	event := owner.Call(http.MethodPost, "/events", Object{"full_name": "Test Event", "slug": slug("event")}).Read[models.Event](http.StatusCreated)
	owner.Call(http.MethodPost, Path("events", event.ID, "/publish"), nil).Is(http.StatusNoContent)
	return &event
}

// Join gives somebody a role in an event.
func (f *API) Join(event *models.Event, owner, who *Person, role models.EventMemberRole) {
	f.T.Helper()
	owner.Call(http.MethodPost, Path("events", event.ID, "/members"), Object{"email": who.Email, "role": role}).Is(http.StatusCreated)
}

// Draft makes an edition nobody else sees yet. It takes a day, and ends in some
// time.
func (f *API) Draft(owner *Person, event *models.Event, ends time.Duration) *models.Edition {
	f.T.Helper()
	at := time.Now().Add(ends)
	return new(owner.Call(http.MethodPost, Path("events", event.ID, "/editions"), Object{
		"name": "Test Edition", "slug": slug("edition"), "starts_at": at.Add(-24 * time.Hour), "ends_at": at,
	}).Read[models.Edition](http.StatusCreated))
}

// Edition is one that is going on now, and published.
func (f *API) Edition(owner *Person, event *models.Event) *models.Edition {
	f.T.Helper()
	return f.EditionEnding(owner, event, 23*time.Hour)
}

// EditionEnding is a Draft, published.
func (f *API) EditionEnding(owner *Person, event *models.Event, ends time.Duration) *models.Edition {
	f.T.Helper()
	edition := f.Draft(owner, event, ends)
	owner.Call(http.MethodPost, Path("editions", edition.ID, "/publish"), nil).Is(http.StatusNoContent)
	edition.IsDraft = false
	return edition
}

// Ticket makes a type of ticket. A nil maximum is no limit.
func (f *API) Ticket(owner *Person, edition *models.Edition, cents int64, maximum *int) *models.TicketType {
	f.T.Helper()
	return new(owner.Call(http.MethodPost, Path("editions", edition.ID, "/ticket-types"), Object{
		"name": "Standard", "access_level": 0, "price_cents": cents, "max_quantity": maximum,
	}).Read[models.TicketType](http.StatusCreated))
}

// Product makes a product, and is its one variant. A nil stock is no limit.
func (f *API) Product(owner *Person, edition *models.Edition, cents int64, stock *int) *models.ProductVariant {
	f.T.Helper()
	product := owner.Call(http.MethodPost, Path("editions", edition.ID, "/products"), Object{
		"name": "T-Shirt", "vendor_code": slug("P"), "variant_vendor_code": slug("V"), "price": cents, "stock": stock,
	}).ID()
	variants := owner.Call(http.MethodGet, "/products/"+product+"/variants", nil).Read[struct{ Items []models.ProductVariant }](http.StatusOK).Items
	if len(variants) != 1 {
		f.T.Fatalf("a new product has %d variants", len(variants))
	}
	return &variants[0]
}

// Program makes a program of a kind, with one time to go to it, in an hour. A nil
// capacity is no limit.
func (f *API) Program(owner *Person, edition *models.Edition, kind models.ProgramKind, capacity *int) (*models.Program, *models.ProgramOccurrence) {
	f.T.Helper()
	program := owner.Call(http.MethodPost, Path("editions", edition.ID, "/programs"), Object{"kind": kind, "name": "Workshop"}).Read[models.Program](http.StatusCreated)
	at := time.Now().Add(time.Hour)
	return &program, new(owner.Call(http.MethodPost, Path("programs", program.ID, "/occurrences"), Object{
		"starts_at": at, "ends_at": at.Add(time.Hour), "max_capacity": capacity,
	}).Read[models.ProgramOccurrence](http.StatusCreated))
}

// Attendee is somebody new with a free ticket.
func (f *API) Attendee(edition *models.Edition, free *models.TicketType) *Person {
	f.T.Helper()
	who := f.Person()
	f.Buy(who, edition, ForTicket(free, who.Email))
	return who
}

// Store is an edition that sells ten tickets, at 10.00, and five shirts, at
// 50.00.
type Store struct {
	Owner   *Person
	Event   *models.Event
	Edition *models.Edition
	Ticket  *models.TicketType
	Shirt   *models.ProductVariant
}

func (f *API) Store() *Store {
	f.T.Helper()
	s := &Store{Owner: f.Person()}
	s.Event = f.Event(s.Owner)
	seller := f.Payssage.Seller()
	s.Owner.Call(http.MethodPost, Path("events", s.Event.ID, "/payments/complete"), Object{"seller_id": seller.ID, "public_key": seller.PublicKey}).Is(http.StatusOK)
	s.Edition = f.Edition(s.Owner, s.Event)
	s.Ticket, s.Shirt = f.Ticket(s.Owner, s.Edition, 1000, new(10)), f.Product(s.Owner, s.Edition, 5000, new(5))
	return s
}
