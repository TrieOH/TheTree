package app

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	libjobs "github.com/TrieOH/ts/kit/jobs"

	spec "payssage"
	"payssage/internal/audit"
	"payssage/internal/fakes/mercadopago"
	"payssage/internal/fakes/script"
	"payssage/models"
)

func (w *world) auditLog(as uuid.UUID, path string) (list models.AuditEntryList) {
	w.t.Helper()
	w.callAs(as.String(), "GET", path, nil).into(http.StatusOK, &list)
	return list
}

func entry(t *testing.T, list models.AuditEntryList, action models.AuditAction) models.AuditEntry {
	t.Helper()
	for _, e := range list.Items {
		if e.Action == action {
			return e
		}
	}
	t.Fatalf("no %s in %+v", action, list.Items)
	return models.AuditEntry{}
}

func TestAudit_WhoDidWhat(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	log := "/wallets/" + s.wallet + "/audit-log"
	key := w.newKey(s.wallet)
	w.call("PATCH", "/wallets/"+s.wallet+"/keys/"+key.ID.String(), object{"can_refund": true}).is(http.StatusOK)

	var intent models.Intent
	w.callKey(key.Key, "POST", "/wallets/"+s.wallet+"/intents", newCard(s.seller, "order-1", "card-1")).into(http.StatusCreated, &intent)
	w.send("POST", "/intents/"+intent.ID.String()+"/refunds", object{"amount_cents": 1000, "idempotency_key": "1"},
		http.Header{"X-Api-Key": {key.Key}, "X-Acting-User": {"user-42"}}).is(http.StatusCreated)

	all := w.auditLog(w.owner, log)
	refund := entry(t, all, models.AuditPaymentRefunded)
	if refund.ActorKind != models.AuditActorKey || *refund.ActorID != key.ID || refund.KeyName != "app" || refund.ClaimedUser != "user-42" ||
		!refund.Important || refund.Failed || *refund.TargetID != intent.ID || refund.IP == "" || !strings.Contains(string(*refund.After), "1000") {
		t.Errorf("refund = %+v", refund)
	}
	if created := entry(t, all, models.AuditPaymentCreated); created.Important {
		t.Error("a payment is an everyday action")
	}
	fee := entry(t, all, models.AuditWalletSettings)
	if fee.ActorKind != models.AuditActorPerson || *fee.ActorID != w.owner || string(*fee.Before) != `{"fee_bps":0}` || string(*fee.After) != `{"fee_bps":500}` {
		t.Errorf("fee = %+v, before %s, after %s", fee, *fee.Before, *fee.After)
	}
	for _, action := range []models.AuditAction{models.AuditWalletCreated, models.AuditCollectorCreated, models.AuditSellerConnected, models.AuditKeyCreated, models.AuditEndpointCreated} {
		entry(t, all, action)
	}

	// What fails is there too.
	w.mp.Fail(mercadopago.OpRefund, script.Failure{Status: http.StatusBadRequest})
	w.call("POST", "/intents/"+intent.ID.String()+"/refunds", object{"idempotency_key": "2"})
	if e := entry(t, w.auditLog(w.owner, log+"?action=payment.refunded"), models.AuditPaymentRefunded); !e.Failed || *e.ActorID != w.owner {
		t.Errorf("the newest refund = %+v, want a failed one", e)
	}

}

func TestAudit_FiltersAndPages(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	log := "/wallets/" + s.wallet + "/audit-log"
	intent := w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	w.call("POST", "/intents/"+intent.ID.String()+"/refunds", object{"idempotency_key": "all"}).is(http.StatusCreated)
	about := log + "?target_id=" + intent.ID.String()
	hourAgo := url.QueryEscape(time.Now().Add(-time.Hour).Format(time.RFC3339))
	if got := w.auditLog(w.owner, about+"&since="+hourAgo); len(got.Items) != 2 {
		t.Errorf("%d entries about the payment, want 2", len(got.Items))
	}
	if got := w.auditLog(w.owner, about+"&until="+hourAgo); len(got.Items) != 0 {
		t.Errorf("%d entries from before the payment", len(got.Items))
	}
	first := w.auditLog(w.owner, log+"?limit=3")
	second := w.auditLog(w.owner, log+"?limit=3&cursor="+first.NextCursor.String())
	if len(first.Items) != 3 || second.Items[0].ID == first.Items[2].ID || second.Items[0].OccurredAt.After(first.Items[2].OccurredAt) {
		t.Errorf("the second page doesn't follow the first")
	}
}

func TestAudit_NothingSecret(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	w.call("PATCH", "/wallets/"+s.wallet+"/settings", object{"name": "Ada 123.456.789-09"}).is(http.StatusOK)
	var all string
	err := w.pool.QueryRow(t.Context(), `SELECT string_agg(a::text, ' ') FROM audit_log a`).Scan(&all)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-of", "hook-of", "card-1", "123.456", "@", w.app.url} {
		if strings.Contains(all, secret) {
			t.Errorf("the log has %q in it", secret)
		}
	}
}

func TestAudit_WhoSees(t *testing.T) {
	w := newWorld(t)
	org := w.newOrg()
	admin, finance := w.join(org, "admin"), w.join(org, "finance")
	wallet := w.id(w.callAs(admin.String(), "POST", "/wallets", object{"name": "Main", "organization_id": org}))

	seen := w.auditLog(w.owner, "/organizations/"+org+"/audit-log")
	entry(t, seen, models.AuditOrganizationCreated)
	entry(t, seen, models.AuditMemberInvited)
	entry(t, seen, models.AuditMemberJoined)
	if e := entry(t, seen, models.AuditWalletCreated); e.WalletID.String() != wallet {
		t.Errorf("wallet = %+v", e)
	}
	mine := w.auditLog(admin, "/me/audit-log")
	if len(mine.Items) != 2 {
		t.Errorf("the admin did %+v, want joining and making the wallet", mine.Items)
	}
	w.callAs(finance.String(), "GET", "/organizations/"+org+"/audit-log", nil).is(http.StatusForbidden)
	w.callAs(finance.String(), "GET", "/wallets/"+wallet+"/audit-log", nil).is(http.StatusForbidden)
	w.callAs(uuid.NewV7().String(), "GET", "/organizations/"+org+"/audit-log", nil).is(http.StatusNotFound)
}

func TestAudit_OnlyGrows(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	for _, change := range []string{`UPDATE audit_log SET failed = true`, `DELETE FROM audit_log`} {
		_, err := w.pool.Exec(t.Context(), change)
		if err == nil {
			t.Errorf("%s went through", change)
		}
	}
	// Old ones go, each kind at its own time.
	age := func(id uuid.UUID, important bool, months int) {
		_, err := w.pool.Exec(t.Context(), `INSERT INTO audit_log (id, occurred_at, action, important, failed, actor_kind, key_name, claimed_user, ip) VALUES ($1, $2, 'x', $3, false, 'payssage', '', '', '')`,
			id, time.Now().AddDate(0, -months, -1), important)
		if err != nil {
			t.Fatal(err)
		}
	}
	ids := []uuid.UUID{uuid.NewV7(), uuid.NewV7(), uuid.NewV7()}
	age(ids[0], false, 6)
	age(ids[1], true, 6)
	age(ids[2], true, 60)
	w.runJob(libjobs.New(audit.CleanupJob, nil))
	var kept int
	err := w.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_log WHERE id = ANY($1)`, ids).Scan(&kept)
	if err != nil || kept != 1 {
		t.Errorf("kept %d of 3, want the important one of 6 months (%v)", kept, err)
	}

	// A change that can't be recorded doesn't happen, and a payment does.
	_, err = w.pool.Exec(t.Context(), `ALTER TABLE audit_log RENAME TO gone`)
	if err != nil {
		t.Fatal(err)
	}
	w.call("PATCH", "/wallets/"+s.wallet+"/settings", object{"name": "New"}).is(http.StatusInternalServerError)
	var wallet models.Wallet
	w.call("GET", "/wallets/"+s.wallet, nil).into(http.StatusOK, &wallet)
	if wallet.Name == "New" {
		t.Error("the name changed without its entry")
	}
	w.checkout(s, newCard(s.seller, "order-1", "card-1"))
	_, err = w.pool.Exec(t.Context(), `ALTER TABLE gone RENAME TO audit_log`)
	if err != nil {
		t.Fatal(err)
	}
	w.jobs.run(t)
	entry(t, w.auditLog(w.owner, "/wallets/"+s.wallet+"/audit-log"), models.AuditPaymentCreated)
}

// The spec lists every action.
func TestAudit_ActionsAreInTheSpec(t *testing.T) {
	w := newWorld(t)
	s := w.newShop()
	for _, e := range w.auditLog(w.owner, "/wallets/"+s.wallet+"/audit-log").Items {
		if !strings.Contains(string(spec.OpenAPISpec), "- "+string(e.Action)+"\n") {
			t.Errorf("%s isn't in the spec", e.Action)
		}
	}
}
