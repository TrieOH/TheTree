package notifications_test

import (
	"net/http"
	"testing"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

func list(who *api.Person, query string) models.NotificationList {
	return who.Call(http.MethodGet, "/me/notifications"+query, nil).Read[models.NotificationList](http.StatusOK)
}

func TestNotifications(t *testing.T) {
	f := api.New(t)
	owner, ana, bia := f.Person("owner@example.com"), f.Person("ana@example.com"), f.Person("bia@example.com")
	// Ana gets an invitation, hears that hers was accepted, and gets another.
	invite := func(slug string, who *api.Person) {
		owner.Call(http.MethodPost, api.OrgPath(f.Org(owner, slug), "/invitations"), api.Object{"email": who.Email, "role": "member"}).Is(http.StatusCreated)
	}
	invite("first", ana)
	f.Join(api.OrgPath(f.Org(ana, "anas"), ""), ana, owner, models.InvitationRoleMember)
	invite("second", ana)
	invite("third", bia)

	all := list(ana, "")
	if len(all.Items) != 3 || all.UnreadCount != 3 {
		t.Fatalf("ana's = %+v, want 3, all unread", all)
	}
	if got := list(ana, "?kind=org_invitation"); len(got.Items) != 2 || got.UnreadCount != 3 {
		t.Errorf("invitations = %+v, want 2, and every unread counted", got)
	}
	if got := list(ana, "?limit=1&offset=1"); len(got.Items) != 1 || got.Items[0].ID != all.Items[1].ID || got.Items[0].Kind != "invitation_accepted" {
		t.Errorf("the second = %+v, want the accepted one", got)
	}

	read := "/me/notifications/" + all.Items[2].ID.String() + ":read"
	bia.Call(http.MethodPost, read, nil).Problem(http.StatusNotFound, "not-found")
	if got := ana.Call(http.MethodPost, read, nil).Read[models.Notification](http.StatusOK); got.ReadAt == nil {
		t.Errorf("read = %+v", got)
	}
	if got := list(ana, "?unread=true"); len(got.Items) != 2 || got.UnreadCount != 2 {
		t.Errorf("unread = %+v, want 2", got)
	}
	ana.Call(http.MethodPost, "/me/notifications:read-all", nil).Is(http.StatusNoContent)
	if got := list(ana, "?unread=true"); len(got.Items) != 0 || got.UnreadCount != 0 {
		t.Errorf("unread after reading all = %+v", got)
	}
	if got := list(bia, ""); got.UnreadCount != 1 {
		t.Errorf("bia's = %+v, want hers unread", got)
	}
}
