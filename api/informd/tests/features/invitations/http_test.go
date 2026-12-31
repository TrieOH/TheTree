package invitations_test

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

type list struct{ Items []models.Invitation }

func TestInviting(t *testing.T) {
	w := api.New(t)
	form := "/forms/" + w.Call("POST", "/forms", api.Object{"title": "Feedback"}).ID()
	ana, stranger := uuid.NewV7(), uuid.NewV7()
	invite := func(who uuid.UUID, address, role string) api.Answer {
		return w.CallAs(who, "POST", form+"/invitations", api.Object{"email": address, "role": role})
	}

	invite(w.Owner, api.AddressOf(ana), "owner").Problem(http.StatusBadRequest, "validation")
	invite(stranger, api.AddressOf(ana), "admin").Is(http.StatusNotFound)
	id := invite(w.Owner, strings.ToUpper(api.AddressOf(ana)), "admin").ID()
	invite(w.Owner, api.AddressOf(ana), "member").Problem(http.StatusConflict, "invitation-pending")

	mail := w.Sent()
	if len(mail) != 1 || mail[0].To != api.AddressOf(ana) || !strings.Contains(mail[0].Data, "Feedback") ||
		!strings.Contains(mail[0].Data, "https://app.informd.test/invitations/"+id) {
		t.Fatalf("mail = %+v", mail)
	}

	// Nobody is in until they accept, and nobody accepts for another.
	w.CallAs(ana, "GET", form+"/members", nil).Is(http.StatusNotFound)
	w.CallAs(stranger, "POST", "/me/invitations/"+id+"/accept", nil).Is(http.StatusNotFound)
	w.CallAs(w.Unverified, "GET", "/me/invitations", nil).Problem(http.StatusUnauthorized, "email-not-verified")
	var mine list
	w.CallAs(ana, "GET", "/me/invitations", nil).Into(http.StatusOK, &mine)
	if len(mine.Items) != 1 || mine.Items[0].PlaceName != "Feedback" {
		t.Fatalf("invitations = %+v", mine.Items)
	}
	w.CallAs(ana, "POST", "/me/invitations/"+id+"/accept", nil).Is(http.StatusNoContent)
	w.CallAs(ana, "POST", "/me/invitations/"+id+"/accept", nil).Is(http.StatusNotFound)
	w.CallAs(ana, "GET", form+"/invitations", nil).Is(http.StatusOK) // an admin

	log := w.AuditLog(w.Owner, form+"/audit-log")
	api.Entry(t, log, models.AuditMemberJoined)
	for _, e := range log.Items {
		if e.After != nil && strings.Contains(string(*e.After), "@") {
			t.Errorf("%s has an address in it", e.Action)
		}
	}
}

func TestInvitationsTakenBack(t *testing.T) {
	w := api.New(t)
	namespace := "/namespaces/" + w.Call("POST", "/namespaces", api.Object{"name": "Main"}).ID()
	admin, ana, bia := w.Joined(namespace, "admin"), uuid.NewV7(), uuid.NewV7()
	invite := func(who, of uuid.UUID) string {
		return w.CallAs(who, "POST", namespace+"/invitations", api.Object{"email": api.AddressOf(of), "role": "member"}).ID()
	}
	open := func(want int) {
		t.Helper()
		var got list
		w.Call("GET", namespace+"/invitations", nil).Into(http.StatusOK, &got)
		if len(got.Items) != want {
			t.Fatalf("%d open invitations, want %d", len(got.Items), want)
		}
	}

	first := invite(w.Owner, ana)
	w.CallAs(ana, "DELETE", "/invitations/"+first, nil).Is(http.StatusNotFound)
	w.Call("DELETE", "/invitations/"+first, nil).Is(http.StatusNoContent)
	w.CallAs(ana, "POST", "/me/invitations/"+first+"/accept", nil).Is(http.StatusNotFound)
	if mail := w.Sent(); len(mail) != 0 {
		t.Errorf("%d emails for an invitation taken back before it was sent", len(mail))
	}

	// What an admin offered goes with their role.
	invite(admin, ana)
	invite(w.Owner, bia)
	open(2)
	w.Call("PATCH", namespace+"/members/"+admin.String(), api.Object{"role": "member"}).Is(http.StatusOK)
	open(1)

	// One that expired doesn't keep a new one out.
	_, err := w.Pool.Exec(t.Context(), `UPDATE invitations SET expires_at = now() - interval '1 minute'`)
	if err != nil {
		t.Fatal(err)
	}
	open(0)
	w.CallAs(bia, "POST", "/me/invitations/"+invite(w.Owner, bia)+"/decline", nil).Is(http.StatusNoContent)
	open(0)

	for i := range 21 {
		answer := w.CallAs(w.Owner, "POST", namespace+"/invitations", api.Object{"email": api.AddressOf(uuid.NewV7()), "role": "member"})
		if answer.Status == http.StatusTooManyRequests {
			answer.Problem(http.StatusTooManyRequests, "too-many-invitations")
			return
		}
		if i == 20 {
			t.Error("one person can invite without end")
		}
	}
}
