package ws_test

import (
	"testing"
	"uuid"

	payssage "sdk/payssage"
	"univents/gen/db"
	"univents/internal/features/purchases"
	ws "univents/internal/features/ws"
	"univents/internal/testsetup"
	"univents/models"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

// newOps wires the ws service, with a pending intent. fire replays a payload
// to the hub the way LISTEN/NOTIFY would.
func newOps(t *testing.T) (ops *ws.Operations, w *testsetup.World, fire func(payload string)) {
	t.Helper()
	return newOpsWithIntent(t, &payssage.Intent{Status: payssage.IntentStatusPending}, nil)
}

// newOpsWithIntent is newOps with GetIntent answering intent and err.
func newOpsWithIntent(t *testing.T, intent *payssage.Intent, err error) (ops *ws.Operations, w *testsetup.World, fire func(payload string)) {
	t.Helper()
	w = testsetup.New(t)
	ctrl := mock.NewMockController(t)
	intents := mock.Mock[purchases.IntentClient](ctrl)
	_ = mock.When(intents.GetIntent(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(intent, err)
	notifier := mock.Mock[ws.Notifier](ctrl)

	ops = ws.New(ws.Deps{DB: w.DB, Intents: intents, Notifier: notifier})
	handlers := mock.Captor[func(string)]()
	mock.Verify(notifier, mock.Once()).Subscribe(mock.Any[string](), handlers.Capture())
	return ops, w, func(payload string) {
		for _, h := range handlers.Values() {
			h(payload)
		}
	}
}

// seedPending creates the canonical test purchase: pending, with an intent.
func seedPending(w *testsetup.World) *models.Purchase {
	p := w.Purchase(w.Edition(w.Event()), models.PurchaseStatusPending, func(in *db.CreatePurchaseParams) { in.TotalCents = 1234 })
	w.Items(p, models.PurchaseItem{ItemType: models.PurchaseItemTypeTicket, ItemID: uuid.New(), Quantity: 2, UnitPriceCents: 617})
	return p
}
