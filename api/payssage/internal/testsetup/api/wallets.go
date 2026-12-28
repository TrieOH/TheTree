package api

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"payssage/models"
)

func (w *API) NewKey(wallet string) models.CreatedWalletKey {
	w.T.Helper()
	var key models.CreatedWalletKey
	w.Call("POST", "/wallets/"+wallet+"/keys", Object{"name": "app", "can_refund": false}).Into(http.StatusCreated, &key)
	return key
}

func (w *API) CallKey(key, method, path string, body any) Answer {
	w.T.Helper()
	return w.Send(method, path, body, http.Header{"X-Api-Key": {key}})
}

func (w *API) NewOrg() string {
	w.T.Helper()
	return w.ID(w.Call("POST", "/organizations", Object{"name": "Shows", "slug": uuid.New().String()}))
}

func (w *API) Invite(org string, person uuid.UUID, role string) (invitation models.Invitation) {
	w.T.Helper()
	w.Call("POST", "/organizations/"+org+"/invitations", Object{"email": strings.ToUpper(AddressOf(person)), "role": role}).
		Into(http.StatusCreated, &invitation)
	w.Jobs.Work(w.T)
	return invitation
}

// Join invites someone and accepts for them.
func (w *API) Join(org, role string) uuid.UUID {
	w.T.Helper()
	person := uuid.NewV7()
	invitation := w.Invite(org, person, role)
	w.CallAs(person.String(), "POST", "/me/invitations/"+invitation.ID.String()+"/accept", nil).Is(http.StatusNoContent)
	return person
}

// Disconnects is how often Payssage asked MercadoPago to disconnect a seller.
func (w *API) Disconnects(account int64, clientID string) int {
	return len(w.MP.Requests("DELETE", "/users/"+strconv.FormatInt(account, 10)+"/applications/"+clientID))
}

func (w *API) Count(query string, args ...any) (n int) {
	w.T.Helper()
	err := w.Pool.QueryRow(w.T.Context(), query, args...).Scan(&n)
	if err != nil {
		w.T.Fatal(err)
	}
	return n
}

func (w *API) AuditLog(as uuid.UUID, path string) (list models.AuditEntryList) {
	w.T.Helper()
	w.CallAs(as.String(), "GET", path, nil).Into(http.StatusOK, &list)
	return list
}

func Entry(t *testing.T, list models.AuditEntryList, action models.AuditAction) models.AuditEntry {
	t.Helper()
	for _, e := range list.Items {
		if e.Action == action {
			return e
		}
	}
	t.Fatalf("no %s in %+v", action, list.Items)
	return models.AuditEntry{}
}

func (w *API) Notifications(person uuid.UUID, query string) (list models.NotificationList) {
	w.T.Helper()
	w.CallAs(person.String(), "GET", "/me/notifications"+query, nil).Into(http.StatusOK, &list)
	return list
}
