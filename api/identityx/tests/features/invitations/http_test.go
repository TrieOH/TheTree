package invitations_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/apitest"
)

type fixture struct {
	*api.API

	owner *api.Person // who keeps their profile private
	path  string      // where people are invited to
	kind  models.InvitationTargetKind
	name  string
}

const logo = "https://cdn.example.com/logo.png"

// everywhere runs a test for an organization and for a project: their
// invitations do the same.
func everywhere(t *testing.T, test func(*fixture)) {
	t.Helper()
	for kind, place := range map[models.InvitationTargetKind]struct {
		route string
		body  api.Object
	}{
		models.InvitationTargetKindOrganization: {"/organizations", api.Object{"name": "Invite Co", "slug": "invite-co", "pfp_url": logo}},
		models.InvitationTargetKindProject:      {"/projects", api.Object{"name": "Invite Project", "brand_slug": "inviteproj", "logo_url": logo}},
	} {
		t.Run(string(kind), func(t *testing.T) {
			f := &fixture{API: api.New(t), kind: kind}
			f.owner = f.Person("owner@example.com")
			f.owner.Call(http.MethodPut, "/actors/"+f.owner.ID.String()+"/profile", api.Object{"handle": "inv-owner", "visibility": "private", "profile": api.Object{}}).Is(http.StatusOK)
			f.name = place.body["name"].(string) //nolint:forcetypeassert // it's above
			f.path = place.route + "/" + f.owner.Call(http.MethodPost, place.route, place.body).ID()
			test(f)
		})
	}
}

func (f *fixture) invite(email string, role models.InvitationRole) apitest.Answer {
	f.T.Helper()
	return f.owner.Call(http.MethodPost, f.path+"/invitations", api.Object{"email": email, "role": role})
}

// token is the one in the last email somebody got, of so many.
func (f *fixture) token(email string, emails int) string {
	f.T.Helper()
	f.Jobs.Work(f.T)
	got := f.Mail.To(f.T, email)
	if len(got) != emails {
		f.T.Fatalf("%s got %d emails, want %d", email, len(got), emails)
	}
	last := got[len(got)-1]
	if !last.Contains(f.name) {
		f.T.Errorf("the email doesn't say what it invites to: %s", last.Text)
	}
	for _, link := range last.Links() {
		u, err := url.Parse(link)
		if err == nil && u.Query().Get("token") != "" {
			return u.Query().Get("token")
		}
	}
	f.T.Fatalf("no token in %s", last.Text)
	return ""
}

func (f *fixture) preview(token string) apitest.Answer {
	f.T.Helper()
	return f.Call(http.MethodGet, "/invitations:preview?token="+url.QueryEscape(token), nil)
}

// told is the only notification somebody has of a kind, and what it says of its
// invitation.
func (f *fixture) told(who *api.Person, kind string) (models.Notification, map[string]any) {
	f.T.Helper()
	list := who.Call(http.MethodGet, "/me/notifications?kind="+kind, nil).Read[models.NotificationList](http.StatusOK)
	if len(list.Items) != 1 {
		f.T.Fatalf("%d notifications of %s, want 1: %+v", len(list.Items), kind, list.Items)
	}
	var payload map[string]any
	err := json.Unmarshal(list.Items[0].Payload, &payload)
	if err != nil {
		f.T.Fatal(err)
	}
	return list.Items[0], payload
}

// wantOver checks that the notification of an invitation is read, and says how
// it ended.
func (f *fixture) wantOver(who *api.Person, status string) {
	f.T.Helper()
	n, payload := f.told(who, f.kind.NotificationKind())
	if n.ReadAt == nil || payload["status"] != status {
		f.T.Errorf("notification = %+v, want it read and %s", n, status)
	}
}

func (f *fixture) seesTheOwner(who *api.Person) bool {
	f.T.Helper()
	return who.Call(http.MethodGet, "/profiles/by-handle/inv-owner", nil).Status == http.StatusOK
}

func TestInvitingSomebody(t *testing.T) {
	everywhere(t, func(f *fixture) {
		t := f.T
		ana := f.Person("ana@example.com")
		if f.seesTheOwner(ana) {
			t.Error("a stranger sees a private profile")
		}
		made := f.invite("ANA@example.com", models.InvitationRoleAdmin).Read[models.Invitation](http.StatusCreated)
		if made.Email != "ana@example.com" || made.Status != models.InvitationStatusPending || made.TargetKind != f.kind {
			t.Errorf("made = %+v", made)
		}
		f.invite("ana@example.com", models.InvitationRoleMember).Problem(http.StatusConflict, "invitation-already-pending")

		n, payload := f.told(ana, f.kind.NotificationKind())
		if n.Category != models.NotificationCategoryAction || n.ReadAt != nil || n.ReferenceID == nil || *n.ReferenceID != made.ID ||
			payload["target_name"] != f.name || payload["target_pfp_url"] != logo || payload["status"] != "pending" {
			t.Errorf("notification = %+v, %v", n, payload)
		}

		// Whoever has the link sees what it's for, and the invited see who invites.
		token := f.token("ana@example.com", 1)
		shown := f.preview(token).Read[models.InvitationPreview](http.StatusOK)
		if shown.ID != made.ID || shown.TargetName != f.name || shown.TargetPfpURL == nil || *shown.TargetPfpURL != logo ||
			shown.Role != models.InvitationRoleAdmin || shown.InviterHandle == nil || *shown.InviterHandle != "inv-owner" {
			t.Errorf("preview = %+v", shown)
		}
		f.preview("bogus").Problem(http.StatusNotFound, "not-found")
		if !f.seesTheOwner(ana) {
			t.Error("the invited can't see who invites them")
		}

		// Sending it again makes another link.
		f.owner.Call(http.MethodPost, f.path+"/invitations/"+made.ID.String()+":resend", nil).Is(http.StatusOK)
		again := f.token("ana@example.com", 2)
		f.preview(token).Problem(http.StatusNotFound, "not-found")
		f.preview(again).Is(http.StatusOK)
	})
}

func TestDecliningAnInvitation(t *testing.T) {
	everywhere(t, func(f *fixture) {
		t := f.T
		ana := f.Person("ana@example.com")
		id := f.invite("ana@example.com", models.InvitationRoleAdmin).ID()
		declined := ana.Call(http.MethodPost, "/invitations/"+id+":decline", nil).Read[models.Invitation](http.StatusOK)
		if declined.Status != models.InvitationStatusDeclined || declined.RespondedAt == nil {
			t.Errorf("declined = %+v", declined)
		}
		f.wantOver(ana, "declined")
		f.told(f.owner, "invitation_declined")
		if f.seesTheOwner(ana) {
			t.Error("whoever declined still sees who invited them")
		}
		f.token("ana@example.com", 1) // and nobody got another email
		f.invite("ana@example.com", models.InvitationRoleAdmin).Is(http.StatusCreated)
	})
}

func TestAcceptingAnInvitation(t *testing.T) {
	everywhere(t, func(f *fixture) {
		t := f.T
		ana, bia := f.Person("ana@example.com"), f.Person("bia@example.com")
		byID := f.invite("ana@example.com", models.InvitationRoleAdmin).ID()
		accepted := ana.Call(http.MethodPost, "/invitations/"+byID+":accept", nil).Read[models.Invitation](http.StatusOK)
		if accepted.Status != models.InvitationStatusAccepted || accepted.AcceptedBy == nil || *accepted.AcceptedBy != ana.ID {
			t.Errorf("accepted = %+v", accepted)
		}
		f.told(f.owner, "invitation_accepted")

		f.invite("bia@example.com", models.InvitationRoleMember).Is(http.StatusCreated)
		bia.Call(http.MethodPost, "/invitations:accept-token", api.Object{"token": f.token("bia@example.com", 1)}).Is(http.StatusOK)

		roles := map[string]string{}
		for _, m := range f.owner.Call(http.MethodGet, f.path+"/members", nil).Read[struct {
			Items []struct{ Email, Role string }
		}](http.StatusOK).Items {
			roles[m.Email] = m.Role
		}
		if len(roles) != 3 || roles["ana@example.com"] != "admin" || roles["bia@example.com"] != "member" {
			t.Errorf("members = %v, want ana as admin and bia as member", roles)
		}
		if mail := f.Mail.All(t); len(mail) != 2 {
			t.Errorf("%d emails, want only the invitations", len(mail))
		}
	})
}

func TestRevokingAnInvitation(t *testing.T) {
	everywhere(t, func(f *fixture) {
		ana := f.Person("ana@example.com")
		id := f.invite("ana@example.com", models.InvitationRoleMember).ID()
		token := f.token("ana@example.com", 1)
		f.owner.Call(http.MethodDelete, f.path+"/invitations/"+id, nil).Is(http.StatusNoContent)
		f.preview(token).Problem(http.StatusNotFound, "not-found")
		f.wantOver(ana, "revoked")
	})
}

// Somebody without an account hears of the invitation once they prove their
// address, and only once. It expires like any other.
func TestInvitingSomebodyWithoutAnAccount(t *testing.T) {
	everywhere(t, func(f *fixture) {
		t := f.T
		const email = "future@example.com"
		id := f.invite(email, models.InvitationRoleMember).ID()
		f.token(email, 1)

		f.Register(t, email, api.Password, nil)
		f.Jobs.Work(t)
		mail := f.Mail.To(t, email)
		_, code, _ := strings.Cut(strings.Join(mail[len(mail)-1].Links(), " ")+" ", "token=")
		verify := f.Call(http.MethodPost, "/auth/verify-email", api.Object{"token": strings.Fields(code)[0]})
		verify.Is(http.StatusNoContent)
		actor := f.ActorByEmail(t, email, nil)
		future := &api.Person{Actor: actor, Client: f.As(f.Token(t, actor))}
		n, _ := f.told(future, f.kind.NotificationKind())
		if n.ReferenceID == nil || n.ReferenceID.String() != id {
			t.Errorf("notification = %+v, want it to be of the invitation", n)
		}
		// Any other time an address is proven.
		api.Must(t, "tell them again", f.Invitations.BackfillNotificationsForActor(t.Context(), actor.ID, email))
		f.told(future, f.kind.NotificationKind())

		f.Exec(`UPDATE invitations SET expires_at = NOW() - INTERVAL '1 hour' WHERE id = $1`, id)
		expired := func(when string) {
			t.Helper()
			list := f.owner.Call(http.MethodGet, f.path+"/invitations?status=expired", nil).Read[struct{ Items []models.Invitation }](http.StatusOK).Items
			if len(list) != 1 || list[0].Status != models.InvitationStatusExpired {
				t.Errorf("%s, the expired = %+v, want it", when, list)
			}
		}
		expired("before the job")
		f.RunJob(t, "cleanup_invitations")
		expired("after the job")
		f.wantOver(future, "expired")
	})
}

func TestAnOrgsMemberIsAlreadyInItsProjects(t *testing.T) {
	f := api.New(t)
	owner, member := f.Person("owner@example.com"), f.Person("ana@example.com")
	org := f.Org(owner, "invite-co")
	f.Join(api.OrgPath(org, ""), owner, member, models.InvitationRoleMember)
	owner.Call(http.MethodPost, api.ProjectPath(f.Project(owner, org, "orgscoped"), "/invitations"), api.Object{"email": member.Email, "role": "member"}).
		Problem(http.StatusBadRequest, "org-member-already-in-project")
}
