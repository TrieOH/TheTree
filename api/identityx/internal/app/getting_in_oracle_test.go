package app

// Oracle: getting in.
//
// Owns who can get into an account: signing up, proving an email, passwords
// and their resets, Google and GitHub, email changes, closing an account and
// coming back, bans, and closed projects. It makes up long histories of those
// over IdentityX itself, an organization's project and a personal one, calls
// the real operations over a real database, and compares the answer, then
// everything stored about who can get in, and then every session ever given,
// with a model that applies the laws the simple way.
//
// Laws (approved by Sophia Hoffmann, MintzyG, 2026-12-26). A scope is
// IdentityX itself or one project:
//
//  G1  One account per email. A scope never has two people's accounts with
//      the same email, however they signed up.
//
//  G2  Only your own keys open it. An account opens with its password, or
//      with a provider account linked to it. A provider that vouches for the
//      account's email can also link itself by signing in. An email it
//      doesn't vouch for is never used, for a new account either.
//
//  G3  Proving the email takes it over. When nobody had proven an account's
//      email, signing in with a provider that vouches for it, or resetting
//      the password by email, removes every earlier way in: the password,
//      the linked accounts and the sessions.
//
//  G4  Old keys die. A replaced password, an unlinked provider, and a used
//      or expired link never work again. Changing the email also kills the
//      links sent to the old one.
//
//  G5  Changes end sessions. Changing or resetting the password, changing
//      the email, closing the account and being banned end every session from
//      before.
//
//  G6  An email change needs both sides. The email moves only once the old
//      and the new address confirmed, and only if the new one is free.
//
//  G7  Never locked out by accident. The last way in can't be unlinked.
//
//  G8  Closing can be undone for 30 days. Signing in brings the account and
//      its paused projects back. After that it is refused like a wrong
//      password.
//
//  G9  Banned means out. No way in works, nor does a new account with an
//      email or a provider account known to be theirs. It's for that scope
//      only, and ends when the ban is lifted. An email that a linked provider
//      doesn't vouch for isn't known to be theirs; their account's own is,
//      even unproven.
//
//  G10 A closed project lets nobody in: no sign-ups and no sign-ins. Whoever
//      proves their account can still take their data and close it.
//
//  G11 A refusal gives nothing away. Without proof, signing in and asking
//      for a link don't tell whether an account exists, or who is banned.
//
//  G12 No means no. A refused request changes nothing.
//
// Model. Emails, passwords and provider accounts are numbers from small
// pools. It holds each account's keys, and every session, link and ban ever
// made, with the step they were made in.
//
// Limits (what this oracle does not check, and why):
//   - The link that verifies an email keeps the password and the linked
//     accounts: it is normally whoever just signed up, and nothing tells when
//     it isn't.
//   - Requests go one at a time: two at once aren't modelled.
//   - The limits on users and on login attempts, and legal deadlines, are
//     other topics. A project closed for its agreement is only "late" here.
//   - Tokens have their own oracle (features/sessions): here a session only
//     works or doesn't.
//   - The gates in front of the operations, like the one that asks for a
//     first password, belong to the routes.
//   - Time passes by aging rows, not by waiting.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/gen/problems"
	"IdentityX/internal/features/actors"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/emails"
	"IdentityX/internal/features/invitations"
	"IdentityX/internal/features/moderation"
	"IdentityX/internal/features/oauth_providers"
	"IdentityX/internal/features/sessions"
	"IdentityX/internal/jobs"
	"IdentityX/internal/rules/signin"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/ops"
	"IdentityX/models"
	"lib/crypto"
	"lib/oauth"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/TrieOH/ts/kit/types"
	"github.com/jackc/pgx/v5"
	"github.com/ovechkin-dm/mockio/v2/mock"
	"pgregory.net/rapid"
	"resty.dev/v3"
)

// ── Model ────────────────────────────────────────────────────────────────

const (
	pool = 4 // how many emails, and accounts at each provider, there are
	// passwords go from 1: an account with 0 has none.
	passwords = 3
)

var providers = []string{"google", "github"}

// key is an account at a provider.
type key struct {
	provider string
	n        int
}

// realm is IdentityX itself, or a project: a scope of the laws.
type realm struct {
	name         string
	id           *uuid.UUID
	owner        *person // of a personal project
	banned, late bool
	gone         bool
	off          map[string]bool // providers that take nobody new
	since        int             // sessions from before this step never work again
}

func (r *realm) blocked() bool { return r.banned || r.owner != nil && r.owner.ban != nil }

// paused is a project that isn't there: its owner's account is closed.
func (r *realm) paused() bool { return r.gone || r.owner != nil && r.owner.closed }

// closed is why nobody gets into the project (G10), if so.
func (r *realm) closed() string {
	switch {
	case r.blocked():
		return "project-banned"
	case r.late:
		return "project-agreement-overdue"
	}
	return ""
}

// person is an account.
type person struct {
	name     string
	id       uuid.UUID
	in       *realm
	email    int
	before   []int // the emails it had
	proven   bool
	password int
	links    map[string]link // by provider
	closed   bool
	over     bool // closed for more than 30 days
	erased   bool
	ban      *ban
	since    int
	change   *change
}

// link is a linked provider account, and its email if the provider vouched
// for it, or else nobody's.
type link struct{ n, email int }

const nobodys = -1

// refusal is why the account doesn't open for somebody with a key to it.
func (p *person) refusal() string {
	switch {
	case p.over:
		return "invalid-credentials"
	case p.ban != nil:
		return "account-banned"
	}
	return p.in.closed()
}

// ban keeps out what was known of a person.
type ban struct {
	in     *realm
	id     uuid.UUID
	of     *person
	emails map[int]bool
	keys   map[key]bool
	lifted bool
}

func (b *ban) learn(p *person) {
	b.emails[p.email] = true
	for _, e := range p.before {
		b.emails[e] = true
	}
	for provider, l := range p.links {
		b.keys[key{provider, l.n}] = true
		if l.email != nobodys {
			b.emails[l.email] = true
		}
	}
}

type session struct {
	of              *person
	access, refresh string
	at              int
	ended           bool
}

func (s *session) works() bool {
	return !s.ended && s.at >= s.of.since && s.at >= s.of.in.since && s.of.ban == nil && !s.of.in.blocked()
}

// dataAccess is what a closed project's user gets instead of a session.
type dataAccess struct {
	of    *person
	token string
	at    int
}

func (d *dataAccess) works() bool {
	return !d.of.erased && !d.of.closed && d.of.ban == nil && d.at >= d.of.since
}

// mail is a link sent by email, to verify it or to reset the password.
type mail struct {
	of                  *person
	reset               bool
	token               string
	used, expired, dead bool
}

// change is an email change that waits for its two sides, the old and the
// new.
type change struct {
	of        *person
	to        int
	tokens    [2]string
	confirmed [2]bool
	over      bool
}

type world struct {
	realms   []*realm
	people   []*person
	bans     []*ban
	sessions []*session
	data     []*dataAccess
	mails    []*mail
	changes  []*change
}

func (m *world) byEmail(in *realm, email int) *person {
	for _, p := range m.people {
		if p.in == in && p.email == email {
			return p
		}
	}
	return nil
}

func (m *world) byKey(in *realm, k key) *person {
	for _, p := range m.people {
		if l, ok := p.links[k.provider]; ok && p.in == in && l.n == k.n {
			return p
		}
	}
	return nil
}

func (m *world) emailBarred(in *realm, email int) bool {
	return slices.ContainsFunc(m.bans, func(b *ban) bool { return b.in == in && !b.lifted && b.emails[email] })
}

func (m *world) keyBarred(in *realm, k key) bool {
	return slices.ContainsFunc(m.bans, func(b *ban) bool { return b.in == in && !b.lifted && b.keys[k] })
}

// takeOver leaves an account without any earlier way in (G3).
func (p *person) takeOver(step int) {
	p.proven, p.password, p.links, p.since = true, 0, map[string]link{}, step
}

// ── Driver ───────────────────────────────────────────────────────────────

// house is the operations every history calls. Each history has its own
// projects and emails.
type house struct {
	*testsetup.World

	clock  *testdb.Clock
	offset time.Duration // how far the clock is ahead, whole seconds

	provider   *fakeProvider
	authn      *authn.Operations
	oauth      *oauth_providers.Operations
	actors     *actors.Operations
	moderation *moderation.Operations
	keys       *api_keys.Operations
	action     *sessions.ActionTokenManager
	sessions   httpserver.Authenticators
	renewals   *sessions.Operations
	openData   dataAccessAuthenticator
	eraser     *jobs.Eraser

	lateNow map[uuid.UUID]bool // projects late with the agreement
	admin   *models.Actor      // of the platform, and of every project
	org     *models.Organization

	hashes map[string]int // which password a hash is of
	tally  map[string]*[2]int
}

func (w *house) now() time.Time { return time.Now().Add(w.offset) }

func newHouse(t *testing.T) *house {
	t.Helper()
	w := &house{lateNow: map[uuid.UUID]bool{}, hashes: map[string]int{}, tally: map[string]*[2]int{}}
	w.World, w.clock = testsetup.At(t, time.Now())
	ctrl := mock.NewMockController(t)
	agreement := mock.Mock[signin.ProjectChecker](ctrl)
	_ = mock.When(agreement.ProjectClosed(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenAnswer(func(args []any) []any {
		return []any{w.lateNow[args[1].(uuid.UUID)], nil}
	})
	action := sessions.NewActionTokenManager(w.DB, []byte("test-hmac-secret-32-bytes-long!!"),
		sessions.ActionTokenConfig{VerifyTTL: 24 * time.Hour, ResetTTL: 24 * time.Hour}, sessions.WithActionTokenClock(w.now))
	signIn := signin.New(signin.Deps{Projects: agreement, DB: w.DB, Hasher: testsetup.Hasher})
	gate := sessions.NewGate(signIn, action)
	manager := sessions.NewManager(w.DB, sessions.Config{Issuer: "https://idx.test", AccessTTL: 24 * time.Hour, RefreshTTL: 48 * time.Hour, Vault: testsetup.Vault},
		sessions.WithClock(w.now), sessions.WithSessionGate(gate))
	legal, sender := ops.Legal(w.World), emails.NewSender(action, "https://idx.test", "IdentityX", w.Queue)
	invites := invitations.New(invitations.Deps{Members: ops.Members(w.World), DB: w.DB, Authz: w.Authz, Audit: w.Audit, Queue: w.Queue})
	keys := api_keys.New(api_keys.Deps{HmacSecret: []byte("k"), DB: w.DB, Authz: w.Authz, Audit: w.Audit})
	w.keys, w.action = keys, action
	w.provider = newFakeProvider(t)
	w.authn = authn.New(authn.Deps{
		DB: w.DB, Tokens: manager, ActionTokens: action, EmailSender: sender, Legal: legal, Gate: gate, SignIn: signIn, Invitations: invites, Audit: w.Audit,
		Now: w.now, DisableLoginLimit: true,
	})
	w.oauth = oauth_providers.New(oauth_providers.Deps{
		DB: w.DB, Authz: w.Authz, Tokens: manager, Gate: gate, SignIn: signIn, Invitations: invites, Audit: w.Audit,
		Client: resty.New(), Meta: w.provider.meta(), Vault: testsetup.Vault,
		PlatformCreds: map[string]oauth.Credentials{"google": {ClientID: "g", ClientSecret: "s"}, "github": {ClientID: "h", ClientSecret: "s"}},
	})
	w.actors = actors.New(actors.Deps{DB: w.DB, Authz: w.Authz, Audit: w.Audit, SignIn: signIn})
	w.moderation = moderation.New(moderation.Deps{
		DB: w.DB, Authz: w.Authz, Hasher: testsetup.Hasher, Transfers: ops.Transfers(w.World, legal), Invitations: invites,
		Audit: w.Audit, Queue: w.Queue, AppName: "IdentityX",
	})
	w.renewals = sessions.New(sessions.Deps{DB: w.DB, Tokens: manager, Legal: legal, Audit: w.Audit, Now: w.now})
	w.sessions = authenticators(manager, keys)
	w.openData = dataAccessOpener(action, manager, w.DB)
	w.eraser = jobs.NewEraser(jobs.Deps{DB: w.DB, Audit: w.Audit, Hasher: testsetup.Hasher, Queue: w.Queue})

	w.SigningKey(nil)
	w.admin = w.Actor("admin@trieoh.com", testsetup.Verified)
	w.PlatformRole(w.admin, models.PlatformRoleAdmin)
	w.org = w.Org(w.Actor("owner@trieoh.com", testsetup.Verified), "org")
	return w
}

type entry struct {
	*house

	m     world
	story int
	step  int
	joins int // accounts made
}

func (h *entry) address(email int) types.Email {
	return types.Email(fmt.Sprintf("e%d@s%d.test", email, h.story))
}

func secret(password int) types.Password {
	return types.Password(fmt.Sprintf("Passw0rd-%d!", password))
}

// whatever is a refusal whose reason no law gives.
const whatever = "whatever"

var problemOf = problems.Mapper(Problem)

// do makes a request that the laws answer with want: a problem, or "" when
// they allow it. It reports whether it was done.
func (h *entry) do(t *rapid.T, name, what, want string, request func(ctx context.Context) error) bool {
	t.Helper()
	h.step++
	h.offset += 2 * time.Second
	h.clock.Set(h.now())
	err := request(context.Background())
	got := ""
	if err != nil {
		p := problemOf(err)
		if p.Status >= http.StatusInternalServerError {
			t.Fatalf("%s %s: it broke: %v", name, what, err)
		}
		got = p.Type
	}
	t.Logf("%d. %s %s: %s", h.step, name, what, got)
	if h.tally[name] == nil {
		h.tally[name] = &[2]int{}
	}
	switch {
	case want == whatever && got == "":
		t.Fatalf("%s %s: done, and the laws refuse it", name, what)
	case want != whatever && got != want:
		t.Fatalf("%s %s: answered %q, and the laws say %q (%v)", name, what, got, want, err)
	case got == "":
		h.tally[name][0]++
	default:
		h.tally[name][1]++
	}
	return got == ""
}

// opened is a session that p got, which has to be p's (G2).
func (h *entry) opened(t *rapid.T, p *person, out *models.UserTokensOutput) {
	t.Helper()
	ctx, err := h.sessions.JWT(context.Background(), out.AccessToken)
	if err != nil {
		t.Fatalf("a new session of %s doesn't work: %v", p.name, err)
	}
	me := testsetup.Caller(ctx)
	if me.Sub.ID != p.id {
		t.Fatalf("G2: a key of %s opened another account, %v", p.name, me.Sub.ID)
	}
	if has := p.password != 0; me.HasPassword != has || out.HasPassword != has {
		t.Fatalf("%s is told they have a password: %v and %v, want %v", p.name, me.HasPassword, out.HasPassword, has)
	}
	h.m.sessions = append(h.m.sessions, &session{of: p, access: out.AccessToken, refresh: out.RefreshToken, at: h.step})
}

// refused keeps the data access token of a refusal. Whoever proved an account
// of a closed project gets one, and nobody else (G10).
func (h *entry) refused(t *rapid.T, p *person, err error) {
	t.Helper()
	token := ""
	if e, ok := errors.AsType[*errs.ProjectBannedError](err); ok {
		token = e.DataAccessToken
	}
	if e, ok := errors.AsType[*errs.ProjectAgreementOverdueError](err); ok {
		token = e.DataAccessToken
	}
	proved := p != nil && p.refusal() != "" && p.refusal() == p.in.closed()
	if proved != (token != "") {
		t.Fatalf("G10: refused with a data access token: %v, want %v (%v)", token != "", proved, err)
	}
	if proved {
		h.m.data = append(h.m.data, &dataAccess{of: p, token: token, at: h.step})
	}
}

// joined adds the account that was just made.
func (h *entry) joined(t *rapid.T, p *person) {
	t.Helper()
	actor, err := h.DB.GetActorByEmail(context.Background(), db.GetActorByEmailParams{Email: string(h.address(p.email)), ProjectID: p.in.id})
	if err != nil {
		t.Fatalf("the new account isn't there: %v", err)
	}
	h.joins++
	p.id, p.name = actor.ID, fmt.Sprintf("p%d", h.joins)
	if p.links == nil {
		p.links = map[string]link{}
	}
	h.m.people = append(h.m.people, p)
}

// post collects the links that were emailed, which have to be p's: one to
// verify its email, one to reset its password, or none.
func (h *entry) post(t *rapid.T, p *person, want bool, reset bool) {
	t.Helper()
	sent := testsetup.Args[models.AuthEmail](t, h.Jobs.Take(), "auth_email.send")
	if !want {
		if len(sent) != 0 {
			t.Fatalf("sent %d emails, want none", len(sent))
		}
		return
	}
	kind := models.VerifyEmailTemplateKind
	if reset {
		kind = models.ResetEmailTemplateKind
	}
	if len(sent) != 1 || sent[0].ToEmail != string(h.address(p.email)) || sent[0].TemplateKind != string(kind) {
		t.Fatalf("sent %+v, want one %s to %s", sent, kind, h.address(p.email))
	}
	h.m.mails = append(h.m.mails, &mail{of: p, reset: reset, token: sent[0].Token})
}

// ── Requests ─────────────────────────────────────────────────────────────

// A step never skips once it drew something: rapid ends a history that does
// it a few times, and most would be over before anything happened.

// oneOf is mostly one of all for which likely holds, and sometimes any. It is
// the zero T when there is none.
func oneOf[T any](t *rapid.T, label string, all []T, likely func(T) bool) (none T) {
	if len(all) == 0 {
		return none
	}
	var some []int
	for i, x := range all {
		if likely(x) {
			some = append(some, i)
		}
	}
	if len(some) == 0 || rapid.IntRange(0, 5).Draw(t, label+"Any") == 0 {
		return all[rapid.IntRange(0, len(all)-1).Draw(t, label)]
	}
	return all[rapid.SampledFrom(some).Draw(t, label)]
}

func chance(t *rapid.T, label string, oneIn int) bool {
	return rapid.IntRange(1, oneIn).Draw(t, label) == oneIn
}

func number(t *rapid.T, label string) int { return rapid.IntRange(0, pool-1).Draw(t, label) }

func aPassword(t *rapid.T, label string) int { return rapid.IntRange(1, passwords).Draw(t, label) }

func (h *entry) somewhere(t *rapid.T) *realm {
	return h.m.realms[rapid.IntRange(0, len(h.m.realms)-1).Draw(t, "in")]
}

func (h *entry) somebody(t *rapid.T, likely func(*person) bool) *person {
	return oneOf(t, "who", h.m.people, likely)
}

func anybody(*person) bool { return true }

// aSession is mostly one that works, of somebody likely. When there is none it
// is mostly nil: a request that could only be refused teaches little.
func (h *entry) aSession(t *rapid.T, likely func(*person) bool) *session {
	fits := func(s *session) bool { return s.works() && likely(s.of) }
	if !slices.ContainsFunc(h.m.sessions, fits) && !chance(t, "anyway", 4) {
		return nil
	}
	return oneOf(t, "session", h.m.sessions, func(s *session) bool { return s.works() && likely(s.of) })
}

// as makes a request with a session. One that doesn't work is refused before
// anything else.
func (h *entry) as(t *rapid.T, s *session, name, what, want string, request func(ctx context.Context, me *models.Identity) error) bool {
	t.Helper()
	if !s.works() {
		want = "token-revoked"
	}
	return h.do(t, name, s.of.name+" "+what, want, func(ctx context.Context) error {
		ctx, err := h.sessions.JWT(ctx, s.access)
		if err != nil {
			return err
		}
		return request(ctx, testsetup.Caller(ctx))
	})
}

func (h *entry) signUp(t *rapid.T) {
	in := h.somewhere(t)
	if len(h.m.people) >= 9 {
		return
	}
	h.join(t, in, number(t, "email"), aPassword(t, "password"))
}

func (h *entry) join(t *rapid.T, in *realm, email, password int) {
	want := ""
	switch {
	case in.paused():
		want = "not-found"
	case in.closed() != "":
		want = in.closed()
	case h.m.byEmail(in, email) != nil || h.m.emailBarred(in, email): // G1, G9, G11
		want = "email-taken-for-scope"
	}
	var err error
	done := h.do(t, "signUp", fmt.Sprintf("e%d in %s with password %d", email, in.name, password), want, func(ctx context.Context) error {
		err = h.authn.PostRegister(ctx, models.IDXRegisterInput{Email: h.address(email), Password: secret(password), ProjectID: in.id})
		return err
	})
	if !done {
		h.refused(t, nil, err)
		h.post(t, nil, false, false)
		return
	}
	p := &person{in: in, email: email, password: password}
	h.joined(t, p)
	h.post(t, p, true, false)
}

func (h *entry) signIn(t *rapid.T) {
	p := h.somebody(t, func(p *person) bool { return p.password != 0 })
	if p == nil || chance(t, "stranger", 8) {
		h.enter(t, h.somewhere(t), number(t, "email"), aPassword(t, "password"))
		return
	}
	password := p.password
	if password == 0 || chance(t, "wrong", 5) {
		password = aPassword(t, "password")
	}
	h.enter(t, p.in, p.email, password)
}

func (h *entry) enter(t *rapid.T, in *realm, email, password int) {
	p, want := h.m.byEmail(in, email), "invalid-credentials"
	right := p != nil && p.password == password
	switch {
	case in.paused():
		want, right = "not-found", false
	case right:
		want = p.refusal()
	}
	var out *models.UserTokensOutput
	var err error
	done := h.do(t, "signIn", fmt.Sprintf("e%d in %s with password %d", email, in.name, password), want, func(ctx context.Context) error {
		out, err = h.authn.PostLogin(ctx, models.IDXLoginInput{Email: h.address(email), Password: secret(password), ProjectID: in.id})
		return err
	})
	if done {
		p.closed = false
		h.opened(t, p, out)
		return
	}
	if !right {
		p = nil
	}
	h.refused(t, p, err)
}

// atProvider is who the provider says is signing in: an account of its own,
// the email it has, and whether the provider vouches for that.
type atProvider struct {
	key

	email   int
	vouched bool
}

func (a atProvider) link() link {
	if !a.vouched {
		return link{a.n, nobodys}
	}
	return link{a.n, a.email}
}

func (a atProvider) String() string {
	return fmt.Sprintf("%s:%d (e%d, vouched=%v)", a.provider, a.n, a.email, a.vouched)
}

// there makes the provider say so.
func (h *entry) there(a atProvider) {
	h.provider.as(h.subject(a.key), string(h.address(a.email)))
	if !a.vouched {
		h.provider.asUnverified(h.subject(a.key), string(h.address(a.email)))
	}
}

// subject is the provider's ID of an account. Providers number their accounts
// on their own, so the same one is somebody else's at another.
func (h *entry) subject(k key) string { return fmt.Sprintf("%d-%d", h.story, k.n) }

func someProviderAccount(t *rapid.T) atProvider {
	a := atProvider{key: key{rapid.SampledFrom(providers).Draw(t, "provider"), number(t, "n")}, vouched: !chance(t, "unvouched", 5)}
	a.email = a.n
	if chance(t, "otherEmail", 3) {
		a.email = number(t, "email")
	}
	return a
}

func (h *entry) providerSignIn(t *rapid.T) {
	a, in := someProviderAccount(t), h.somewhere(t)
	// Mostly somebody who has something to do with an account.
	p := h.somebody(t, func(p *person) bool { return !p.proven || len(p.links) > 0 })
	switch rapid.IntRange(0, 5).Draw(t, "how") {
	case 0:
	case 1, 2, 3:
		if p != nil {
			if l, ok := p.links[a.provider]; ok {
				in, a.n = p.in, l.n
			}
		}
	default:
		if p != nil {
			in, a.email = p.in, p.email
		}
	}
	raw := h.enterWith(t, in, a)
	if raw != "" && chance(t, "again", 6) { // G4
		h.do(t, "providerReplay", a.String()+" in "+in.name, whatever, func(ctx context.Context) error {
			_, err := h.oauth.GetOAuthCallback(ctx, a.provider, "c", stateOf(t, raw))
			return err
		})
	}
}

// provided is what a provider sign-in finds: the account it opens, whether
// that takes linking the provider to it, and why it is refused.
func (h *entry) provided(in *realm, a atProvider) (p *person, links bool, want string) {
	if p = h.m.byKey(in, a.key); p != nil {
		return p, false, p.refusal()
	}
	if in.off[a.provider] {
		return nil, false, "provider-disabled"
	}
	if !a.vouched {
		return nil, false, "oauth-email-unverified"
	}
	p = h.m.byEmail(in, a.email)
	switch {
	case p != nil && p.refusal() != "":
		return p, false, p.refusal()
	case p == nil && in.closed() != "":
		return nil, false, in.closed()
	case h.m.keyBarred(in, a.key), p == nil && h.m.emailBarred(in, a.email):
		return nil, false, "account-banned"
	}
	if p != nil && p.proven {
		if _, has := p.links[a.provider]; has {
			return nil, false, "provider-already-linked"
		}
	}
	return p, true, ""
}

// enterWith signs in with a provider. It gives the URL that started it, once
// that was used.
func (h *entry) enterWith(t *rapid.T, in *realm, a atProvider) (raw string) {
	want := ""
	if in.paused() {
		want = "not-found"
	}
	if !h.do(t, "startProvider", a.provider+" in "+in.name, want, func(ctx context.Context) (err error) {
		raw, err = h.oauth.GetOAuthConnect(ctx, a.provider, in.id)
		return err
	}) {
		return ""
	}
	p, links, want := h.provided(in, a)
	h.there(a)
	if chance(t, "wrongly", 5) { // G4
		h.finishWrongly(t, a, raw)
		return ""
	}
	var out *models.UserTokensOutput
	var err error
	done := h.do(t, "providerSignIn", a.String()+" in "+in.name, want, func(ctx context.Context) error {
		out, err = h.oauth.GetOAuthCallback(ctx, a.provider, "c", stateOf(t, raw))
		return err
	})
	if !done {
		h.refused(t, p, err)
		return raw
	}
	switch {
	case p == nil:
		p = &person{in: in, email: a.email, proven: true, links: map[string]link{a.provider: a.link()}}
		h.joined(t, p)
	case links:
		if !p.proven {
			p.takeOver(h.step) // G3
		}
		p.links[a.provider] = a.link()
	}
	p.closed = false
	h.opened(t, p, out)
	return raw
}

// finishWrongly takes what a provider sign-in started, and finishes it at the
// other provider, too late, or as a link to somebody's account.
func (h *entry) finishWrongly(t *rapid.T, a atProvider, raw string) {
	at := a.provider
	switch rapid.IntRange(0, 2).Draw(t, "how") {
	case 0:
		at = theOther(a.provider)
	case 1:
		h.tooLate()
	default:
		if s := h.aSession(t, anybody); s != nil {
			h.as(t, s, "signInWrongly", a.String()+" as a link", whatever, func(ctx context.Context, me *models.Identity) error {
				_, err := h.oauth.PostIdentityLinkCallback(ctx, me, a.provider, "c", stateOf(t, raw))
				return err
			})
		}
		return
	}
	h.do(t, "signInWrongly", a.String()+" at "+at, whatever, func(ctx context.Context) error {
		_, err := h.oauth.GetOAuthCallback(ctx, at, "c", stateOf(t, raw))
		return err
	})
}

// tooLate lets everything started at a provider expire.
func (h *entry) tooLate() {
	h.Exec(`UPDATE oauth_login_states SET expires_at = NOW() - INTERVAL '1 day'`)
}

func theOther(provider string) string {
	return providers[1-slices.Index(providers, provider)]
}

func stateOf(t *rapid.T, raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("the provider's URL: %v", err)
	}
	return u.Query().Get("state")
}

// link adds a provider to the account of a session, or tries to finish with
// it what another session started.
func (h *entry) link(t *rapid.T) {
	s := h.aSession(t, func(p *person) bool { return len(p.links) < len(providers) })
	if s == nil {
		return
	}
	h.linkTo(t, s, someProviderAccount(t))
}

func (h *entry) linkTo(t *rapid.T, s *session, a atProvider) {
	starter := s
	if chance(t, "forged", 6) {
		if other := h.aSession(t, func(p *person) bool { return p != s.of }); other != nil {
			starter = other
		}
	}
	want := ""
	if starter.of.in.off[a.provider] {
		want = "provider-disabled"
	}
	var raw string
	if !h.as(t, starter, "startLink", a.provider, want, func(ctx context.Context, me *models.Identity) (err error) {
		raw, err = h.oauth.GetIdentityLinkConnect(ctx, me, a.provider)
		return err
	}) {
		return
	}
	h.there(a)
	if chance(t, "asSignIn", 8) {
		h.do(t, "linkAsSignIn", a.String(), whatever, func(ctx context.Context) error {
			_, err := h.oauth.GetOAuthCallback(ctx, a.provider, "c", stateOf(t, raw))
			return err
		})
		return
	}
	finish := func(provider string) func(ctx context.Context, me *models.Identity) error {
		return func(ctx context.Context, me *models.Identity) error {
			_, err := h.oauth.PostIdentityLinkCallback(ctx, me, provider, "c", stateOf(t, raw))
			return err
		}
	}
	switch rapid.IntRange(0, 11).Draw(t, "wrongly") {
	case 0:
		h.as(t, s, "linkWrongly", a.String()+" at the other provider", whatever, finish(theOther(a.provider)))
		return
	case 1:
		h.tooLate()
		h.as(t, s, "linkWrongly", a.String()+" too late", whatever, finish(a.provider))
		return
	case 2:
		defer h.as(t, s, "linkWrongly", a.String()+" again", whatever, finish(a.provider))
	}
	p := s.of
	holder := h.m.byKey(p.in, a.key)
	_, has := p.links[a.provider]
	switch {
	case starter.of != p, holder != nil && holder != p, holder == nil && has:
		want = whatever
	case holder == nil && h.m.keyBarred(p.in, a.key):
		want = "account-banned"
	}
	if h.as(t, s, "link", a.String(), want, finish(a.provider)) && holder == nil {
		p.links[a.provider] = a.link()
	}
}

func (h *entry) unlink(t *rapid.T) {
	if chance(t, "lastWay", 2) {
		h.comeInWithout(t)
		// With a second provider, neither is the last way in.
		s := h.aSession(t, func(p *person) bool { return p.password == 0 && len(p.links) == 1 })
		if s != nil && rapid.Bool().Draw(t, "second") {
			h.linkTo(t, s, someProviderAccount(t))
		}
	}
	s := h.aSession(t, func(p *person) bool { return len(p.links) > 0 })
	if s == nil {
		return
	}
	provider := oneOf(t, "provider", providers, func(provider string) bool {
		_, has := s.of.links[provider]
		return has
	})
	want := ""
	_, has := s.of.links[provider]
	switch {
	case !has:
		want = whatever
	case s.of.password == 0 && len(s.of.links) == 1: // G7
		want = "last-sign-in-method"
	}
	if h.as(t, s, "unlink", provider, want, func(ctx context.Context, me *models.Identity) error {
		return h.oauth.UnlinkIdentity(ctx, me, provider)
	}) {
		delete(s.of.links, provider)
	}
}

// renewal is why a session can't become a new one.
func (p *person) renewal() string {
	if p.refusal() == "" && p.in.paused() {
		return "not-found"
	}
	return p.refusal()
}

func (h *entry) refresh(t *rapid.T) {
	s := h.aSession(t, anybody)
	if s == nil {
		return
	}
	want := s.of.renewal()
	if !s.works() {
		want = "token-revoked"
	}
	var out *models.UserTokensOutput
	var err error
	if h.do(t, "refresh", s.of.name, want, func(ctx context.Context) error {
		out, err = h.renewals.PostRefresh(ctx, s.refresh)
		return err
	}) {
		s.ended = true
		h.opened(t, s.of, out)
	} else if want != "token-revoked" {
		h.refused(t, s.of, err)
	}
}

// comeInWithout signs in somebody who has no password, with a provider.
func (h *entry) comeInWithout(t *rapid.T) {
	p := h.somebody(t, func(p *person) bool { return p.password == 0 })
	if p == nil || p.password != 0 {
		return
	}
	for _, provider := range providers {
		if l, ok := p.links[provider]; ok {
			h.enterWith(t, p.in, atProvider{key: key{provider, l.n}, email: l.n, vouched: true})
			return
		}
	}
}

func (h *entry) setPassword(t *rapid.T) {
	h.comeInWithout(t)
	s := h.aSession(t, func(p *person) bool { return p.password == 0 })
	if s == nil {
		return
	}
	want, password := s.of.renewal(), aPassword(t, "password")
	if s.of.password != 0 {
		want = "password-already-set"
	}
	var out *models.UserTokensOutput
	if h.as(t, s, "setPassword", strconv.Itoa(password), want, func(ctx context.Context, me *models.Identity) (err error) {
		out, err = h.authn.PostSetPassword(ctx, me, models.SetPasswordInput{Password: secret(password)})
		return err
	}) {
		s.ended, s.of.password = true, password
		h.opened(t, s.of, out)
	}
}

func (h *entry) changePassword(t *rapid.T) {
	s := h.aSession(t, func(p *person) bool { return p.password != 0 })
	if s == nil {
		return
	}
	current, next, want := s.of.password, aPassword(t, "next"), ""
	if current == 0 || chance(t, "wrong", 4) {
		current = aPassword(t, "current")
	}
	if current != s.of.password {
		want = whatever
	}
	if h.as(t, s, "changePassword", fmt.Sprintf("%d to %d", current, next), want, func(ctx context.Context, me *models.Identity) error {
		return h.authn.PostChangePassword(ctx, me, models.ChangePasswordInput{CurrentPassword: string(secret(current)), NewPassword: secret(next)})
	}) {
		s.of.password, s.of.since = next, h.step
	}
}

// askForLink asks for an email that resets the password, or that verifies the
// email. The answer is the one an email without an account gets (G11).
func (h *entry) askForLink(t *rapid.T) {
	reset := !chance(t, "verify", 3)
	in, email := h.somewhere(t), number(t, "email")
	p := h.somebody(t, func(p *person) bool { return p.password != 0 })
	if p != nil && !chance(t, "stranger", 8) {
		in, email = p.in, p.email
	}
	h.askFor(t, in, email, reset)
}

func (h *entry) askFor(t *rapid.T, in *realm, email int, reset bool) {
	p := h.m.byEmail(in, email)
	ask := func(ctx context.Context, email int) error {
		if reset {
			return h.authn.PostForgotPassword(ctx, models.ForgotPasswordInput{Email: h.address(email), ProjectID: in.id})
		}
		return h.authn.PostResendVerification(ctx, models.ResendVerificationInput{Email: h.address(email), ProjectID: in.id})
	}
	want := ""
	err := ask(context.Background(), pool) // nobody ever has that one
	if err != nil {
		want = problemOf(err).Type
	}
	h.do(t, "askForLink", fmt.Sprintf("of e%d in %s, reset=%v", email, in.name, reset), want, func(ctx context.Context) error {
		return ask(ctx, email)
	})
	h.post(t, p, p != nil && !in.paused() && (reset && p.password != 0 || !reset && !p.proven), reset)
}

func (h *entry) useLink(t *rapid.T) {
	old := chance(t, "old", 4) // G4
	l := oneOf(t, "link", h.m.mails, func(l *mail) bool { return !l.of.erased && old == (l.used || l.expired || l.dead) })
	if l == nil {
		return
	}
	if chance(t, "forAnother", 6) {
		h.misuse(t, l)
		return
	}
	h.open(t, l, aPassword(t, "password"))
}

// misuse takes a link for what it isn't: one that verifies an email to reset
// the password, or the other way round, and either to get the account's data.
func (h *entry) misuse(t *rapid.T, l *mail) {
	h.do(t, "misuseLink", fmt.Sprintf("of %s, reset=%v", l.of.name, l.reset), whatever, func(ctx context.Context) error {
		if l.reset {
			return h.authn.PostVerifyEmail(ctx, models.VerifyEmailInput{Token: l.token})
		}
		return h.authn.PostResetPassword(ctx, models.ResetPasswordInput{Token: l.token, Password: secret(1)})
	})
	h.do(t, "misuseLink", "of "+l.of.name+" for the data", whatever, func(ctx context.Context) error {
		_, err := h.openData(ctx, l.token)
		return err
	})
}

func (h *entry) open(t *rapid.T, l *mail, password int) {
	p, want := l.of, ""
	switch {
	case p.erased, l.dead, !l.used && l.expired:
		want = whatever
	case l.used && (l.reset || !p.proven): // verifying twice is fine
		want = whatever
	}
	if !h.do(t, "useLink", fmt.Sprintf("of %s, reset=%v, password %d", p.name, l.reset, password), want, func(ctx context.Context) error {
		if l.reset {
			return h.authn.PostResetPassword(ctx, models.ResetPasswordInput{Token: l.token, Password: secret(password)})
		}
		return h.authn.PostVerifyEmail(ctx, models.VerifyEmailInput{Token: l.token})
	}) {
		return
	}
	l.used = true
	if l.reset {
		if !p.proven {
			p.takeOver(h.step) // G3
		}
		p.password, p.since = password, h.step
	}
	p.proven = true
}

func (h *entry) changeEmail(t *rapid.T) {
	s := h.aSession(t, anybody)
	if s == nil {
		return
	}
	h.startChange(t, s, number(t, "to"))
}

// moveEmail is a whole email change, by somebody who was sent a link before.
func (h *entry) moveEmail(t *rapid.T) {
	s := h.aSession(t, anybody)
	if s == nil {
		return
	}
	h.askFor(t, s.of.in, s.of.email, rapid.Bool().Draw(t, "reset"))
	to := oneOf(t, "to", []int{0, 1, 2, 3}, func(to int) bool {
		return h.m.byEmail(s.of.in, to) == nil && !h.m.emailBarred(s.of.in, to)
	})
	c, first := h.startChange(t, s, to), rapid.IntRange(0, 1).Draw(t, "first")
	if c == nil {
		return
	}
	h.confirm(t, c, first)
	switch rapid.IntRange(0, 7).Draw(t, "between") {
	case 0:
		h.confirm(t, c, first)
	case 1, 2:
		h.leaveWith(t, s)
	}
	h.confirm(t, c, 1-first)
	if l := oneOf(t, "link", h.m.mails, func(l *mail) bool { return l.of == s.of && l.dead && !l.used }); l != nil { // G4
		h.open(t, l, aPassword(t, "password"))
	}
}

func (h *entry) startChange(t *rapid.T, s *session, to int) *change {
	p, want := s.of, ""
	switch {
	case to == p.email:
		want = whatever
	case p.in.paused():
		want = "not-found"
	}
	if !h.as(t, s, "changeEmail", fmt.Sprintf("to e%d", to), want, func(ctx context.Context, me *models.Identity) error {
		return h.authn.PostChangeEmail(ctx, me, models.ChangeEmailInput{NewEmail: h.address(to)})
	}) {
		return nil
	}
	c := &change{of: p, to: to}
	for _, sent := range testsetup.Args[models.EmailChangeEmail](t, h.Jobs.Take(), "email_change.send") {
		side, address := 0, p.email
		if sent.Target == models.EmailChangeTargetNew {
			side, address = 1, to
		}
		if sent.ToEmail != string(h.address(address)) {
			t.Fatalf("G6: the link of side %d went to %s", side, sent.ToEmail)
		}
		c.tokens[side] = sent.Token
	}
	p.dropChange()
	p.change = c
	h.m.changes = append(h.m.changes, c)
	return c
}

func (p *person) dropChange() {
	if p.change != nil {
		p.change.over, p.change = true, nil
	}
}

func (h *entry) confirmEmail(t *rapid.T) {
	c := oneOf(t, "change", h.m.changes, func(c *change) bool { return !c.over })
	if c == nil {
		return
	}
	side := rapid.IntRange(0, 1).Draw(t, "side")
	if c.confirmed[side] && !chance(t, "twice", 5) {
		side = 1 - side
	}
	h.confirm(t, c, side)
}

func (h *entry) confirm(t *rapid.T, c *change, side int) {
	p, want := c.of, ""
	last := c.confirmed[1-side]
	if c.over || c.confirmed[side] || last && (p.closed || h.m.byEmail(p.in, c.to) != nil || h.m.emailBarred(p.in, c.to)) {
		want = whatever
	}
	if !h.do(t, "confirmEmail", fmt.Sprintf("of %s to e%d, side %d", p.name, c.to, side), want, func(ctx context.Context) error {
		_, err := h.authn.PostConfirmEmailChange(ctx, models.ConfirmEmailChangeInput{Token: c.tokens[side]})
		return err
	}) {
		return
	}
	c.confirmed[side] = true
	if !last {
		return
	}
	p.dropChange()
	p.before, p.email, p.proven, p.since = append(p.before, p.email), c.to, true, h.step
	for _, l := range h.m.mails {
		l.dead = l.dead || l.of == p // G4
	}
}

// leave closes an account, with a session or with a data access token.
func (h *entry) leave(t *rapid.T) {
	if s := h.aSession(t, anybody); s != nil && !chance(t, "withData", 2) {
		h.leaveWith(t, s)
		return
	}
	d := oneOf(t, "data", h.m.data, (*dataAccess).works)
	if d == nil {
		return
	}
	want, goes := "", rapid.Bool().Draw(t, "goes")
	if !d.works() {
		want = whatever
	}
	if h.do(t, "takeData", d.of.name, want, func(ctx context.Context) error {
		ctx, err := h.openData(ctx, d.token)
		if err != nil {
			return err
		}
		me := testsetup.Caller(ctx)
		if me.Sub.ID != d.of.id {
			t.Fatalf("G10: a data access token of %s is of another account", d.of.name)
		}
		if goes {
			return h.authn.PostDeactivate(ctx, me, nil)
		}
		_, err = h.actors.GetMyDataExport(ctx, me)
		return err
	}) && goes {
		h.left(d.of)
	}
}

func (h *entry) leaveWith(t *rapid.T, s *session) {
	if h.as(t, s, "leave", "", "", func(ctx context.Context, me *models.Identity) error {
		return h.authn.PostDeactivate(ctx, me, h.owned(s.of))
	}) {
		h.left(s.of)
	}
}

func (h *entry) left(p *person) { p.closed, p.since = true, h.step }

// owned are the names of the projects that close with an account.
func (h *entry) owned(p *person) *[]string {
	names := []string{}
	for _, r := range h.m.realms {
		if r.owner == p {
			names = append(names, r.name)
		}
	}
	return &names
}

// ban bans somebody, or lifts a ban.
func (h *entry) ban(t *rapid.T) {
	if lifts := rapid.Bool().Draw(t, "lift"); lifts {
		if b := oneOf(t, "ban", h.m.bans, func(b *ban) bool { return !b.lifted }); b != nil {
			h.lift(t, b)
		}
		return
	}
	p := h.somebody(t, func(p *person) bool { return p.ban == nil && (len(p.links) > 0 || len(p.before) > 0 || p.closed) })
	if p == nil {
		return
	}
	want := ""
	if p.ban != nil || p.in.paused() {
		want = whatever
	}
	if !h.do(t, "ban", p.name, want, func(context.Context) (err error) {
		ctx := testsetup.As(h.admin)
		if p.in.id == nil {
			_, err = h.moderation.BanPlatformUser(ctx, testsetup.Caller(ctx), p.id, "Broke the rules.")
		} else {
			_, err = h.moderation.BanProjectUser(ctx, testsetup.Caller(ctx), *p.in.id, p.id, "Broke the rules.")
		}
		return err
	}) {
		return
	}
	p.dropChange()
	p.ban = &ban{in: p.in, id: p.id, of: p, emails: map[int]bool{}, keys: map[key]bool{}}
	p.ban.learn(p)
	h.m.bans = append(h.m.bans, p.ban)
}

// comeBack is somebody banned trying another way in (G9).
func (h *entry) comeBack(t *rapid.T) {
	b := oneOf(t, "ban", h.m.bans, func(b *ban) bool { return !b.lifted })
	if b == nil {
		return
	}
	if b.of.closed && !b.of.erased && rapid.Bool().Draw(t, "erased") {
		h.closedFor(t, b.of, true) // only what the ban knew keeps them out now
		h.purge(t)
	}
	email, other := rapid.SampledFrom(slices.Sorted(maps.Keys(b.emails))).Draw(t, "email"), number(t, "other")
	a := atProvider{key: key{rapid.SampledFrom(providers).Draw(t, "provider"), number(t, "n")}, email: email, vouched: true}
	if known := slices.SortedFunc(maps.Keys(b.keys), func(a, b key) int { return strings.Compare(fmt.Sprint(a), fmt.Sprint(b)) }); len(known) > 0 && rapid.Bool().Draw(t, "known") {
		a.key, a.email = rapid.SampledFrom(known).Draw(t, "key"), other
	}
	friend := func(p *person) bool { return p.in == b.in && p.ban == nil }
	switch rapid.IntRange(0, 4).Draw(t, "how") {
	case 0:
		h.join(t, b.in, email, aPassword(t, "password"))
	case 1, 2:
		h.enterWith(t, b.in, a)
	case 3:
		if s := h.aSession(t, friend); s != nil {
			h.linkTo(t, s, a)
		}
	default:
		if s := h.aSession(t, friend); s != nil {
			if c := h.startChange(t, s, email); c != nil {
				h.confirm(t, c, 0)
				h.confirm(t, c, 1)
			}
		}
	}
}

func (h *entry) lift(t *rapid.T, b *ban) {
	want := ""
	if b.of.ban != nil {
		b = b.of.ban // the one that stands
	}
	if b.lifted || b.in.paused() {
		want = whatever
	}
	if !h.do(t, "lift", b.of.name, want, func(context.Context) error {
		ctx := testsetup.As(h.admin)
		if b.in.id == nil {
			return h.moderation.UnbanPlatformUser(ctx, testsetup.Caller(ctx), b.id)
		}
		return h.moderation.UnbanProjectUser(ctx, testsetup.Caller(ctx), *b.in.id, b.id)
	}) {
		return
	}
	b.lifted, b.of.ban, b.of.since = true, nil, h.step
	for _, r := range h.m.realms {
		if r.owner == b.of {
			r.since = h.step
		}
	}
	// Whoever else is banned stays out (G9).
	for _, other := range h.m.bans {
		if !other.lifted && other.in == b.in && other.of.erased {
			h.join(t, other.in, slices.Min(slices.Collect(maps.Keys(other.emails))), 1)
			return
		}
	}
}

// closeProject closes a project to everybody or opens it again: with a ban,
// or for being late with the agreement.
func (h *entry) closeProject(t *rapid.T) {
	r := h.somewhere(t)
	if r.id == nil {
		return
	}
	if rapid.Bool().Draw(t, "agreement") {
		r.late = !r.late
		h.lateNow[*r.id] = r.late
		return
	}
	ctx, want := testsetup.As(h.admin), ""
	if r.banned {
		if r.gone {
			want = whatever
		}
		if h.do(t, "unbanProject", r.name, want, func(context.Context) error {
			return h.moderation.UnbanProject(ctx, testsetup.Caller(ctx), *r.id)
		}) {
			r.banned, r.since = false, h.step
		}
		return
	}
	if r.paused() {
		want = whatever
	}
	if h.do(t, "banProject", r.name, want, func(context.Context) error {
		_, err := h.moderation.BanProject(ctx, testsetup.Caller(ctx), *r.id, "Broke the rules.")
		return err
	}) {
		r.banned = true
	}
}

// turnProvider makes a project's provider stop, or start, taking new people.
func (h *entry) turnProvider(t *rapid.T) {
	r, provider := h.somewhere(t), rapid.SampledFrom(providers).Draw(t, "provider")
	if r.id == nil || !r.off[provider] && !chance(t, "really", 3) {
		return
	}
	r.off[provider] = !r.off[provider]
	h.Exec(`UPDATE project_oauth_providers SET enabled = $3 WHERE project_id = $1 AND provider = $2`, *r.id, provider, !r.off[provider])
}

// age lets time pass for one thing: a link, an email change, or an account
// that is closed.
func (h *entry) age(t *rapid.T) {
	switch rapid.IntRange(0, 4).Draw(t, "what") {
	case 0:
		if l := oneOf(t, "link", h.m.mails, func(l *mail) bool { return !l.used }); l != nil {
			t.Logf("the links of %s expire", l.of.name)
			h.Exec(`UPDATE action_tokens SET expires_at = NOW() - INTERVAL '1 second' WHERE actor_id = $1`, l.of.id)
			for _, other := range h.m.mails {
				other.expired = other.expired || other.of == l.of
			}
		}
		return
	case 1:
		p := h.somebody(t, func(p *person) bool { return p.change != nil })
		if p != nil && p.change != nil {
			t.Logf("the email change of %s expires", p.name)
			h.Exec(`UPDATE email_change_requests SET expires_at = NOW() - INTERVAL '1 second' WHERE actor_id = $1`, p.id)
			c := p.change
			p.dropChange()
			h.confirm(t, c, rapid.IntRange(0, 1).Draw(t, "side"))
		}
		return
	}
	p := h.somebody(t, func(p *person) bool { return p.closed })
	if p == nil {
		return
	}
	if !p.closed {
		return
	}
	h.closedFor(t, p, rapid.Bool().Draw(t, "over"))
}

// closedFor puts the closing of an account 29 days ago, or 31.
func (h *entry) closedFor(t *rapid.T, p *person, over bool) {
	p.over = p.over || over
	days := 29
	if p.over {
		days = 31
	}
	t.Logf("%s closed %d days ago", p.name, days)
	h.Exec(`UPDATE actors SET deactivated_at = NOW() - make_interval(days => $2) WHERE id = $1`, p.id, days)
}

// purge erases the accounts closed for more than 30 days, with their
// projects. What a ban knew of them still keeps them out.
func (h *entry) purge(t *rapid.T) {
	h.do(t, "purge", "", "", func(context.Context) error {
		return testsetup.Run(t, h.eraser, "purge_deactivated_actors", nil)
	})
	for _, p := range h.m.people {
		if !p.over {
			continue
		}
		p.erased = true
		if p.ban != nil {
			p.ban.learn(p)
		}
		for _, r := range h.m.realms {
			r.gone = r.gone || r.owner == p
		}
	}
	for _, p := range h.m.people {
		p.erased = p.erased || p.in.gone
		if p.erased {
			p.dropChange()
		}
	}
	h.m.people = slices.DeleteFunc(h.m.people, func(p *person) bool { return p.erased })
	h.m.sessions = slices.DeleteFunc(h.m.sessions, func(s *session) bool { return s.of.erased })
	h.m.bans = slices.DeleteFunc(h.m.bans, func(b *ban) bool { return b.in.gone })
}

// ── Check ────────────────────────────────────────────────────────────────

const whoCanGetIn = `
	SELECT a.id, split_part(a.email, '@', 1), a.verified_at IS NOT NULL, a.password_hash, a.deactivated_at IS NOT NULL,
	       COALESCE((SELECT string_agg(e.provider || ':' || e.subject, ' ' ORDER BY e.provider) FROM actor_external_identities e WHERE e.actor_id = a.id), ''),
	       COALESCE((SELECT string_agg(split_part(c.new_email, '@', 1) || ' ' || (c.old_confirmed_at IS NOT NULL) || ' ' || (c.new_confirmed_at IS NOT NULL), ', ')
	                 FROM email_change_requests c WHERE c.actor_id = a.id AND c.completed_at IS NULL AND c.expires_at > NOW()), ''),
	       EXISTS (SELECT 1 FROM bans b WHERE b.actor_id = a.id AND b.kind = 'user' AND b.lifted_at IS NULL)
	FROM actors a
	WHERE a.type = 'human' AND a.email LIKE $1`

const factLine = "%s: e%s proven=%v password=%d closed=%v links=[%s] change=[%s] banned=%v"

func (h *entry) stored(t *rapid.T) []string {
	rows, err := h.Pool.Query(context.Background(), whoCanGetIn, fmt.Sprintf("%%@s%d.test", h.story))
	if err != nil {
		t.Fatalf("read the accounts: %v", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (string, error) {
		var id uuid.UUID
		var email, links, moving string
		var hash *string
		var proven, closed, banned bool
		err := row.Scan(&id, &email, &proven, &hash, &closed, &links, &moving, &banned)
		name, password := "somebody new", 0
		for _, p := range h.m.people {
			if p.id == id {
				name = p.name
			}
		}
		if hash != nil {
			password = h.passwordOf(*hash)
		}
		return fmt.Sprintf(factLine, name, email[1:], proven, password, closed, links, moving, banned), err
	})
	if err != nil {
		t.Fatalf("read the accounts: %v", err)
	}
	slices.Sort(out)
	return out
}

// passwordOf is the password a hash is of. Finding out is slow, so each hash
// is looked at once.
func (h *entry) passwordOf(hash string) int {
	n, known := h.hashes[hash]
	for guess := 1; !known && guess <= passwords; guess++ {
		if crypto.Verify(string(secret(guess)), hash) == nil {
			n, known = guess, true
		}
	}
	h.hashes[hash] = n
	return n
}

func (h *entry) modelled() []string {
	out := make([]string, 0, len(h.m.people))
	for _, p := range h.m.people {
		links, moving := []string{}, ""
		for _, provider := range slices.Sorted(maps.Keys(p.links)) {
			links = append(links, provider+":"+h.subject(key{provider, p.links[provider].n}))
		}
		if c := p.change; c != nil {
			moving = fmt.Sprintf("e%d %v %v", c.to, c.confirmed[0], c.confirmed[1])
		}
		out = append(out, fmt.Sprintf(factLine, p.name, strconv.Itoa(p.email), p.proven, p.password, p.closed, strings.Join(links, " "), moving, p.ban != nil))
	}
	slices.Sort(out)
	return out
}

// check compares every account with the model (G1 to G4, G6, G12), and then
// whether each session works (G5, G9, G10).
func (h *entry) check(t *rapid.T) {
	h.Jobs.Take()
	want, got := h.modelled(), h.stored(t)
	if !slices.Equal(want, got) {
		t.Fatalf("the accounts aren't what the laws say\nwant:\n  %s\ngot:\n  %s", strings.Join(want, "\n  "), strings.Join(got, "\n  "))
	}
	for _, s := range h.m.sessions {
		_, err := h.sessions.JWT(context.Background(), s.access)
		if (err == nil) != s.works() || err != nil && !errors.Is(err, errs.ErrTokenRevoked) {
			t.Fatalf("G5/G9/G10: a session of %s from step %d works: %v (%v), want %v", s.of.name, s.at, err == nil, err, s.works())
		}
	}
	if len(h.m.sessions) > 0 && len(h.m.data) > 0 {
		_, err := h.sessions.JWT(context.Background(), h.m.data[len(h.m.data)-1].token)
		if err == nil {
			t.Fatalf("G10: a data access token works as a session")
		}
	}
	// Those that ended long ago are only looked at for a while.
	if n := len(h.m.sessions); n > 12 {
		h.m.sessions = h.m.sessions[n-12:]
	}
}

// project makes a project where people sign in with either provider.
func (h *entry) project(name string, owner *person) {
	var made *models.Project
	if owner == nil {
		made = h.Project(&models.Actor{ID: h.org.OwnerID}, h.org, name)
	} else {
		made = h.Project(&models.Actor{ID: owner.id}, nil, name)
	}
	h.ProjectMember(made, h.admin, models.ProjectRoleAdmin)
	h.SigningKey(&made.ID)
	h.Exec(`UPDATE projects SET domain = 'app.test', domain_token = 'token' WHERE id = $1`, made.ID)
	sealed, err := testsetup.Vault.EncryptPrivateKey([]byte("secret"))
	if err != nil {
		panic(err)
	}
	for _, provider := range providers {
		h.Exec(`INSERT INTO project_oauth_providers (project_id, provider, client_id, encrypted_client_secret, callback_url)
			VALUES ($1, $2, 'id', $3, 'https://app.test')`, made.ID, provider, sealed)
	}
	h.m.realms = append(h.m.realms, &realm{name: name, id: &made.ID, owner: owner, off: map[string]bool{}})
}

// begin makes the projects and some accounts, each somewhere along the way of
// proving its email and linking a provider.
func (h *entry) begin(t *rapid.T) {
	h.offset = 0
	h.m.realms = []*realm{{name: "IdentityX", off: map[string]bool{}}}
	h.join(t, h.m.realms[0], number(t, "bossEmail"), aPassword(t, "bossPassword"))
	h.project("team", nil)
	h.project("personal", h.m.people[0])
	for range 4 {
		h.signUp(t)
	}
	for _, p := range slices.Clone(h.m.people) {
		if rapid.Bool().Draw(t, "verified") {
			h.open(t, h.m.mails[slices.IndexFunc(h.m.mails, func(l *mail) bool { return l.of == p })], 1)
		}
		if rapid.Bool().Draw(t, "signedIn") {
			h.enter(t, p.in, p.email, p.password)
			if rapid.Bool().Draw(t, "linked") {
				h.linkTo(t, h.m.sessions[len(h.m.sessions)-1], someProviderAccount(t))
			}
		}
	}
}

func TestGettingInOracle(t *testing.T) {
	// Passwords are slow to hash on purpose, and here there are thousands.
	slow := crypto.Default
	crypto.Default.Memory, crypto.Default.Iterations = 64, 1
	t.Cleanup(func() { crypto.Default = slow })
	w := newHouse(t)
	stories := 0
	rapid.Check(t, func(t *rapid.T) {
		stories++
		h := &entry{house: w, story: stories}
		h.begin(t)
		actions := map[string]func(*rapid.T){
			"signUp":         h.signUp,
			"signIn":         h.signIn,
			"providerSignIn": h.providerSignIn,
			"link":           h.link,
			"unlink":         h.unlink,
			"refresh":        h.refresh,
			"setPassword":    h.setPassword,
			"changePassword": h.changePassword,
			"askForLink":     h.askForLink,
			"useLink":        h.useLink,
			"changeEmail":    h.changeEmail,
			"confirmEmail":   h.confirmEmail,
			"leave":          h.leave,
			"moveEmail":      h.moveEmail,
			"ban":            h.ban,
			"comeBack":       h.comeBack,
			"closeProject":   h.closeProject,
			"turnProvider":   h.turnProvider,
			"age":            h.age,
			"purge":          h.purge,
			"":               h.check,
		}
		for range 2 { // twice as long as rapid makes them
			t.Repeat(actions)
		}
	})
	for _, name := range slices.Sorted(maps.Keys(w.tally)) {
		t.Logf("%-15s done %5d, refused %5d", name, w.tally[name][0], w.tally[name][1])
	}
}
