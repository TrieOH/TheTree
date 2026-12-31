package payments_test

import (
	"net/http"
	"net/url"
	"testing"
	"uuid"

	"univents/internal/testsetup"
	"univents/internal/testsetup/api"
	"univents/models"
)

// Every event sells through a seller of its own on the platform's wallet.
func TestConnectingAnEventsPayments(t *testing.T) {
	f := api.New(t)
	owner, staff := f.Person(), f.Person()
	event := f.Event(owner)
	f.Join(event, owner, staff, models.EventMemberRoleStaff)
	path := api.Path("events", event.ID, "/payments")
	provider := api.Object{"provider": "mercadopago"}

	staff.Call(http.MethodPost, path+"/connect", provider).Problem(http.StatusForbidden, "insufficient-role")
	got := owner.Call(http.MethodPost, path+"/connect", provider).Read[models.ConnectEventPaymentsResult](http.StatusOK)
	back := testsetup.AppURL + "/events/" + event.ID.String() + "/payssage/oauth/callback"
	if want := "https://mercadopago.test/consent?back=" + url.QueryEscape(back); got.AuthURL != want || got.WalletID != f.Payssage.Wallet {
		t.Errorf("connect = %+v, want %s on the platform's wallet", got, want)
	}

	seller := f.Payssage.Seller()
	complete := func(id uuid.UUID) api.Answer {
		return owner.Call(http.MethodPost, path+"/complete", api.Object{"seller_id": id, "public_key": seller.PublicKey})
	}
	complete(uuid.New()).Problem(http.StatusBadRequest, "seller-not-in-platform-wallet")
	connected := complete(seller.ID).Read[models.Event](http.StatusOK)
	if connected.PayssageSellerID == nil || *connected.PayssageSellerID != seller.ID || *connected.PayssagePublicKey != seller.PublicKey {
		t.Errorf("connected = %+v, want the seller and its key", connected)
	}

	owner.Call(http.MethodDelete, path, nil).Is(http.StatusNoContent)
	if n := f.Database.Count(t, `events WHERE payssage_seller_id IS NOT NULL OR payssage_public_key IS NOT NULL`); n != 0 {
		t.Error("the event is still connected")
	}
}
