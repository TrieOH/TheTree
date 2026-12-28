package audit_log_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	spec "payssage"
	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/providers/fakes/script"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

func TestAudit_WhoDidWhat(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	log := "/wallets/" + s.Wallet + "/audit-log"
	key := w.NewKey(s.Wallet)
	w.Call("PATCH", "/wallets/"+s.Wallet+"/keys/"+key.ID.String(), api.Object{"can_refund": true}).Is(http.StatusOK)

	var intent models.Intent
	w.CallKey(key.Key, "POST", "/wallets/"+s.Wallet+"/intents", api.NewCard(s.Seller, "order-1", "card-1")).Into(http.StatusCreated, &intent)
	w.Send("POST", "/intents/"+intent.ID.String()+"/refunds", api.Object{"amount_cents": 1000, "idempotency_key": "1"},
		http.Header{"X-Api-Key": {key.Key}, "X-Acting-User": {"user-42"}}).Is(http.StatusCreated)

	all := w.AuditLog(w.Owner, log)
	refund := api.Entry(t, all, models.AuditPaymentRefunded)
	if refund.ActorKind != models.AuditActorKey || *refund.ActorID != key.ID || refund.KeyName != "app" || refund.ClaimedUser != "user-42" ||
		!refund.Important || refund.Failed || *refund.TargetID != intent.ID || refund.IP == "" || !strings.Contains(string(*refund.After), "1000") {
		t.Errorf("refund = %+v", refund)
	}
	if created := api.Entry(t, all, models.AuditPaymentCreated); created.Important {
		t.Error("a payment is an everyday action")
	}
	fee := api.Entry(t, all, models.AuditWalletSettings)
	if fee.ActorKind != models.AuditActorPerson || *fee.ActorID != w.Owner || string(*fee.Before) != `{"fee_bps":0}` || string(*fee.After) != `{"fee_bps":500}` {
		t.Errorf("fee = %+v, before %s, after %s", fee, *fee.Before, *fee.After)
	}
	for _, action := range []models.AuditAction{models.AuditWalletCreated, models.AuditCollectorCreated, models.AuditSellerConnected, models.AuditKeyCreated, models.AuditEndpointCreated} {
		api.Entry(t, all, action)
	}

	// What fails is there too.
	w.MP.Fail(mercadopago.OpRefund, script.Failure{Status: http.StatusBadRequest})
	w.Call("POST", "/intents/"+intent.ID.String()+"/refunds", api.Object{"idempotency_key": "2"})
	if e := api.Entry(t, w.AuditLog(w.Owner, log+"?action=payment.refunded"), models.AuditPaymentRefunded); !e.Failed || *e.ActorID != w.Owner {
		t.Errorf("the newest refund = %+v, want a failed one", e)
	}

}

func TestAudit_FiltersAndPages(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	log := "/wallets/" + s.Wallet + "/audit-log"
	intent := w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	w.Call("POST", "/intents/"+intent.ID.String()+"/refunds", api.Object{"idempotency_key": "all"}).Is(http.StatusCreated)
	about := log + "?target_id=" + intent.ID.String()
	hourAgo := url.QueryEscape(time.Now().Add(-time.Hour).Format(time.RFC3339))
	if got := w.AuditLog(w.Owner, about+"&since="+hourAgo); len(got.Items) != 2 {
		t.Errorf("%d entries about the payment, want 2", len(got.Items))
	}
	if got := w.AuditLog(w.Owner, about+"&until="+hourAgo); len(got.Items) != 0 {
		t.Errorf("%d entries from before the payment", len(got.Items))
	}
	first := w.AuditLog(w.Owner, log+"?limit=3")
	second := w.AuditLog(w.Owner, log+"?limit=3&cursor="+first.NextCursor.String())
	if len(first.Items) != 3 || second.Items[0].ID == first.Items[2].ID || second.Items[0].OccurredAt.After(first.Items[2].OccurredAt) {
		t.Errorf("the second page doesn't follow the first")
	}
}

func TestAudit_NothingSecret(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	w.Call("PATCH", "/wallets/"+s.Wallet+"/settings", api.Object{"name": "Ada 123.456.789-09"}).Is(http.StatusOK)
	var all string
	err := w.Pool.QueryRow(t.Context(), `SELECT string_agg(a::text, ' ') FROM audit_log a`).Scan(&all)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-of", "hook-of", "card-1", "123.456", "@", w.App.URL} {
		if strings.Contains(all, secret) {
			t.Errorf("the log has %q in it", secret)
		}
	}
}

func TestAudit_WhoSees(t *testing.T) {
	w := api.New(t)
	org := w.NewOrg()
	admin, finance := w.Join(org, "admin"), w.Join(org, "finance")
	wallet := w.ID(w.CallAs(admin.String(), "POST", "/wallets", api.Object{"name": "Main", "organization_id": org}))

	seen := w.AuditLog(w.Owner, "/organizations/"+org+"/audit-log")
	api.Entry(t, seen, models.AuditOrganizationCreated)
	api.Entry(t, seen, models.AuditMemberInvited)
	api.Entry(t, seen, models.AuditMemberJoined)
	if e := api.Entry(t, seen, models.AuditWalletCreated); e.WalletID.String() != wallet {
		t.Errorf("wallet = %+v", e)
	}
	mine := w.AuditLog(admin, "/me/audit-log")
	if len(mine.Items) != 2 {
		t.Errorf("the admin did %+v, want joining and making the wallet", mine.Items)
	}
	w.CallAs(finance.String(), "GET", "/organizations/"+org+"/audit-log", nil).Is(http.StatusForbidden)
	w.CallAs(finance.String(), "GET", "/wallets/"+wallet+"/audit-log", nil).Is(http.StatusForbidden)
	w.CallAs(uuid.NewV7().String(), "GET", "/organizations/"+org+"/audit-log", nil).Is(http.StatusNotFound)
}

func TestAudit_OnlyGrows(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	for _, change := range []string{`UPDATE audit_log SET failed = true`, `DELETE FROM audit_log`} {
		_, err := w.Pool.Exec(t.Context(), change)
		if err == nil {
			t.Errorf("%s went through", change)
		}
	}
	// Old ones go, each kind at its own time.
	age := func(id uuid.UUID, important bool, months int) {
		_, err := w.Pool.Exec(t.Context(), `INSERT INTO audit_log (id, occurred_at, action, important, failed, actor_kind, key_name, claimed_user, ip) VALUES ($1, $2, 'x', $3, false, 'payssage', '', '', '')`,
			id, time.Now().AddDate(0, -months, -1), important)
		if err != nil {
			t.Fatal(err)
		}
	}
	ids := []uuid.UUID{uuid.NewV7(), uuid.NewV7(), uuid.NewV7()}
	age(ids[0], false, 6)
	age(ids[1], true, 6)
	age(ids[2], true, 60)
	w.RunJob("audit.cleanup", nil)
	var kept int
	err := w.Pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_log WHERE id = ANY($1)`, ids).Scan(&kept)
	if err != nil || kept != 1 {
		t.Errorf("kept %d of 3, want the important one of 6 months (%v)", kept, err)
	}

	// A change that can't be recorded doesn't happen, and a payment does.
	_, err = w.Pool.Exec(t.Context(), `ALTER TABLE audit_log RENAME TO gone`)
	if err != nil {
		t.Fatal(err)
	}
	w.Call("PATCH", "/wallets/"+s.Wallet+"/settings", api.Object{"name": "New"}).Is(http.StatusInternalServerError)
	var wallet models.Wallet
	w.Call("GET", "/wallets/"+s.Wallet, nil).Into(http.StatusOK, &wallet)
	if wallet.Name == "New" {
		t.Error("the name changed without its entry")
	}
	w.Checkout(s, api.NewCard(s.Seller, "order-1", "card-1"))
	_, err = w.Pool.Exec(t.Context(), `ALTER TABLE gone RENAME TO audit_log`)
	if err != nil {
		t.Fatal(err)
	}
	w.Jobs.Work(t)
	api.Entry(t, w.AuditLog(w.Owner, "/wallets/"+s.Wallet+"/audit-log"), models.AuditPaymentCreated)
}

// The spec lists every action.
func TestAudit_ActionsAreInTheSpec(t *testing.T) {
	w := api.New(t)
	s := w.NewShop()
	for _, e := range w.AuditLog(w.Owner, "/wallets/"+s.Wallet+"/audit-log").Items {
		if !strings.Contains(string(spec.OpenAPISpec), "- "+string(e.Action)+"\n") {
			t.Errorf("%s isn't in the spec", e.Action)
		}
	}
}
