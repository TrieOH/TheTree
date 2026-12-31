package checkouts_test

import (
	"net/http"
	"sync"
	"testing"

	"univents/internal/testsetup/api"
	"univents/models"

	payssage "sdk/payssage"

	"github.com/TrieOH/ts/kit/jobs/jobstest"
)

// A pix holds what was bought until it's paid, or its time is over.
func TestBuyingWithPix(t *testing.T) {
	f := api.New(t)
	s, ana := f.Store(), f.Person()
	f.Jobs.Take()
	got := f.Buy(ana, s.Edition, api.ForTicket(s.Ticket, ana.Email), api.ForProduct(s.Shirt, 2))
	if got.Status != models.PurchaseStatusPending || got.TotalCents != 1000+2*5000 || len(got.Items) != 2 ||
		got.QRCode == nil || *got.QRCode == "" || got.QRCodeBase64 == nil {
		t.Errorf("bought %+v, want a pending purchase of 110.00 with a code to pay", got)
	}
	intents := f.Payssage.Intents()
	if len(intents) != 1 || got.PayssageIntentID == nil || intents[0].ID != *got.PayssageIntentID || intents[0].AmountCents != got.TotalCents {
		t.Fatalf("Payssage has %+v", intents)
	}
	if n := f.Database.Count(t, `registrations WHERE status = 'pending' AND attendee_user_id = $1`, ana.ID); n != 1 {
		t.Error("the ticket isn't held for ana")
	}
	if n := f.Database.Count(t, `product_purchases WHERE status = 'pending' AND quantity = 2`); n != 1 {
		t.Error("the shirts aren't held")
	}
	expiries := jobstest.Args[models.PurchaseExpiry](t, f.Jobs.Take(), "purchases.expire")
	if len(expiries) != 1 || expiries[0].PurchaseID != got.PurchaseID {
		t.Errorf("it expires as %+v", expiries)
	}
}

// While a purchase waits, its buyer can go back to it, and not make another.
func TestAPurchaseThatWaits(t *testing.T) {
	f := api.New(t)
	s, ana := f.Store(), f.Person()
	got := f.Buy(ana, s.Edition, api.ForTicket(s.Ticket, ana.Email), api.ForProduct(s.Shirt, 1))
	f.Checkout(ana, s.Edition, api.ForProduct(s.Shirt, 1)).Problem(http.StatusConflict, "pending-purchase-exists")
	state := ana.Call(http.MethodGet, api.Path("checkouts", got.PurchaseID, ""), nil).Read[models.CheckoutView](http.StatusOK)
	if state.PurchaseID != got.PurchaseID || state.TotalCents != got.TotalCents || state.Currency != "BRL" || len(state.Items) != 2 ||
		state.IntentStatus == nil || *state.IntentStatus != string(payssage.IntentStatusPending) {
		t.Errorf("read back %+v", state)
	}
	f.Person().Call(http.MethodGet, api.Path("checkouts", got.PurchaseID, ""), nil).Problem(http.StatusNotFound, "not-found")
}

// A card is charged at once, but the answer to the checkout confirms nothing.
func TestBuyingWithACard(t *testing.T) {
	f := api.New(t)
	s, ana := f.Store(), f.Person()
	got := ana.Call(http.MethodPost, api.Path("editions", s.Edition.ID, "/checkout"), api.Object{
		"payment_method": "credit_card", "card_token": "token-1", "payment_method_id": "visa", "items": []api.Object{api.ForTicket(s.Ticket, ana.Email)},
		"payer": api.Object{"email": ana.Email, "identification_type": "CPF", "identification_number": "12345678909"},
	}).Read[models.CheckoutResultView](http.StatusCreated)
	if got.Status != models.PurchaseStatusPending || got.QRCode != nil {
		t.Errorf("bought %+v, want it pending and without a code", got)
	}
	// The items are what the provider's fraud check reads.
	asked := f.Payssage.Asked(*got.PayssageIntentID)
	if asked.Method != payssage.PaymentMethodCard || asked.Card == nil || *asked.Card != (payssage.Card{Token: "token-1", Brand: "visa", Installments: 1}) ||
		len(asked.Items) != 1 || asked.Items[0].Name != s.Ticket.Name || asked.Group == nil || asked.Group.ID != s.Edition.ID.String() {
		t.Errorf("asked Payssage for %+v", asked)
	}
}

func TestAFreeTicketIsTheirsAtOnce(t *testing.T) {
	f := api.New(t)
	s, ana := f.Store(), f.Person()
	free := f.Ticket(s.Owner, s.Edition, 0, new(1))
	f.Jobs.Take()
	got := f.Buy(ana, s.Edition, api.ForTicket(free, ana.Email))
	if got.Status != models.PurchaseStatusApproved || got.PayssageIntentID != nil || len(f.Payssage.Intents()) != 0 {
		t.Errorf("got %+v, want it approved without a payment", got)
	}
	if n := f.Database.Count(t, `registrations WHERE status = 'confirmed'`); n != 1 {
		t.Error("the ticket isn't confirmed")
	}
	queued := f.Jobs.Take()
	if badges, expiries := jobstest.Args[models.BadgeEmail](t, queued, "badges.send_email"), jobstest.Args[models.PurchaseExpiry](t, queued, "purchases.expire"); len(badges) != 1 || len(expiries) != 0 {
		t.Errorf("%d badges and %d expiries, want only a badge", len(badges), len(expiries))
	}
}

func TestCartsThatAreRefused(t *testing.T) {
	f := api.New(t)
	s, ana := f.Store(), f.Person()
	last := f.Ticket(s.Owner, s.Edition, 1000, new(1))
	two, nobody := api.ForTicket(s.Ticket, ana.Email), api.ForTicket(s.Ticket, ana.Email)
	two["quantity"] = 2
	delete(nobody, "attendee")

	f.Checkout(ana, s.Edition, two).Problem(http.StatusBadRequest, "ticket-quantity")
	f.Checkout(ana, s.Edition, nobody).Problem(http.StatusBadRequest, "ticket-needs-attendee")
	f.Checkout(ana, s.Edition, api.ForProduct(s.Shirt, 6)).Problem(http.StatusConflict, "items-unavailable")
	// What a cart takes of something is all of its lines together.
	f.Checkout(ana, s.Edition, api.ForTicket(last, ana.Email), api.ForTicket(last, "friend@example.com")).Problem(http.StatusConflict, "items-unavailable")
	if n := f.Database.Count(t, `purchases`); n != 0 {
		t.Errorf("refused carts left %d purchases", n)
	}
}

func TestARefusedPaymentCanBeTriedAgain(t *testing.T) {
	f := api.New(t)
	s, ana := f.Store(), f.Person()
	f.Payssage.Refuse("card rejected")
	f.Checkout(ana, s.Edition, api.ForTicket(s.Ticket, ana.Email)).Problem(http.StatusBadRequest, "payment-rejected")
	if n := f.Database.Count(t, `purchases WHERE status = 'cancelled'`) + f.Database.Count(t, `registrations WHERE status = 'cancelled'`); n != 2 {
		t.Error("the refused purchase and its ticket aren't cancelled")
	}
	f.Buy(ana, s.Edition, api.ForTicket(s.Ticket, ana.Email))
}

// A payment that can't be stored is cancelled, so nobody pays for nothing.
func TestAPaymentThatCantBeStored(t *testing.T) {
	f := api.New(t)
	s, ana := f.Store(), f.Person()
	f.Exec(`ALTER TABLE purchases ADD CONSTRAINT no_intents CHECK (payssage_intent_id IS NULL)`)
	f.Checkout(ana, s.Edition, api.ForProduct(s.Shirt, 1)).Is(http.StatusInternalServerError)
	if got := f.Payssage.Intents(); len(got) != 1 || got[0].Status != payssage.IntentStatusCancelled {
		t.Errorf("Payssage has %+v, want it cancelled", got)
	}
}

func TestTwoWantTheLastOne(t *testing.T) {
	f := api.New(t)
	s := f.Store()
	f.Buy(f.Person(), s.Edition, api.ForProduct(s.Shirt, 4))
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for _, who := range []*api.Person{f.Person(), f.Person()} {
		wg.Go(func() { statuses <- f.Checkout(who, s.Edition, api.ForProduct(s.Shirt, 1)).Status })
	}
	wg.Wait()
	if a, b := <-statuses, <-statuses; a+b != http.StatusCreated+http.StatusConflict {
		t.Errorf("answered %d and %d, want one to get it", a, b)
	}
}
