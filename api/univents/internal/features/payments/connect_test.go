package payments_test

import (
	"net/http"
	"testing"
	"uuid"

	payssage "sdk/payssage"
	payments "univents/internal/features/payments"
	"univents/internal/testsetup"
	"univents/models"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

// walletID is the shared platform wallet every test OAuths onto (D6).
var walletID = uuid.MustParse("11111111-1111-1111-1111-111111111111")

func newOps(t *testing.T, w *testsetup.World) (*payments.Operations, payments.PayssageClient) {
	t.Helper()
	pc := mock.Mock[payments.PayssageClient](mock.NewMockController(t))
	return payments.New(payments.Deps{DB: w.DB, Payssage: pc, Authz: w.Authz, WalletID: walletID, AppURL: testsetup.AppURL}), pc
}

// config is what an event stores about its seller, "" for each when unset.
func config(w *testsetup.World, event *models.Event) string {
	return testsetup.Read[string](w, "SELECT coalesce(payssage_seller_id::text, '') || ' ' || coalesce(payssage_public_key, '') FROM events WHERE id = $1", event.ID)
}

func TestConnect_OAuthsOntoPlatformWallet(t *testing.T) {
	w := testsetup.New(t)
	event := w.Event()
	ops, pc := newOps(t, w)
	mock.When(pc.ConnectProvider(mock.AnyContext(), mock.Any[string](), mock.Any[payssage.ConnectProviderRequest]())).
		ThenReturn("https://auth.mercadopago.com/consent", nil)

	res, err := ops.ConnectEventPayments(testsetup.As(event.OwnerID), event.ID, "mercado_pago")
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if res.AuthURL != "https://auth.mercadopago.com/consent" {
		t.Fatalf("auth_url = %q", res.AuthURL)
	}
	if res.WalletID != walletID {
		t.Fatalf("wallet_id = %s, want platform wallet %s", res.WalletID, walletID)
	}
	// No wallet is created or configured — the platform wallet is
	// env-configured (D6); the seller OAuths straight onto it.
	if got := config(w, event); got != " " {
		t.Fatalf("payments config = %q, want none yet", got)
	}

	// Callback URL is per event: event id in the path, no query — so
	// payssage's own `?credential_id=…&public_key=…` append works untouched.
	_, _ = mock.Verify(pc, mock.Once()).ConnectProvider(mock.AnyContext(), mock.Exact("mercado_pago"),
		mock.Equal(payssage.ConnectProviderRequest{
			Flow:             payssage.OAuthFlowSeller,
			WalletID:         &walletID,
			FinalRedirectURL: testsetup.AppURL + "/events/" + event.ID.String() + "/payssage/oauth/callback",
		}))
}

func TestConnect_ForbiddenForNonAdmin(t *testing.T) {
	w := testsetup.New(t)
	event := w.Event()
	staff := uuid.New()
	w.Member(event, staff, models.EventMemberRoleStaff)
	ops, pc := newOps(t, w)

	_, err := ops.ConnectEventPayments(testsetup.As(staff), event.ID, "mercado_pago")
	if err == nil || statusOf(err) != http.StatusForbidden {
		t.Fatalf("want forbidden, got %v", err)
	}
	_, _ = mock.Verify(pc, mock.Never()).ConnectProvider(mock.AnyContext(), mock.Any[string](), mock.Any[payssage.ConnectProviderRequest]())
}

// TestCompleteThenDisconnect pins what connecting stores: the seller, once
// Payssage says it is on the platform wallet (D6), and its public key.
// Disconnecting clears both.
func TestCompleteThenDisconnect(t *testing.T) {
	w := testsetup.New(t)
	event := w.Event()
	ops, pc := newOps(t, w)
	sellerID := uuid.New()
	mock.When(pc.ListWalletSellers(mock.AnyContext(), mock.Equal(walletID))).
		ThenReturn([]payssage.Seller{{ID: uuid.New()}, {ID: sellerID, Provider: "mercado_pago"}}, nil)

	got, err := ops.CompleteEventPayments(testsetup.As(event.OwnerID), event.ID, sellerID, "TEST-PUBLIC-KEY")
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if got.PayssageSellerID == nil || *got.PayssageSellerID != sellerID {
		t.Fatalf("seller not in the answer: %+v", got)
	}
	if got, want := config(w, event), sellerID.String()+" TEST-PUBLIC-KEY"; got != want {
		t.Fatalf("payments config = %q, want %q", got, want)
	}

	err = ops.DisconnectEventPayments(testsetup.As(event.OwnerID), event.ID)
	if err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if got := config(w, event); got != " " {
		t.Fatalf("payments config = %q, want none", got)
	}
}

func TestComplete_RejectsSellerNotInWallet(t *testing.T) {
	w := testsetup.New(t)
	event := w.Event()
	ops, pc := newOps(t, w)
	mock.When(pc.ListWalletSellers(mock.AnyContext(), mock.Any[uuid.UUID]())).
		ThenReturn([]payssage.Seller{{ID: uuid.New(), Provider: "mercado_pago"}}, nil)

	_, err := ops.CompleteEventPayments(testsetup.As(event.OwnerID), event.ID, uuid.New(), "k")
	if err == nil || statusOf(err) != http.StatusBadRequest {
		t.Fatalf("want bad request, got %v", err)
	}
	if got := config(w, event); got != " " {
		t.Fatalf("payments config = %q, want none", got)
	}
}
