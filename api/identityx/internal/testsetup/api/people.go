package api

import (
	"net/http"
	"net/url"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/models"
	"lib/testing/apitest"
)

// Object is a JSON object.
type Object = apitest.Object

// Person has a verified account, and is signed in: their requests are theirs.
type Person struct {
	*models.Actor
	*apitest.Client

	Token string
}

// Person makes an account on the platform. It doesn't sign up, because hashing
// a password takes 70 ms: SignUp does, and gives them one.
func (f *API) Person(email string) *Person {
	f.T.Helper()
	return f.person(email, nil)
}

// User is a Person of a project's own.
func (f *API) User(project uuid.UUID, email string) *Person {
	f.T.Helper()
	return f.person(email, &project)
}

func (f *API) person(email string, project *uuid.UUID) *Person {
	f.T.Helper()
	actor, err := f.DB.RegisterActor(f.T.Context(), db.RegisterActorParams{
		ProjectID: project, AuthMethod: models.PasswordAuthMethod, PasswordHash: new("h"), Email: &email, Type: models.HumanActorType, VerifiedAt: new(time.Now()),
	})
	Must(f.T, "register "+email, err)
	return f.signedIn(actor)
}

// Account is a Person with Password, of a project's own when it isn't nil. It
// signs up and in as anybody does.
func (f *API) Account(email string, project *uuid.UUID) *Person {
	f.T.Helper()
	f.Register(f.T, email, Password, project)
	token := DecodeTokens(f.T, f.Login(f.T, email, Password, project), http.StatusOK).AccessToken
	return &Person{Actor: f.ActorByEmail(f.T, email, project), Client: f.As(token), Token: token}
}

// Mailed sends what waits to be sent, and gives the link and its token in the
// last email somebody got.
func (f *API) Mailed(email string) (link, token string) {
	f.T.Helper()
	f.Jobs.Work(f.T)
	got := f.Mail.To(f.T, email)
	if len(got) == 0 {
		f.T.Fatalf("%s got no email", email)
	}
	last := got[len(got)-1]
	for _, link := range last.Links() {
		u, err := url.Parse(link)
		if err == nil && u.Query().Has("token") {
			return link, u.Query().Get("token")
		}
	}
	f.T.Fatalf("no link with a token in %q: %s", last.Subject, last.Text)
	return "", ""
}

// AppOwner is who owns App.
func (f *API) AppOwner() *Person {
	f.T.Helper()
	owner, err := f.DB.GetActorByID(f.T.Context(), f.App.OwnerID)
	Must(f.T, "owner of the project", err)
	return f.signedIn(owner)
}

func (f *API) signedIn(actor *models.Actor) *Person {
	f.T.Helper()
	token := f.Token(f.T, actor)
	return &Person{Actor: actor, Client: f.As(token), Token: token}
}

// Org makes an organization of somebody's.
func (f *API) Org(owner *Person, slug string) *models.Organization {
	f.T.Helper()
	return new(owner.Call(http.MethodPost, "/organizations", Object{"name": slug, "slug": slug}).Read[models.Organization](http.StatusCreated))
}

// Project makes a project of somebody's, or of their organization when there is
// one.
func (f *API) Project(owner *Person, org *models.Organization, slug string) *models.Project {
	f.T.Helper()
	body := Object{"name": slug, "brand_slug": slug}
	if org != nil {
		body["organization_id"] = org.ID
	}
	return new(owner.Call(http.MethodPost, "/projects", body).Read[models.Project](http.StatusCreated))
}

// OrgPath and ProjectPath are their paths, with the rest of one after it.
func OrgPath(org *models.Organization, rest string) string {
	return "/organizations/" + org.ID.String() + rest
}

func ProjectPath(project *models.Project, rest string) string {
	return "/projects/" + project.ID.String() + rest
}

// Join invites somebody to an organization or a project, given by its path, and
// accepts for them.
func (f *API) Join(place string, owner, who *Person, role models.InvitationRole) {
	f.T.Helper()
	id := owner.Call(http.MethodPost, place+"/invitations", Object{"email": who.Email, "role": role}).ID()
	who.Call(http.MethodPost, "/invitations/"+id+":accept", nil).Is(http.StatusOK)
}

// Token signs an actor in, without a password.
func (f *API) Token(t *testing.T, actor *models.Actor) string {
	t.Helper()
	Must(t, "keys of its project", f.Keys.Rotate(t.Context()))
	out, err := f.Sessions.Tokens.Mint(t.Context(), actor)
	Must(t, "sign in", err)
	return out.AccessToken
}

// NextSecond waits until a new token is younger than what just ended the old
// ones: a token's time holds whole seconds.
func NextSecond() {
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(1050 * time.Millisecond)))
}

// Exec runs SQL, for what no request can do.
func (f *API) Exec(sql string, args ...any) {
	f.T.Helper()
	f.Database.Exec(f.T, sql, args...)
}
