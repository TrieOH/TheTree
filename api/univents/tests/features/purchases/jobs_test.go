package purchases_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"univents/internal/testsetup"
	"univents/internal/testsetup/api"
	"univents/models"
)

// bought is a store where somebody has a ticket and a shirt to pay for.
func bought(t *testing.T) (f *api.API, s *api.Store, purchase uuid.UUID) {
	t.Helper()
	f = api.New(t)
	s = f.Store()
	ana := f.Person()
	return f, s, f.Buy(ana, s.Edition, api.ForTicket(s.Ticket, ana.Email), api.ForProduct(s.Shirt, 1)).PurchaseID
}

// wantAll checks what became of a purchase and all it bought.
func wantAll(t *testing.T, f *api.API, purchase, bought string) {
	t.Helper()
	got := f.Database.All[string](t, `SELECT status FROM purchases UNION ALL SELECT status FROM registrations UNION ALL SELECT status FROM product_purchases`)
	if want := []string{purchase, bought, bought}; !slices.Equal(got, want) {
		t.Errorf("the purchase, the ticket and the shirt are %v, want %v", got, want)
	}
}

func TestAPurchaseNobodyPaysExpires(t *testing.T) {
	f, s, purchase := bought(t)
	f.Jobs.Take()
	for range 2 { // it's safe to run again
		f.RunJob("purchases.expire", models.PurchaseExpiry{PurchaseID: purchase})
		wantAll(t, f, "expired", "expired")
	}
	for _, item := range f.Call(http.MethodGet, api.Path("editions", s.Edition.ID, "/store/stock"), nil).Read[struct{ Items []models.StoreStockItem }](http.StatusOK).Items {
		if want := map[string]int{"ticket": 10, "product": 5}[item.ItemType]; *item.Stock != want {
			t.Errorf("%d of the %s left, want all %d", *item.Stock, item.ItemType, want)
		}
	}
}

// Whoever pays while it expires keeps what they bought.
func TestAPurchasePaidWhileItExpires(t *testing.T) {
	f, _, purchase := bought(t)
	f.Exec(`UPDATE registrations SET status = 'confirmed'`)
	f.Exec(`UPDATE product_purchases SET status = 'confirmed'`)
	f.Meanwhile(`UPDATE purchases SET status = 'approved'`, func() {
		f.RunJob("purchases.expire", models.PurchaseExpiry{PurchaseID: purchase})
	})
	wantAll(t, f, "approved", "confirmed")
}

// Whoever gets a ticket and has no account hears how to claim it.
func TestEmailingAGift(t *testing.T) {
	f := api.New(t)
	s := f.Store()
	f.Paid(f.Buy(f.Person(), s.Edition, api.ForTicket(s.Ticket, "friend@example.com")).PurchaseID)
	f.RunJob("gifts.send_email", models.GiftEmail{RegistrationID: f.Database.One[uuid.UUID](t, `SELECT id FROM registrations`)})

	email := f.Mail.One(t)
	if !email.IsTo("friend@example.com") || !strings.Contains(email.Subject, s.Event.FullName) {
		t.Errorf("sent %q to %v", email.Subject, email.To)
	}
	for _, want := range []string{"Attendee", s.Ticket.Name, s.Edition.Name, testsetup.AppURL + "/events/" + s.Event.Slug} {
		if !strings.Contains(email.HTML, want) {
			t.Errorf("the email doesn't have %q", want)
		}
	}
}
