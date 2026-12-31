// Package testsetup is for tests only: a real database, the rows tests start
// from, and Mockio doubles of what Univents talks to outside of it. Nothing
// outside tests imports it.
package testsetup

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"lib/testing/pgtest"
	"univents/gen/db"
	"univents/gen/jobs"
	"univents/gen/problems"
	"univents/internal/features/badges"
	"univents/internal/rules/authz"
	"univents/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	kitjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/types"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// AppURL is where the Univents front is in tests.
const AppURL = "https://events.test"

// HmacSecret signs signature requests and certificates in tests.
const HmacSecret = "test-secret"

// World is one test's database, what is in it, and what the service did
// outside of it.
type World struct {
	tb       testing.TB
	Database *pgtest.Database // the one Pool is on
	Pool     *pgxpool.Pool
	DB       *db.DB
	Authz    *authz.Service
	Accounts identityx.Accounts // nobody has an account until Account gives them one
	Queue    *jobs.Queue
	Mail     Mailer // every email goes out, to Sent
	Changes  database.Publisher
	Badges   *badges.Operations

	people    *people
	queued    matchers.ArgumentCaptor[kitjobs.Job]
	sent      matchers.ArgumentCaptor[email.Message]
	published matchers.ArgumentCaptor[string]
}

// Notifier is the Postgres channel that says what changed.
type Notifier interface {
	Notify(ctx context.Context, channel, payload string) error
}

func normalized(address string) string { return string(types.Email(address).Normalize()) }

// New is a world on a migrated Postgres, only for the test. It skips the test in
// -short mode.
func New(tb testing.TB) *World {
	tb.Helper()
	database.UseConstraints(problems.Constraints())
	pg := Postgres(tb)
	return on(tb, pg, pg.Pool)
}

// Broken is a world whose every query fails with err.
func Broken(tb testing.TB, err error) *World {
	tb.Helper()
	return on(tb, nil, pgtest.Broken(tb, err))
}

// Hook is the same database in another world, but before is called with the
// SQL of each query about to run, and fails it with the error it gives.
func (w *World) Hook(before func(sql string) error) *World {
	w.tb.Helper()
	return on(w.tb, w.Database, w.Database.Hook(w.tb, before))
}

// Another is the same database in another world, which tells apart what the
// service did from then on.
func (w *World) Another() *World {
	w.tb.Helper()
	return on(w.tb, w.Database, w.Pool)
}

// IsQuery reports whether sql is the query of a name in db/queries.
func IsQuery(sql, name string) bool { return strings.HasPrefix(sql, "-- name: "+name+" ") }

func on(tb testing.TB, pg *pgtest.Database, pool *pgxpool.Pool) *World {
	tb.Helper()
	ctrl := mock.NewMockController(tb)
	queue := mock.Mock[kitjobs.DelayedEnqueuer](ctrl)
	notifier := mock.Mock[Notifier](ctrl)
	mail := mock.Mock[Mailer](ctrl)
	queries := db.NewDB(pool)
	w := &World{
		tb: tb, Database: pg, Pool: pool, DB: queries, Authz: authz.New(queries),
		Queue: jobs.NewQueue(queue), Mail: mail, Changes: database.Publisher{Channel: models.ChangesChannel, To: notifier},
		people: &people{byEmail: map[string]*idx.Actor{}, byID: map[uuid.UUID]*idx.Actor{}},
		queued: mock.Captor[kitjobs.Job](), sent: mock.Captor[email.Message](),
		published: mock.Captor[string](),
	}
	_ = mock.When(queue.Enqueue(mock.AnyContext(), w.queued.Capture())).ThenReturn(nil)
	_ = mock.When(queue.EnqueueAfter(mock.AnyContext(), w.queued.Capture(), mock.Any[time.Duration]())).ThenReturn(nil)
	_ = mock.When(notifier.Notify(mock.AnyContext(), mock.Equal(models.ChangesChannel), w.published.Capture())).ThenReturn(nil)
	_ = mock.When(mail.Send(mock.AnyContext(), w.sent.Capture())).ThenReturn(nil)
	_ = mock.When(mail.SendWithInlineImage(mock.AnyContext(), w.sent.Capture(), mock.Any[email.InlineImage]())).ThenReturn(nil)
	w.Accounts = w.people.finder(ctrl)
	w.Badges = badges.New(badges.Deps{DB: queries, Accounts: w.Accounts, Queue: w.Queue, Email: mail, Authz: w.Authz, AppURL: AppURL})
	return w
}

// Postgres is a migrated database, only for the test.
func Postgres(tb testing.TB) *pgtest.Database {
	tb.Helper()
	_, file, _, _ := runtime.Caller(0) //nolint:dogsled // only the file matters
	return pgtest.Start(tb).Migrated(tb, filepath.Join(filepath.Dir(file), "../../db/migrations"))
}

// ── Outside the database ─────────────────────────────────────────────────

// Queued are what the jobs of that name were queued with so far, in order.
func Queued[T any](w *World, name string) []T {
	w.tb.Helper()
	var out []T
	for _, job := range w.queued.Values() {
		if job.Kind() != name {
			continue
		}
		var arg T
		err := json.Unmarshal(must(kitjobs.Encode(context.Background(), job))(w.tb, "encode job").Args, &arg)
		if err != nil {
			w.tb.Fatalf("%s: %v", name, err)
		}
		out = append(out, arg)
	}
	return out
}

// Mailer sends every kind of email Univents has.
type Mailer interface {
	email.Sender
	badges.EmailSender
}

// Sent are the emails sent so far.
func (w *World) Sent() []email.Message { return slices.Clone(w.sent.Values()) }

// Published are the payloads sent to the WS hub and the SSE relay so far.
func (w *World) Published() []string { return slices.Clone(w.published.Values()) }

// people are the IdentityX accounts of a world.
type people struct {
	byEmail map[string]*idx.Actor
	byID    map[uuid.UUID]*idx.Actor
}

func (p *people) finder(ctrl *matchers.MockController) identityx.Accounts { //nolint:ireturn // a mock
	finder := mock.Mock[identityx.Accounts](ctrl)
	answer := func(actor *idx.Actor, ok bool) []any {
		if !ok {
			return []any{nil, identityx.ErrNoAccount}
		}
		return []any{actor, nil}
	}
	_ = mock.When(finder.GetByEmail(mock.AnyContext(), mock.Any[string]())).ThenAnswer(func(args []any) []any {
		actor, ok := p.byEmail[normalized(args[1].(string))]
		return answer(actor, ok)
	})
	_ = mock.When(finder.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenAnswer(func(args []any) []any {
		actor, ok := p.byID[args[1].(uuid.UUID)]
		return answer(actor, ok)
	})
	return finder
}

// Account gives email an IdentityX account with that address proven.
func (w *World) Account(email string, id uuid.UUID) {
	w.UnverifiedAccount(email, id)
	w.people.byID[id].VerifiedAt = new(time.Now())
}

// UnverifiedAccount gives email an account that never proved it owns it.
func (w *World) UnverifiedAccount(email string, id uuid.UUID) {
	actor := &idx.Actor{ID: id, Email: new(normalized(email))}
	w.people.byEmail[*actor.Email], w.people.byID[id] = actor, actor
}

// Person is a signed-in user.
func Person(id uuid.UUID) *idx.Identity { return &idx.Identity{Sub: idx.Subject{ID: id}} }

// As is a context signed in as a user.
func As(id uuid.UUID) context.Context { return idx.WithIdentity(context.Background(), Person(id)) }

// ── Rows ─────────────────────────────────────────────────────────────────

func slug(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), " ", "-") + "-" + uuid.New().String()[:8]
}

// Event creates an active event and its owner, who is a member of it. Each
// edit changes what is created.
func (w *World) Event(edits ...func(*db.CreateEventParams)) *models.Event {
	w.tb.Helper()
	in := db.CreateEventParams{OwnerID: uuid.New(), FullName: "Test Event", Slug: slug("event"), Status: models.EventStatusActive}
	for _, edit := range edits {
		edit(&in)
	}
	event := must(w.DB.CreateEvent(context.Background(), in))(w.tb, "create event")
	w.Member(event, event.OwnerID, models.EventMemberRoleOwner)
	return event
}

// Member gives a user a role in event.
func (w *World) Member(event *models.Event, userID uuid.UUID, role models.EventMemberRole) {
	w.tb.Helper()
	must(w.DB.AddEventMember(context.Background(), db.AddEventMemberParams{EventID: event.ID, UserID: userID, Role: role}))(w.tb, "add event member")
}

// Draft creates an edition of event nobody can see yet. It is going on now;
// each edit changes what is created.
func (w *World) Draft(event *models.Event, edits ...func(*db.CreateEditionParams)) *models.Edition {
	w.tb.Helper()
	in := db.CreateEditionParams{
		EventID: event.ID, EditionName: "Test Edition", Slug: slug("edition"), CreatedBy: event.OwnerID,
		StartsAt: time.Now().Add(-time.Hour), EndsAt: time.Now().Add(24 * time.Hour),
	}
	for _, edit := range edits {
		edit(&in)
	}
	return must(w.DB.CreateEdition(context.Background(), in))(w.tb, "create edition")
}

// Edition is Draft, published.
func (w *World) Edition(event *models.Event, edits ...func(*db.CreateEditionParams)) *models.Edition {
	w.tb.Helper()
	edition := w.Draft(event, edits...)
	w.ok(w.DB.PublishEdition(context.Background(), edition.ID), "publish edition")
	edition.IsDraft = false
	return edition
}

// Ending makes an edition end (and start, before that) at a time.
func Ending(at time.Time) func(*db.CreateEditionParams) {
	return func(in *db.CreateEditionParams) { in.StartsAt, in.EndsAt = at.Add(-24*time.Hour), at }
}

// Ticket creates a ticket type; a nil maximum is unlimited.
func (w *World) Ticket(edition *models.Edition, priceCents int64, maximum *int, edits ...func(*db.CreateTicketTypeParams)) *models.TicketType {
	w.tb.Helper()
	in := db.CreateTicketTypeParams{EditionID: edition.ID, Name: "Standard", Price: priceCents, MaxQuantity: maximum}
	for _, edit := range edits {
		edit(&in)
	}
	return must(w.DB.CreateTicketType(context.Background(), in))(w.tb, "create ticket type")
}

// Variant creates a product with one variant; a nil stock is unlimited.
func (w *World) Variant(edition *models.Edition, priceCents int64, stock *int) *models.ProductVariant {
	w.tb.Helper()
	product := must(w.DB.CreateProduct(context.Background(), db.CreateProductParams{EditionID: edition.ID, VendorCode: slug("p")}))(w.tb, "create product")
	return must(w.DB.CreateProductVariant(context.Background(), db.CreateProductVariantParams{
		EditionID: edition.ID, ProductID: product.ID, VendorCode: slug("v"), Name: "T-Shirt", Price: priceCents, Stock: stock,
	}))(w.tb, "create product variant")
}

// Program creates a program of a kind. Each edit changes what is created.
func (w *World) Program(edition *models.Edition, kind models.ProgramKind, edits ...func(*db.CreateProgramParams)) *models.Program {
	w.tb.Helper()
	in := db.CreateProgramParams{EditionID: edition.ID, Kind: kind, Name: "Workshop"}
	for _, edit := range edits {
		edit(&in)
	}
	return must(w.DB.CreateProgram(context.Background(), in))(w.tb, "create program")
}

// Occurrence creates an occurrence of program; a nil capacity is unlimited.
func (w *World) Occurrence(program *models.Program, capacity *int) *models.ProgramOccurrence {
	w.tb.Helper()
	return must(w.DB.CreateProgramOccurrence(context.Background(), db.CreateProgramOccurrenceParams{
		ProgramID: program.ID, EditionID: program.EditionID, MaxCapacity: capacity,
		StartsAt: time.Now().Add(2 * time.Hour), EndsAt: time.Now().Add(3 * time.Hour),
	}))(w.tb, "create program occurrence")
}

// Registration gives a ticket to a user, as they would have bought it.
func (w *World) Registration(ticket *models.TicketType, userID uuid.UUID, status models.RegistrationStatus) *models.Registration {
	w.tb.Helper()
	return w.registration(ticket, userID, userID, userID.String()+"@example.com", status)
}

// Gift gives a ticket to an address without an account.
func (w *World) Gift(ticket *models.TicketType, email string, status models.RegistrationStatus) *models.Registration {
	w.tb.Helper()
	return w.registration(ticket, uuid.New(), uuid.UUID{}, email, status)
}

func (w *World) registration(ticket *models.TicketType, purchaserID, attendeeID uuid.UUID, email string, status models.RegistrationStatus) *models.Registration {
	w.tb.Helper()
	made := must(w.DB.CreateRegistrations(context.Background(), db.CreateRegistrationsParams{
		EditionID: ticket.EditionID, PurchaserID: purchaserID, Status: status,
		TicketTypeIds: []uuid.UUID{ticket.ID}, AttendeeUserIds: []uuid.UUID{attendeeID},
		AttendeeEmails: []string{email}, AttendeeNames: []string{"Attendee"},
	}))(w.tb, "create registration")
	return &made[0]
}

// Store is an edition selling a ticket (ten at 10.00) and a product (five at
// 50.00), whose event can take payments.
type Store struct {
	Event   *models.Event
	Edition *models.Edition
	Ticket  *models.TicketType
	Variant *models.ProductVariant
}

func (w *World) Store() Store {
	w.tb.Helper()
	event := w.Event()
	event = must(w.DB.SetEventPaymentsConfig(context.Background(), db.SetEventPaymentsConfigParams{
		ID: event.ID, PayssageSellerID: new(uuid.New()), PayssagePublicKey: new("TEST-PUBLIC-KEY"),
	}))(w.tb, "configure payments")
	edition := w.Edition(event)
	return Store{Event: event, Edition: edition, Ticket: w.Ticket(edition, 1000, new(10)), Variant: w.Variant(edition, 5000, new(5))}
}

// Order is a purchase and the rows checkout makes for it.
type Order struct {
	Purchase     *models.Purchase
	Items        []models.PurchaseItem
	Registration *models.Registration
	Product      *models.ProductPurchase
}

// Order buys a ticket and one of the product, for a buyer with an account.
// Each edit changes the purchase.
func (w *World) Order(s Store, status models.PurchaseStatus, edits ...func(*db.CreatePurchaseParams)) Order {
	w.tb.Helper()
	purchase := w.Purchase(s.Edition, status, edits...)
	registration, product := models.RegistrationStatusCancelled, models.ProductPurchaseStatusCancelled
	switch status { //nolint:exhaustive // the rest cancelled what they bought
	case models.PurchaseStatusPending:
		registration, product = models.RegistrationStatusPending, models.ProductPurchaseStatusPending
	case models.PurchaseStatusApproved:
		registration, product = models.RegistrationStatusConfirmed, models.ProductPurchaseStatusConfirmed
	case models.PurchaseStatusExpired:
		registration, product = models.RegistrationStatusExpired, models.ProductPurchaseStatusExpired
	}
	reg := w.Registration(s.Ticket, purchase.PurchaserID, registration)
	products := must(w.DB.CreateProductPurchases(context.Background(), db.CreateProductPurchasesParams{
		EditionID: s.Edition.ID, PurchaserID: purchase.PurchaserID, RegistrationID: &reg.ID, Status: product,
		VariantIds: []uuid.UUID{s.Variant.ID}, Quantities: []int{1},
	}))(w.tb, "create product purchase")
	items := w.Items(purchase,
		models.PurchaseItem{ItemType: models.PurchaseItemTypeTicket, ItemID: s.Ticket.ID, Quantity: 1, UnitPriceCents: 1000, RegistrationID: &reg.ID},
		models.PurchaseItem{ItemType: models.PurchaseItemTypeProduct, ItemID: s.Variant.ID, Quantity: 1, UnitPriceCents: 5000, ProductPurchaseID: &products[0].ID})
	return Order{Purchase: purchase, Items: items, Registration: reg, Product: &products[0]}
}

// Purchase creates a purchase with a Payssage intent and nothing in it. Each
// edit changes what is created.
func (w *World) Purchase(edition *models.Edition, status models.PurchaseStatus, edits ...func(*db.CreatePurchaseParams)) *models.Purchase {
	w.tb.Helper()
	in := db.CreatePurchaseParams{
		EditionID: edition.ID, PurchaserID: uuid.New(), Status: status, TotalCents: 6000, Currency: "BRL", PaymentMethod: new("pix"),
		PayssageIntentID: new(uuid.New()), ExpiresAt: time.Now().Add(10 * time.Minute),
	}
	for _, edit := range edits {
		edit(&in)
	}
	return must(w.DB.CreatePurchase(context.Background(), in))(w.tb, "create purchase")
}

// By makes a user the buyer.
func By(userID uuid.UUID) func(*db.CreatePurchaseParams) {
	return func(in *db.CreatePurchaseParams) { in.PurchaserID = userID }
}

// WithoutIntent is a purchase nobody paid for.
func WithoutIntent(in *db.CreatePurchaseParams) { in.PayssageIntentID = nil }

// Items adds lines to a purchase.
func (w *World) Items(purchase *models.Purchase, items ...models.PurchaseItem) []models.PurchaseItem {
	w.tb.Helper()
	in := db.CreatePurchaseItemsParams{PurchaseID: purchase.ID}
	id := func(id *uuid.UUID) uuid.UUID {
		if id == nil {
			return uuid.UUID{}
		}
		return *id
	}
	for _, item := range items {
		in.ItemTypes = append(in.ItemTypes, string(item.ItemType))
		in.ItemIds = append(in.ItemIds, item.ItemID)
		in.Quantities = append(in.Quantities, item.Quantity)
		in.UnitPriceCents = append(in.UnitPriceCents, item.UnitPriceCents)
		in.RegistrationIds = append(in.RegistrationIds, id(item.RegistrationID))
		in.ProductPurchaseIds = append(in.ProductPurchaseIds, id(item.ProductPurchaseID))
	}
	return must(w.DB.CreatePurchaseItems(context.Background(), in))(w.tb, "create purchase items")
}

// StatusOf is the status a row of a table has now.
func (w *World) StatusOf(table string, id uuid.UUID) string {
	w.tb.Helper()
	return Read[string](w, "SELECT status FROM "+pgx.Identifier{table}.Sanitize()+" WHERE id = $1", id)
}

// Exec runs sql, for the states no query of the service makes.
func (w *World) Exec(sql string, args ...any) {
	w.tb.Helper()
	_, err := w.Pool.Exec(context.Background(), sql, args...)
	w.ok(err, sql)
}

// Read is the one value sql gives.
func Read[T any](w *World, sql string, args ...any) T { //nolint:ireturn // T is the caller's
	w.tb.Helper()
	rows, err := w.Pool.Query(context.Background(), sql, args...)
	w.ok(err, sql)
	return must(pgx.CollectExactlyOneRow(rows, pgx.RowTo[T]))(w.tb, sql)
}

func (w *World) ok(err error, doing string) {
	w.tb.Helper()
	if err != nil {
		w.tb.Fatalf("testsetup: %s: %v", doing, err)
	}
}

func must[T any](v T, err error) func(testing.TB, string) T {
	return func(tb testing.TB, doing string) T {
		tb.Helper()
		if err != nil {
			tb.Fatal(fmt.Errorf("testsetup: %s: %w", doing, err))
		}
		return v
	}
}
