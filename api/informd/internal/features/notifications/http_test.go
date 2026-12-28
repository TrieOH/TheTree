package notifications_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"

	libjobs "github.com/TrieOH/ts/kit/jobs"
)

func mine(w *api.API, who uuid.UUID, query string) (list models.NotificationList) {
	w.T.Helper()
	w.Jobs.Work(w.T)
	w.CallAs(who, "GET", "/me/notifications"+query, nil).Into(http.StatusOK, &list)
	return list
}

func kinds(list models.NotificationList) (kinds []models.NotificationKind) {
	for _, n := range list.Items {
		kinds = append(kinds, n.Kind)
	}
	return kinds
}

func TestInvitations(t *testing.T) {
	w := api.New(t)
	form, ana := w.Form(api.Object{"key": "name"}), uuid.NewV7()
	id := w.Call("POST", form+"/invitations", api.Object{"email": api.AddressOf(ana), "role": "member"}).ID()
	list := mine(w, ana, "")
	if len(list.Items) != 1 || list.UnreadCount != 1 || list.Items[0].Kind != models.NotificationInvitation || list.Items[0].ReferenceID.String() != id || list.Items[0].Details.Name != "Feedback" {
		t.Fatalf("notifications = %+v", list)
	}
	w.CallAs(ana, "POST", "/me/invitations/"+id+"/accept", nil).Is(http.StatusNoContent)
	if got := mine(w, w.Owner, ""); !slices.Equal(kinds(got), []models.NotificationKind{models.NotificationInvitationAccepted}) {
		t.Errorf("whoever invited = %+v", got.Items)
	}
	if mail := w.Sent(); len(mail) != 1 {
		t.Errorf("%d emails, want only the invitation's own", len(mail))
	}

	// Nobody reads another's.
	read := "/me/notifications/" + list.Items[0].ID.String() + "/read"
	w.Call("POST", read, nil).Is(http.StatusNotFound)
	w.CallAs(ana, "POST", read, nil).Is(http.StatusNoContent)
	if got := mine(w, ana, "?unread=true"); len(got.Items) != 0 || got.UnreadCount != 0 {
		t.Errorf("unread = %+v", got)
	}
	w.Call("POST", "/me/notifications/read", nil).Is(http.StatusNoContent)
	if got := mine(w, w.Owner, ""); got.UnreadCount != 0 || len(got.Items) != 1 {
		t.Errorf("after reading all = %+v", got)
	}
}

func TestFollowingAForm(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name"})
	ana := w.Joined(form, models.RoleMember)
	w.CallAs(uuid.NewV7(), "PUT", form+"/follow", nil).Is(http.StatusNotFound)
	for _, who := range []uuid.UUID{ana, w.Owner} {
		w.CallAs(who, "PUT", form+"/follow", nil).Is(http.StatusNoContent)
	}
	var followed struct{ Items []uuid.UUID }
	w.CallAs(ana, "GET", "/me/followed-forms", nil).Into(http.StatusOK, &followed)
	if len(followed.Items) != 1 || "/forms/"+followed.Items[0].String() != form {
		t.Errorf("followed = %+v", followed)
	}
	for range 3 {
		w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}}).Is(http.StatusCreated)
	}
	w.RunJob("notifications.responses", nil)
	if got := mine(w, ana, ""); len(got.Items) != 0 {
		t.Errorf("told of today's already: %+v", got.Items)
	}
	_, err := w.Pool.Exec(t.Context(), `UPDATE responses SET finished_at = finished_at - interval '1 day' WHERE id IN (SELECT id FROM responses LIMIT 2)`)
	if err != nil {
		t.Fatal(err)
	}
	// Ana isn't in the form any more, so they hear nothing.
	w.Call("DELETE", form+"/members/"+ana.String(), nil).Is(http.StatusNoContent)
	w.RunJob("notifications.responses", nil)
	w.RunJob("notifications.responses", nil) // told once
	if got := mine(w, w.Owner, ""); len(got.Items) != 1 || got.Items[0].Details.Count != 2 {
		t.Errorf("notifications = %+v, want one of 2 responses", got.Items)
	}
	if got := mine(w, ana, ""); len(got.Items) != 0 {
		t.Errorf("someone who left hears %+v", got.Items)
	}
	if mail := w.Sent(); len(mail) != 0 {
		t.Errorf("%d emails", len(mail))
	}
}

func TestAWebhookThatFails(t *testing.T) {
	w := api.New(t)
	namespace := "/namespaces/" + w.Call("POST", "/namespaces", api.Object{"name": "UENF"}).ID()
	group := "/groups/" + w.Call("POST", namespace+"/groups", api.Object{"name": "SECOMP"}).ID()
	hook := w.Call("POST", group+"/webhooks", api.Object{"name": "Shop", "url": "https://example.com"}).ID()
	for range 2 {
		id := uuid.MustParse(w.Call("POST", "/webhooks/"+hook+"/test", nil).ID())
		w.Jobs.Take() // it isn't sent
		env, err := libjobs.Encode(t.Context(), libjobs.New("webhook.deliver", models.WebhookDeliveryJob{DeliveryID: id}))
		if err != nil {
			t.Fatal(err)
		}
		w.Jobs.Registry().Handle(t.Context(), libjobs.Delivery{Envelope: env, Dead: true})
		w.Jobs.Work(t)
	}
	// The group has no admins of its own, so it's the namespace's.
	if got := mine(w, w.Owner, ""); !slices.Equal(kinds(got), []models.NotificationKind{models.NotificationWebhookFailing}) {
		t.Errorf("notifications = %+v, want one a day", got.Items)
	}
	mail := w.Sent()
	if len(mail) != 1 || mail[0].To != api.AddressOf(w.Owner) || !strings.Contains(mail[0].Data, "A webhook is failing: Shop") {
		t.Errorf("mail = %+v", mail)
	}
}
