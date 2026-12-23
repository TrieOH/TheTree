package ws_test

import (
	"sync"
	"testing"
	"time"
	"uuid"

	ws "univents/internal/features/ws"
	"univents/models"
	"univents/ports"

	"github.com/TrieOH/ts/kit/database"
	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"

	payssage "sdk/payssage"
)

// ── seams ────────────────────────────────────────────────────────────────

// purchases is a Mockio PurchaseRepo answering for the purchases a test
// seeds. Reads answer with the row as it is at call time, so a test changes
// a purchase by changing its row.
type purchases struct {
	repo ports.PurchaseRepo
	rows map[uuid.UUID]*models.Purchase
}

func newPurchases(ctrl *matchers.MockController) *purchases {
	ps := &purchases{repo: mock.Mock[ports.PurchaseRepo](ctrl), rows: map[uuid.UUID]*models.Purchase{}}
	// Not found for the unseeded, and for a user who doesn't own the
	// purchase. Mockio answers with the first stub that matches, so these
	// match only those, and the seeds registered later still answer.
	unseeded := mock.CreateMatcher[uuid.UUID]("an unseeded purchase", func(_ []any, id uuid.UUID) bool {
		return ps.rows[id] == nil
	})
	notOwner := mock.CreateMatcher[uuid.UUID]("not the purchaser", func(args []any, user uuid.UUID) bool {
		row := ps.rows[args[1].(uuid.UUID)]
		return row == nil || row.PurchaserID != user
	})
	_ = mock.When(ps.repo.GetByID(mock.AnyContext(), unseeded())).ThenReturn(nil, database.ErrNotFound)
	_ = mock.When(ps.repo.GetByIDForOwner(mock.AnyContext(), mock.Any[uuid.UUID](), notOwner())).ThenReturn(nil, database.ErrNotFound)
	return ps
}

func (ps *purchases) seed(p *models.Purchase, items []models.PurchaseItem) {
	p.ID = uuid.New()
	for i := range items {
		items[i].ID = uuid.New()
		items[i].PurchaseID = p.ID
	}
	ps.rows[p.ID] = p
	row := func([]any) []any {
		cp := new(*p)
		return []any{cp, nil}
	}
	_ = mock.When(ps.repo.GetByID(mock.AnyContext(), mock.Equal(p.ID))).ThenAnswer(row)
	_ = mock.When(ps.repo.GetByIDForOwner(mock.AnyContext(), mock.Equal(p.ID), mock.Equal(p.PurchaserID))).ThenAnswer(row)
	_ = mock.When(ps.repo.ListItemsByPurchase(mock.AnyContext(), mock.Equal(p.ID))).ThenReturn(items, nil)
}

// tokenRepo is a Mockio WsTokenRepo: Create keeps what it gets, and Consume
// hands each created token back once, like the SQL consume (ws_tokens'
// repo test covers the SQL itself: expiry, reuse). It returns the captor of
// the created tokens.
func tokenRepo(ctrl *matchers.MockController) (ports.WsTokenRepo, matchers.ArgumentCaptor[*models.WsToken]) {
	tokens := mock.Mock[ports.WsTokenRepo](ctrl)
	created := mock.Captor[*models.WsToken]()
	_ = mock.When(tokens.Create(mock.AnyContext(), created.Capture())).ThenAnswer(func(args []any) []any {
		row := *args[1].(*models.WsToken)
		row.ID = uuid.New()
		return []any{&row, nil}
	})
	var mu sync.Mutex
	consumed := map[string]bool{}
	_ = mock.When(tokens.Consume(mock.AnyContext(), mock.Any[string]())).ThenAnswer(func(args []any) []any {
		hash := args[1].(string)
		mu.Lock()
		defer mu.Unlock()
		for _, tok := range created.Values() {
			if tok.TokenHash == hash && !consumed[hash] {
				consumed[hash] = true
				return []any{tok, nil}
			}
		}
		return []any{(*models.WsToken)(nil), nil} // the handshake rejects
	})
	return tokens, created
}

// ── fixtures ─────────────────────────────────────────────────────────────

// newOps wires the ws service over Mockio seams, with a pending intent. It
// returns the captor of the stored tokens, the purchases to seed, and fire,
// which replays a payload to the hub the way LISTEN/NOTIFY would.
func newOps(t *testing.T) (*ws.Operations, matchers.ArgumentCaptor[*models.WsToken], *purchases, func(payload string)) {
	t.Helper()
	return newOpsWithIntent(t, &payssage.Intent{Status: payssage.IntentStatusPending}, nil)
}

// newOpsWithIntent is newOps with GetIntent answering intent and err.
func newOpsWithIntent(t *testing.T, intent *payssage.Intent, err error) (*ws.Operations, matchers.ArgumentCaptor[*models.WsToken], *purchases, func(payload string)) {
	t.Helper()
	ctrl := mock.NewMockController(t)
	tokens, created := tokenRepo(ctrl)
	ps := newPurchases(ctrl)
	intents := mock.Mock[ws.IntentClient](ctrl)
	_ = mock.When(intents.GetIntent(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(intent, err)
	notifier := mock.Mock[ws.Notifier](ctrl)

	ops := ws.New(ws.Deps{
		Tokens:    tokens,
		Purchases: ps.repo,
		Intents:   intents,
		Notifier:  notifier,
	})
	ops.SetIntentRetry(1, time.Millisecond)
	handlers := mock.Captor[func(string)]()
	mock.Verify(notifier, mock.Once()).Subscribe(mock.Any[string](), handlers.Capture())
	fire := func(payload string) {
		for _, h := range handlers.Values() {
			h(payload)
		}
	}
	return ops, created, ps, fire
}

// seedPending creates the canonical test purchase: pending, with an intent.
func seedPending(purchases *purchases) *models.Purchase {
	p := &models.Purchase{
		EditionID:        uuid.New(),
		PurchaserID:      uuid.New(),
		Status:           models.PurchaseStatusPending,
		TotalCents:       1234,
		Currency:         "BRL",
		PayssageIntentID: new(uuid.UUID),
		ExpiresAt:        time.Now().Add(10 * time.Minute),
		CreatedAt:        time.Now(),
	}
	items := []models.PurchaseItem{
		{ItemType: models.PurchaseItemTypeTicket, ItemID: uuid.New(), Quantity: 2, UnitPriceCents: 617},
	}
	purchases.seed(p, items)
	return p
}
