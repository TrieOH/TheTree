package moderation_test

import (
	"time"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/testclient"
	"github.com/TrieOH/ts/kit/types"
)

// Coming back after a ban, with another account.

// Every email known of who was banned stays out, also once the account is
// deleted. A stranger hears no more than that the email is taken.
func (s *Moderation) TestSigningUpAgain() {
	google := s.WithGoogle(s.Config())
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.GoogleLogin(shop)
	s.Seed.VerifiedDomain(shop, "shop.example.com") // its emails link to it
	bad := s.Seed.User("earlier", shop)
	google.As("g-bad", "google@example.com")
	problem := bad.LinkGoogle()
	s.NoProblem(problem)
	s.changeEmail(bad, "bad@example.com")
	s.DB.TimePasses(s, day) // the change ended their session
	bad.Client = s.sessionOf("bad@example.com", shop)
	s.banAndDelete(bad, shop, owner)

	for _, email := range []types.Email{"bad@example.com", "BAD@Example.com", "earlier@example.com", "google@example.com"} {
		problem = s.signUp(email, shop)
		s.IsProblem(problem, errs.ErrEmailTakenForScope)
	}
	// Nor can the project's own servers make the account.
	body := models.CreateActorInput{AuthMethod: models.PasswordAuthMethod, Type: models.HumanActorType, Email: new(types.Email("bad@example.com"))}
	_, problem = owner.CreateActor(shop.ID, body)
	s.IsProblem(problem, errs.ErrEmailTakenForScope)
	// Only hashes are kept of somebody deleted.
	s.Equal(s.DB.Count(s, `ban_identities WHERE hash LIKE '%@%' OR hash LIKE '%g-bad%'`), 0)

	// The admins still find whose ban it is, and can lift it.
	bans, problem := owner.ListProjectUserBans(shop.ID, client.ListProjectUserBansParams{Email: new("Bad@example.com")})
	s.NoProblem(problem)
	s.Equal(len(bans), 1)
	s.Equal(bans[0].ActorID, &bad.ID)
	bans, problem = owner.ListProjectUserBans(shop.ID, client.ListProjectUserBansParams{Email: new("nobody@example.com")})
	s.NoProblem(problem)
	s.Equal(len(bans), 0)
	s.Jobs.Work(s)
	s.Mail.Clean(s)
	problem = owner.UnbanProjectUser(shop.ID, bad.ID)
	s.NoProblem(problem)
	s.Jobs.Work(s)
	s.Mail.Empty(s) // there's no address left to write to
	s.Equal(s.DB.Count(s, `ban_identities`), 0)
	problem = s.signUp("bad@example.com", shop)
	s.NoProblem(problem)
}

// A provider proves who they are, so they are told of the ban.
func (s *Moderation) TestSigningUpWithGoogle() {
	google := s.WithGoogle(s.Config())
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.GoogleLogin(shop)
	bad, friend := s.Seed.User("bad", shop), s.Seed.User("friend", shop)
	google.As("g-bad", "bad@example.com")
	problem := bad.LinkGoogle()
	s.NoProblem(problem)
	s.banAndDelete(bad, shop, owner)

	google.As("g-bad", "fresh@example.com")
	_, problem = s.SignInWithGoogle(shop)
	s.IsProblem(problem, banned)
	google.As("g-new", "Bad@example.com")
	_, problem = s.SignInWithGoogle(shop)
	s.IsProblem(problem, banned)
	google.AsUnverified("g-liar", "bad@example.com")
	_, problem = s.SignInWithGoogle(shop)
	s.IsProblem(problem, errs.ErrOAuthEmailUnverified)
	// Nor through the account of a friend.
	google.As("g-bad", "friend@example.com")
	_, problem = s.SignInWithGoogle(shop)
	s.IsProblem(problem, banned)
	problem = friend.LinkGoogle()
	s.IsProblem(problem, banned)
}

// The links of an email change work without a session.
func (s *Moderation) TestChangingTheEmailDuringABan() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	s.Seed.VerifiedDomain(shop, "shop.example.com") // its emails link to it
	bad, friend := s.Seed.User("earlier", shop), s.Seed.User("friend", shop)
	s.changeEmail(bad, "bad@example.com")
	// A friend takes the address they had, and they ask for another one.
	s.askForEmail(friend, "earlier@example.com")
	s.DB.TimePasses(s, time.Hour) // the change ended their session
	bad.Client = s.sessionOf("bad@example.com", shop)
	s.askForEmail(bad, "later@example.com")
	_, problem := owner.BanProjectUser(shop.ID, bad.ID, why)
	s.NoProblem(problem)

	confirm := models.ConfirmEmailChangeInput{Token: s.TokenSentTo("later@example.com")}
	_, problem = s.Nobody().PostConfirmEmailChange(confirm)
	s.IsProblem(problem, errs.ErrInvalidEmailChangeToken)
	confirm = models.ConfirmEmailChangeInput{Token: s.TokenSentTo("friend@example.com")}
	_, problem = s.Nobody().PostConfirmEmailChange(confirm)
	s.NoProblem(problem)
	confirm = models.ConfirmEmailChangeInput{Token: s.TokenSentTo("earlier@example.com")}
	_, problem = s.Nobody().PostConfirmEmailChange(confirm)
	s.IsProblem(problem, errs.ErrEmailTakenForScope)
}

// banAndDelete bans somebody who is leaving, and deletes their account.
func (s *Moderation) banAndDelete(who *identityxtest.Person, project models.Project, owner *identityxtest.Person) {
	s.Helper()
	problem := who.PostDeactivate(client.DeactivateAccountRequest{})
	s.NoProblem(problem)
	_, problem = owner.BanProjectUser(project.ID, who.ID, why)
	s.NoProblem(problem)
	s.DB.TimePasses(s, 31*day)
	s.RunJob("purge_deactivated_actors")
	_, problem = owner.GetActor(project.ID, who.ID)
	s.IsProblem(problem, errs.ErrActorNotFound)
}

func (s *Moderation) signUp(email types.Email, project models.Project) *testclient.Problem {
	s.Helper()
	register := models.IDXRegisterInput{Email: email, Password: identityxtest.Password}
	return s.Nobody().PostRegister(register, client.PostRegisterParams{ProjectID: &project.ID})
}

// sessionOf signs in the account of an email.
func (s *Moderation) sessionOf(email types.Email, project models.Project) *client.Client {
	s.Helper()
	login := models.IDXLoginInput{Email: email, Password: identityxtest.Password}
	tokens, problem := s.Nobody().PostLogin(login, client.PostLoginParams{ProjectID: &project.ID})
	s.NoProblem(problem)
	return s.SignedIn(tokens)
}

// askForEmail asks for a change of email, which both addresses have to confirm.
func (s *Moderation) askForEmail(who *identityxtest.Person, email types.Email) {
	s.Helper()
	body := models.ChangeEmailInput{NewEmail: email}
	problem := who.PostChangeEmail(body)
	s.NoProblem(problem)
}

// changeEmail changes the email of somebody who still has their first one.
func (s *Moderation) changeEmail(who *identityxtest.Person, email types.Email) {
	s.Helper()
	s.askForEmail(who, email)
	for _, address := range []string{who.Name + "@example.com", string(email)} {
		confirm := models.ConfirmEmailChangeInput{Token: s.TokenSentTo(address)}
		_, problem := s.Nobody().PostConfirmEmailChange(confirm)
		s.NoProblem(problem)
	}
}
