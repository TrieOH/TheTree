package oracles_test

// Oracle: people and ownership.
//
// Owns who has power over an organization and its projects: inviting,
// answering an invitation, changing roles, removing, leaving, handing over
// and deleting. It makes up long histories of those requests by five people
// over several organizations and projects, calls the real operations over a
// real database, and compares the answer, and then everything the database
// holds about who has which role, with a model that applies the laws the
// simple way.
//
// Laws (approved by Sophia Hoffmann, MintzyG, 2026-12-25):
//
//  O1 The highest role counts. Somebody's power in a project is the higher
//     of their role in it and their role in its organization, for every
//     check and in the list of members.
//
//  O2 Only downwards. You change or remove only somebody whose power is
//     below yours, and nobody gives a role above their own. Owners also
//     change and remove other owners, but never the main one.
//
//  O3 One main owner. Every organization and project has exactly one, who
//     can't be demoted or removed and can't leave: they hand it over.
//
//  O4 An invitation is as good as its sender. It can be accepted only while
//     whoever sent it could still send it.
//
//  O5 Gone means gone. A role that was removed or left gives no power from
//     the next request on. Whoever hands something over is out of it, and of
//     an organization's projects with it. They keep only what they have
//     through the organization a project goes to.
//
//  O6 No means no. A refused request changes nothing.
//
//  O7 A refusal tells nothing. Without any power over a target, every
//     request about it gets the one same answer. Removing an email that
//     isn't a member answers the same whether or not it has an account.
//
// Model. Roles are numbers: 0 none, 1 member, 2 admin, 3 owner. It holds
// each organization's and project's main owner and direct roles, and every
// invitation and transfer ever made.
//
// Limits (what this oracle does not check, and why):
//   - Requests go one at a time: two at once aren't modelled.
//   - Nobody is banned, deactivated or erased: those have their own rules.
//   - An offer or an invitation is aged in the database, not by waiting.
//   - Which error a refusal is, beyond O7, and what is emailed or notified.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/problems"
	"IdentityX/internal/app"
	"IdentityX/internal/features/invitations"
	"IdentityX/internal/features/keys"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/members"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/ops"
	"IdentityX/models"
	"lib/crypto"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/types"
	"github.com/jackc/pgx/v5"
	"pgregory.net/rapid"
)

// ── Model ────────────────────────────────────────────────────────────────

type power int

const (
	none power = iota
	member
	admin
	owner
)

func (p power) String() string { return [...]string{"none", "member", "admin", "owner"}[p] }

const (
	people     = 5 // with an account; the last one never proved their email
	unverified = people - 1
	stranger   = people // an email without an account
)

// place is an organization or a project.
type place struct {
	name  string
	id    uuid.UUID
	isOrg bool
	org   *place // a project's organization
	owner int    // the main one
	roles map[int]power
	gone  bool
}

// power is what a person can do in a place (O1).
func (p *place) power(who int) power {
	if p.gone {
		return none
	}
	if p.org == nil {
		return p.roles[who]
	}
	return max(p.roles[who], p.org.power(who))
}

type invitation struct {
	id      uuid.UUID
	to      *place
	from    int
	whom    int
	role    power
	status  string
	expired bool
}

type transfer struct {
	id       uuid.UUID
	of       *place
	toOrg    *place
	from, to int
	status   string
	expired  bool
}

type model struct {
	places      []*place
	invitations []*invitation
	transfers   []*transfer
}

// mayInvite is the one rule for sending an invitation and for accepting it
// (O2, O4).
func (m *model) mayInvite(from int, to *place, whom int, role power) bool {
	return !to.gone && to.power(from) >= admin && role <= to.power(from) && from != whom && to.power(whom) == none
}

// mayTouch is the one rule for changing somebody's role and for removing
// them (O2, O3).
func (m *model) mayTouch(who int, in *place, whom int) bool {
	mine, theirs := in.power(who), in.power(whom)
	return !in.gone && in.roles[whom] != none && who != whom && whom != in.owner &&
		mine >= admin && (theirs < mine || mine == owner)
}

// mayHandOver is the one rule for giving something away (O3): its main owner
// does, an organization to one of its members, and a project to somebody, to
// themselves out of an organization, or to another organization they manage.
func (m *model) mayHandOver(who int, of *place, to int, toOrg *place) bool {
	switch {
	case of.gone || of.owner != who:
		return false
	case of.isOrg:
		return to != who && of.roles[to] != none
	case toOrg != nil:
		return toOrg != of.org && toOrg.power(who) >= admin
	default:
		return of.org != nil || to != who
	}
}

func (m *model) liveProjects(org *place) (out []*place) {
	for _, p := range m.places {
		if p.org == org && !p.gone {
			out = append(out, p)
		}
	}
	return out
}

func (m *model) orgs() (out []*place) {
	for _, p := range m.places {
		if p.isOrg {
			out = append(out, p)
		}
	}
	return out
}

// waiting is the transfer a place is waiting on.
func (m *model) waiting(of *place) *transfer {
	for _, t := range m.transfers {
		if t.of == of && t.status == "pending" && !t.expired {
			return t
		}
	}
	return nil
}

func (m *model) cancelTransfers(drop func(*transfer) bool) {
	for _, t := range m.transfers {
		if t.status == "pending" && drop(t) {
			t.status = "cancelled"
		}
	}
}

// moveProject gives a project a new main owner. The last one is out (O5), and
// an organization's members reach it through their role there.
func (m *model) moveProject(p, toOrg *place, to int) {
	if p.owner != to {
		delete(p.roles, p.owner)
	}
	p.org, p.owner = toOrg, to
	if toOrg == nil {
		p.roles[to] = owner
		return
	}
	for who := range toOrg.roles {
		delete(p.roles, who)
	}
}

func (m *model) moveOrg(o *place, to int) {
	m.cancelTransfers(func(t *transfer) bool { return t.of == o || t.toOrg == o || t.of.org == o })
	last := o.owner
	delete(o.roles, last)
	o.owner, o.roles[to] = to, owner
	for _, p := range m.liveProjects(o) {
		delete(p.roles, last)
		p.owner = to
	}
}

// state is everything the model holds, a line for each fact.
func (m *model) state() []string {
	var out []string
	for _, p := range m.places {
		if p.gone {
			out = append(out, p.name+" is gone")
			continue
		}
		org := "nobody"
		if p.org != nil {
			org = p.org.name
		}
		out = append(out, fmt.Sprintf("%s is owned by p%d in %s", p.name, p.owner, org))
		for who, role := range p.roles {
			out = append(out, fmt.Sprintf("%s has p%d as %s", p.name, who, role))
		}
	}
	for i, inv := range m.invitations {
		out = append(out, fmt.Sprintf("invitation %d is %s", i, inv.status))
	}
	for i, t := range m.transfers {
		out = append(out, fmt.Sprintf("transfer %d is %s", i, t.status))
	}
	slices.Sort(out)
	return out
}

// ── Driver ───────────────────────────────────────────────────────────────

// town is the operations and the people every history happens to. Each
// history makes its own organizations and projects.
type town struct {
	*testsetup.World

	legal       *legal_documents.Operations
	orgs        *organizations.Operations
	projects    *projects.Operations
	members     *members.Operations
	invitations *invitations.Operations
	transfers   *transfers.Operations

	who    [people]*models.Actor
	emails [people + 1]string
	made   int
}

func newTown(t *testing.T) *town {
	t.Helper()
	w := &town{World: testsetup.New(t)}
	w.legal = ops.Legal(w.World)
	w.transfers = ops.Transfers(w.World, w.legal)
	w.orgs = organizations.New(organizations.Deps{Members: ops.Members(w.World), DB: w.DB, Authz: w.Authz, Audit: w.Audit, Transfers: w.transfers})
	w.projects = projects.New(projects.Deps{
		Members: ops.Members(w.World), DB: w.DB, Authz: w.Authz, Audit: w.Audit, Legal: w.legal, Transfers: w.transfers,
		Keys: keys.NewManager(w.DB, keys.Config{KeyLifetime: time.Hour}, keys.WithKeyGen(func() (*crypto.KeyPair, error) {
			return &crypto.KeyPair{Public: "pub", EncryptedPrivate: "enc", Algorithm: "test"}, nil
		})),
	})
	w.members = members.New(members.Deps{DB: w.DB, Authz: w.Authz, Rules: ops.Members(w.World), Audit: w.Audit})
	w.invitations = invitations.New(invitations.Deps{Members: ops.Members(w.World), DB: w.DB, Authz: w.Authz, Audit: w.Audit, Queue: w.Queue})
	w.emails[stranger] = "stranger@example.com"
	for i := range people {
		w.emails[i] = fmt.Sprintf("p%d@example.com", i)
		if i == unverified {
			w.who[i] = w.Actor(w.emails[i])
		} else {
			w.who[i] = w.Actor(w.emails[i], testsetup.Verified)
		}
	}
	_, err := w.DB.InsertLegalDocument(t.Context(), db.InsertLegalDocumentParams{
		Kind: models.LegalProjectAgreement, Major: 1, Change: models.LegalMajor, Summary: "First.", Content: "Text", ContentHash: "hash",
		EffectiveAt: time.Now().Add(30 * 24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("publish the agreement: %v", err)
	}
	return w
}

type history struct {
	*town

	m model
}

// named is how the API answers an error; one that it has no name for is a 500.
var named = problems.Mapper(app.Problem)

// ask makes a request the model allows or not, and reports whether it was
// done. about is the place it is about, when it names one.
func (h *history) ask(t *rapid.T, allowed bool, who int, about *place, what string, do func(ctx context.Context, me *models.Identity) error) (done bool, err error) {
	t.Helper()
	ctx := testsetup.As(h.who[who])
	err = do(ctx, testsetup.Caller(ctx))
	t.Logf("p%d: %s: %v", who, what, err)
	switch {
	case err != nil && named(err).Status >= http.StatusInternalServerError:
		t.Fatalf("it broke: %v", err)
	case allowed && err != nil:
		t.Fatalf("refused what the laws allow: %v", err)
	case !allowed && err == nil:
		t.Fatalf("O2/O3/O4/O5: did what the laws refuse")
	}
	if about != nil && about.power(who) == none {
		want := libauthz.ErrInsufficientRole
		if about.isOrg || about.gone {
			want = database.ErrNotFound
		}
		if !errors.Is(err, want) {
			t.Fatalf("O7: somebody with no power over %s was told %q, want %q", about.name, err, want)
		}
	}
	return allowed, err
}

// ── Requests ─────────────────────────────────────────────────────────────

// A step never skips once it drew something: rapid ends a history that does
// it a few times, and most would be over before anything happened.

func someone(t *rapid.T, label string) int { return rapid.IntRange(0, people-1).Draw(t, label) }

// among is mostly one of the people for whom likely holds, and sometimes
// anybody.
func among(t *rapid.T, label string, likely func(who int) bool) int {
	var some []int
	for who := range people {
		if likely(who) {
			some = append(some, who)
		}
	}
	if len(some) == 0 || rapid.IntRange(0, 4).Draw(t, label+"Anybody") == 0 {
		return someone(t, label)
	}
	return rapid.SampledFrom(some).Draw(t, label)
}

// manager is mostly an admin or an owner of p.
func manager(t *rapid.T, p *place) int {
	return among(t, "who", func(who int) bool { return p.power(who) >= admin })
}

func (h *history) somewhere(t *rapid.T, label string) *place {
	return rapid.SampledFrom(h.m.places).Draw(t, label)
}

func (p *place) String() string {
	if p == nil {
		return "no organization"
	}
	return p.name
}

func (p *place) GoString() string { return p.name }

func (h *history) someOrg(t *rapid.T) *place {
	return rapid.SampledFrom(h.m.orgs()).Draw(t, "org")
}

func someRole(t *rapid.T) power { return power(rapid.IntRange(1, 3).Draw(t, "role")) }

func (h *history) makeOrg(t *rapid.T) {
	if len(h.m.places) >= 9 {
		return
	}
	who := someone(t, "who")
	h.made++
	made := &place{name: fmt.Sprintf("org%d", len(h.m.places)), isOrg: true, owner: who, roles: map[int]power{who: owner}}
	_, _ = h.ask(t, true, who, nil, "make "+made.name, func(ctx context.Context, me *models.Identity) error {
		org, err := h.orgs.CreateOrganization(ctx, me, models.CreateOrganizationInput{Name: "Org", Slug: models.Handle(fmt.Sprintf("org-%d", h.made))})
		if err == nil {
			made.id = org.ID
		}
		return err
	})
	h.m.places = append(h.m.places, made)
}

func (h *history) makeProject(t *rapid.T) {
	if len(h.m.places) >= 9 {
		return
	}
	who := someone(t, "who")
	made := &place{name: fmt.Sprintf("project%d", len(h.m.places)), owner: who, roles: map[int]power{who: owner}}
	in, allowed := models.CreateProjectInput{Name: "Project", BrandSlug: "project"}, true
	if rapid.Bool().Draw(t, "inOrg") {
		org := h.someOrg(t)
		allowed = org.power(who) >= admin
		in.OrganizationID = &org.id
		made.org, made.owner, made.roles = org, org.owner, map[int]power{}
	}
	done, _ := h.ask(t, allowed, who, nil, "make "+made.name+" in "+made.org.String(), func(ctx context.Context, me *models.Identity) error {
		project, err := h.projects.CreateProject(ctx, me, in)
		if err == nil {
			made.id = project.ID
		}
		return err
	})
	if done {
		h.m.places = append(h.m.places, made)
	}
}

// outsider is mostly somebody who isn't in p yet, with an account or not.
func (h *history) outsider(t *rapid.T, p *place) int {
	if rapid.IntRange(0, 9).Draw(t, "noAccount") == 0 {
		return stranger
	}
	return among(t, "whom", func(who int) bool { return p.power(who) == none })
}

func (h *history) invite(t *rapid.T) {
	to := h.somewhere(t, "to")
	who, whom, role := manager(t, to), h.outsider(t, to), someRole(t)
	allowed := h.m.mayInvite(who, to, whom, role)
	for _, inv := range h.m.invitations {
		if inv.to == to && inv.whom == whom && inv.status == "pending" && !inv.expired {
			allowed = false // one at a time
		}
	}
	sent := &invitation{to: to, from: who, whom: whom, role: role, status: "pending"}
	done, _ := h.ask(t, allowed, who, to, fmt.Sprintf("invite p%d to %s as %s", whom, to, role), func(ctx context.Context, me *models.Identity) (err error) {
		var inv *models.Invitation
		if to.isOrg {
			inv, err = h.invitations.CreateOrganizationInvitation(ctx, me, models.CreateOrganizationInvitationInput{OrganizationID: to.id, Email: types.Email(h.emails[whom]), Role: models.InvitationRole(role.String())})
		} else {
			inv, err = h.invitations.CreateProjectInvitation(ctx, me, models.CreateProjectInvitationInput{ProjectID: to.id, Email: types.Email(h.emails[whom]), Role: models.InvitationRole(role.String())})
		}
		if err == nil {
			sent.id = inv.ID
		}
		return err
	})
	if !done {
		return
	}
	for _, inv := range h.m.invitations {
		if inv.to == to && inv.whom == whom && inv.status == "pending" {
			inv.status = "expired"
		}
	}
	h.m.invitations = append(h.m.invitations, sent)
}

// someInvitation is mostly one that waits for an answer, nil when there is
// none at all.
func (h *history) someInvitation(t *rapid.T) *invitation {
	return pick(t, "invitation", h.m.invitations, func(inv *invitation) bool { return inv.status == "pending" && inv.whom < people })
}

func pick[T any](t *rapid.T, label string, all []*T, likely func(*T) bool) *T {
	var some []int
	for i, x := range all {
		if likely(x) {
			some = append(some, i)
		}
	}
	if len(all) == 0 {
		return nil
	}
	if len(some) == 0 || rapid.IntRange(0, 4).Draw(t, label+"Any") == 0 {
		return all[rapid.IntRange(0, len(all)-1).Draw(t, label)]
	}
	return all[rapid.SampledFrom(some).Draw(t, label)]
}

// anOwner is one of p's owners, the main one half of the time.
func anOwner(t *rapid.T, p *place) int {
	main := rapid.Bool().Draw(t, "main")
	return among(t, "who", func(who int) bool { return p.owner == who || !main && p.power(who) == owner })
}

// reader is mostly whom something was sent to, or who owns it.
func reader(t *rapid.T, whom int) int {
	return among(t, "who", func(who int) bool { return who == whom })
}

func (h *history) answerInvitation(t *rapid.T) {
	inv := h.someInvitation(t)
	if rapid.Bool().Draw(t, "outlived") {
		// One whose sender could no longer send it (O4).
		inv = pick(t, "invitation", h.m.invitations, func(inv *invitation) bool {
			return inv.status == "pending" && !inv.expired && inv.whom < unverified && !h.m.mayInvite(inv.from, inv.to, inv.whom, inv.role)
		})
	}
	if inv == nil {
		return
	}
	who, accept := reader(t, inv.whom), rapid.IntRange(0, 3).Draw(t, "accept") > 0
	allowed := who == inv.whom && who != unverified && inv.status == "pending" && !inv.expired && !inv.to.gone
	if accept {
		allowed = allowed && h.m.mayInvite(inv.from, inv.to, inv.whom, inv.role)
	}
	done, _ := h.ask(t, allowed, who, nil, fmt.Sprintf("answer p%d's invitation of p%d to %s, yes=%v", inv.from, inv.whom, inv.to, accept), func(ctx context.Context, me *models.Identity) (err error) {
		if accept {
			_, err = h.invitations.AcceptInvitation(ctx, me, inv.id)
		} else {
			_, err = h.invitations.DeclineInvitation(ctx, me, inv.id)
		}
		return err
	})
	switch {
	case !done:
	case accept:
		inv.status, inv.to.roles[who] = "accepted", inv.role
	default:
		inv.status = "declined"
	}
}

func (h *history) manageInvitation(t *rapid.T) {
	inv := h.someInvitation(t)
	if inv == nil {
		return
	}
	in, who := inv.to, manager(t, inv.to)
	if rapid.IntRange(0, 5).Draw(t, "wrongPlace") == 0 {
		in = h.somewhere(t, "in")
	}
	allowed := in == inv.to && in.power(who) >= admin && inv.status == "pending" && !inv.expired
	again := rapid.Bool().Draw(t, "resend")
	done, _ := h.ask(t, allowed, who, in, fmt.Sprintf("p%d's invitation of p%d to %s, as one to %s: send again=%v or take back", inv.from, inv.whom, inv.to, in, again), func(ctx context.Context, me *models.Identity) (err error) {
		switch {
		case again && in.isOrg:
			_, err = h.invitations.ResendOrganizationInvitation(ctx, me, in.id, inv.id)
		case again:
			_, err = h.invitations.ResendProjectInvitation(ctx, me, in.id, inv.id)
		case in.isOrg:
			err = h.invitations.RevokeOrganizationInvitation(ctx, in.id, inv.id)
		default:
			err = h.invitations.RevokeProjectInvitation(ctx, in.id, inv.id)
		}
		return err
	})
	if done && !again {
		inv.status = "revoked"
	}
}

func (h *history) changeRole(t *rapid.T) {
	in := h.somewhere(t, "in")
	h.makeRole(t, manager(t, in), in, h.someMember(t, in), someRole(t))
}

// turnOnSender has the main owner make somebody a plain member while an
// invitation they sent still waits (O4).
func (h *history) turnOnSender(t *rapid.T) {
	inv := pick(t, "invitation", h.m.invitations, func(inv *invitation) bool {
		return inv.status == "pending" && !inv.expired && inv.whom < unverified && inv.to.roles[inv.from] >= admin && inv.from != inv.to.owner
	})
	if inv != nil {
		h.makeRole(t, inv.to.owner, inv.to, inv.from, member)
	}
}

func (h *history) makeRole(t *rapid.T, who int, in *place, whom int, role power) {
	allowed := h.m.mayTouch(who, in, whom) && role <= in.power(who)
	done, _ := h.ask(t, allowed, who, in, fmt.Sprintf("make p%d %s of %s", whom, role, in), func(ctx context.Context, me *models.Identity) (err error) {
		if in.isOrg {
			_, err = h.members.UpdateOrganizationMemberRole(ctx, me, models.UpdateOrganizationMemberRoleInput{OrganizationID: in.id, ActorID: h.who[whom].ID, Role: models.OrganizationRole(role.String())})
		} else {
			_, err = h.members.UpdateProjectMemberRole(ctx, me, models.UpdateProjectMemberRoleInput{ProjectID: in.id, ActorID: h.who[whom].ID, Role: models.ProjectRole(role.String())})
		}
		return err
	})
	if done {
		in.roles[whom] = role
	}
}

// someMember is mostly somebody with a role of their own there, and often
// one who sent an invitation or an offer that is still open: what they sent
// has to be worth what they are.
func (h *history) someMember(t *rapid.T, p *place) int {
	sent := map[int]bool{}
	for _, inv := range h.m.invitations {
		if inv.status == "pending" && (inv.to == p || inv.to.org == p) {
			sent[inv.from] = true
		}
	}
	for _, x := range h.m.transfers {
		if x.status == "pending" && (x.of == p || x.toOrg == p) {
			sent[x.from], sent[x.to] = true, true
		}
	}
	senders := rapid.Bool().Draw(t, "sender")
	return among(t, "whom", func(who int) bool { return p.roles[who] != none && (!senders || sent[who]) })
}

func (h *history) remove(t *rapid.T) {
	in := h.somewhere(t, "in")
	who, whom := manager(t, in), h.someMember(t, in)
	done, _ := h.removeEmail(t, h.m.mayTouch(who, in, whom), who, in, h.emails[whom])
	if done {
		delete(in.roles, whom)
	}
}

func (h *history) removeEmail(t *rapid.T, allowed bool, who int, in *place, email string) (bool, error) {
	return h.ask(t, allowed, who, in, fmt.Sprintf("remove %s from %s", email, in), func(ctx context.Context, me *models.Identity) error {
		if in.isOrg {
			return h.members.RemoveOrganizationMember(ctx, me, models.RemoveOrganizationMemberInput{OrganizationID: in.id, ActorEmail: types.Email(email)})
		}
		return h.members.RemoveProjectMember(ctx, me, models.RemoveProjectMemberInput{ProjectID: in.id, ActorEmail: types.Email(email)})
	})
}

// removeNobody removes somebody with an account and an email without one,
// neither of them a member (O7).
func (h *history) removeNobody(t *rapid.T) {
	in := h.somewhere(t, "in")
	who, whom := manager(t, in), among(t, "whom", func(who int) bool { return in.power(who) == none })
	if who == whom || in.power(whom) != none {
		return
	}
	_, known := h.removeEmail(t, false, who, in, h.emails[whom])
	_, unknown := h.removeEmail(t, false, who, in, h.emails[stranger])
	if known.Error() != unknown.Error() {
		t.Fatalf("O7: removing an email tells whether it has an account: %q and %q", known, unknown)
	}
}

func (h *history) leave(t *rapid.T) {
	from := h.somewhere(t, "from")
	who := h.someMember(t, from)
	allowed := !from.gone && from.roles[who] != none && from.owner != who
	done, _ := h.ask(t, allowed, who, from, "leave "+from.name, func(ctx context.Context, me *models.Identity) error {
		if from.isOrg {
			return h.members.LeaveOrganization(ctx, me, from.id)
		}
		return h.members.LeaveProject(ctx, me, from.id)
	})
	if done {
		delete(from.roles, who)
	}
}

// handOver starts a transfer. With the agreement asked for, a new owner has
// to accept it first.
func (h *history) handOver(t *rapid.T) {
	of := h.somewhere(t, "of")
	if rapid.IntRange(0, 2).Draw(t, "anOrg") == 0 {
		of = h.someOrg(t)
	}
	who, to, toOrg := anOwner(t, of), someone(t, "to"), (*place)(nil)
	if !of.isOrg {
		if rapid.IntRange(0, 9).Draw(t, "target") == 0 {
			h.handOverToNobody(t, who, of, to)
			return
		}
		if rapid.Bool().Draw(t, "toOrg") {
			toOrg = pick(t, "org", h.m.orgs(), func(o *place) bool { return o.power(who) >= admin && o.owner != who })
			to = toOrg.owner
		}
	}
	asks := rapid.Bool().Draw(t, "asks")
	// An organization without projects has nothing to answer for yet.
	waits := asks && to != of.owner && (!of.isOrg || len(h.m.liveProjects(of)) > 0)
	allowed := h.m.mayHandOver(who, of, to, toOrg) && (!waits || h.m.waiting(of) == nil)

	pending, done := h.startHandOver(t, allowed, who, of, to, toOrg, asks)
	if !done {
		return
	}
	if waits != (pending != nil) {
		t.Fatalf("waits for the new owner: %v, want %v", pending != nil, waits)
	}
	h.handedOver(of, toOrg, who, to, pending)
}

// handedOver is what a handover that was let through changes: everything, or
// only that the new owner has something to answer.
func (h *history) handedOver(of, toOrg *place, from, to int, pending *models.OwnershipTransfer) {
	switch {
	case pending != nil:
		for _, old := range h.m.transfers {
			if old.expired && old.status == "pending" {
				old.status = "expired"
			}
		}
		h.m.transfers = append(h.m.transfers, &transfer{id: pending.ID, of: of, toOrg: toOrg, from: from, to: to, status: "pending"})
	case of.isOrg:
		h.m.moveOrg(of, to)
	default:
		h.m.cancelTransfers(func(x *transfer) bool { return x.of == of })
		h.m.moveProject(of, toOrg, to)
	}
}

// startHandOver asks for it, and gives the offer when the new owner has to
// accept first.
func (h *history) startHandOver(t *rapid.T, allowed bool, who int, of *place, to int, toOrg *place, asks bool) (pending *models.OwnershipTransfer, done bool) {
	h.legal.Required = asks
	defer func() { h.legal.Required = false }()
	done, _ = h.ask(t, allowed, who, of, fmt.Sprintf("hand over %s to p%d in %s, asking=%v", of, to, toOrg, asks), func(ctx context.Context, me *models.Identity) error {
		if of.isOrg {
			moved, err := h.orgs.TransferOrganizationOwnership(ctx, me, models.TransferOrganizationOwnershipInput{OrganizationID: of.id, NewOwnerID: h.who[to].ID})
			if err == nil {
				pending = moved.PendingTransfer
			}
			return err
		}
		in := models.TransferProjectInput{ProjectID: of.id, TargetActorID: &h.who[to].ID}
		if toOrg != nil {
			in.TargetActorID, in.TargetOrganizationID = nil, &toOrg.id
		}
		moved, err := h.projects.TransferProject(ctx, me, in)
		if err == nil {
			pending = moved.PendingTransfer
		}
		return err
	})
	return pending, done
}

// handOverToNobody names no new owner, or two. Whoever asks is told so: it
// says nothing about the project.
func (h *history) handOverToNobody(t *rapid.T, who int, of *place, to int) {
	in := models.TransferProjectInput{ProjectID: of.id}
	if rapid.Bool().Draw(t, "both") {
		in.TargetActorID, in.TargetOrganizationID = &h.who[to].ID, &h.m.places[0].id
	}
	_, _ = h.ask(t, false, who, nil, "hand over "+of.name+" to both or nobody", func(ctx context.Context, me *models.Identity) error {
		_, err := h.projects.TransferProject(ctx, me, in)
		return err
	})
}

func (h *history) someTransfer(t *rapid.T) *transfer {
	return pick(t, "transfer", h.m.transfers, func(x *transfer) bool { return x.status == "pending" })
}

func (h *history) answerTransfer(t *rapid.T) {
	x := h.someTransfer(t)
	if x == nil {
		return
	}
	who, accept := reader(t, x.to), rapid.IntRange(0, 3).Draw(t, "accept") > 0
	allowed := who == x.to && x.status == "pending" && !x.expired
	what := fmt.Sprintf("answer p%d's offer of %s to p%d in %s, yes=%v", x.from, x.of, x.to, x.toOrg, accept)
	if !accept {
		done, _ := h.ask(t, allowed, who, nil, what, func(ctx context.Context, me *models.Identity) error {
			_, err := h.transfers.DeclineTransfer(ctx, me, x.id)
			return err
		})
		if done {
			x.status = "declined"
		}
		return
	}
	// A lot can change in a week.
	allowed = allowed && !x.of.gone && x.of.owner == x.from
	if x.of.isOrg {
		allowed = allowed && x.of.roles[who] != none
	} else if x.toOrg != nil {
		allowed = allowed && !x.toOrg.gone && x.toOrg.owner == x.to
	}
	done, _ := h.ask(t, allowed, who, nil, what, func(ctx context.Context, me *models.Identity) error {
		_, err := h.transfers.AcceptTransfer(ctx, me, x.id, new("1.0"), nil)
		return err
	})
	switch {
	case !done:
	case x.of.isOrg:
		x.status = "accepted"
		h.m.moveOrg(x.of, x.to)
	default:
		x.status = "accepted"
		h.m.moveProject(x.of, x.toOrg, x.to)
	}
}

func (h *history) takeBack(t *rapid.T) {
	x := h.someTransfer(t)
	if rapid.Bool().Draw(t, "anOrg") {
		x = pick(t, "transfer", h.m.transfers, func(x *transfer) bool { return x.of.isOrg && x.status == "pending" && !x.expired })
	}
	if x == nil {
		return
	}
	who := anOwner(t, x.of)
	waiting := h.m.waiting(x.of)
	done, _ := h.ask(t, !x.of.gone && x.of.owner == who && waiting != nil, who, x.of, "take back the offer of "+x.of.name, func(ctx context.Context, me *models.Identity) error {
		if x.of.isOrg {
			return h.transfers.CancelOrganizationTransfer(ctx, me, x.of.id)
		}
		return h.transfers.CancelProjectTransfer(ctx, x.of.id)
	})
	if done {
		waiting.status = "cancelled"
	}
}

// erasable is mostly something that can go and that something was sent for:
// deleting it has to end what waits, and only that.
func (h *history) erasable(t *rapid.T) *place {
	sent := func(p *place) bool {
		for _, inv := range h.m.invitations {
			if inv.to == p {
				return true
			}
		}
		return false
	}
	// An organization that something is offered to, when there is one.
	for _, x := range h.m.transfers {
		if x.status == "pending" && x.toOrg != nil && !x.toOrg.gone && len(h.m.liveProjects(x.toOrg)) == 0 && rapid.Bool().Draw(t, "offeredTo") {
			return x.toOrg
		}
	}
	return pick(t, "of", h.m.places, func(p *place) bool {
		return !p.gone && sent(p) && (!p.isOrg || len(h.m.liveProjects(p)) == 0)
	})
}

func (h *history) erase(t *rapid.T) {
	if rapid.IntRange(0, 2).Draw(t, "really") > 0 {
		return // or nothing would live long
	}
	of := h.erasable(t)
	who := anOwner(t, of)
	allowed := !of.gone && of.owner == who && (!of.isOrg || len(h.m.liveProjects(of)) == 0)
	done, _ := h.ask(t, allowed, who, of, "delete "+of.name, func(ctx context.Context, me *models.Identity) error {
		if of.isOrg {
			return h.orgs.DeleteOrganization(ctx, me, of.id)
		}
		return h.projects.DeleteProject(ctx, me, of.id)
	})
	if !done {
		return
	}
	of.gone = true
	h.m.cancelTransfers(func(x *transfer) bool { return x.of == of || x.toOrg == of || x.of.org == of })
	for _, inv := range h.m.invitations {
		if inv.to == of && inv.status == "pending" {
			inv.status = "revoked"
		}
	}
}

// age lets an invitation or an offer run out.
func (h *history) age(t *rapid.T) {
	if rapid.IntRange(0, 2).Draw(t, "really") > 0 {
		return
	}
	if rapid.Bool().Draw(t, "aTransfer") {
		x := h.someTransfer(t)
		if x == nil {
			return
		}
		x.expired = true
		h.Exec(`UPDATE ownership_transfers SET expires_at = NOW() - INTERVAL '1 second' WHERE id = $1`, x.id)
		return
	}
	inv := h.someInvitation(t)
	if inv == nil {
		return
	}
	inv.expired = true
	h.Exec(`UPDATE invitations SET expires_at = NOW() - INTERVAL '1 second' WHERE id = $1`, inv.id)
}

// begin makes three organizations and three projects, with people in them who
// got there some way or other, and has some invitations and offers sent.
func (h *history) begin(t *rapid.T) {
	for range 3 {
		h.makeOrg(t)
	}
	for range 3 {
		h.makeProject(t)
	}
	for _, p := range h.m.places {
		for who := range people {
			role := power(rapid.IntRange(0, 3).Draw(t, p.name+"Role"))
			if role == none || p.power(who) != none && rapid.Bool().Draw(t, "stays") || who == p.owner {
				continue
			}
			p.roles[who] = role
			table, column := "project_members", "project_id"
			if p.isOrg {
				table, column = "org_members", "organization_id"
			}
			h.Exec(fmt.Sprintf(`INSERT INTO %s (%s, actor_id, role) VALUES ($1, $2, $3)`, table, column), p.id, h.who[who].ID, role.String())
		}
	}
	for range 5 {
		h.invite(t)
	}
	for range 3 {
		h.handOver(t)
	}
}

// ── Check ────────────────────────────────────────────────────────────────

//nolint:dupword // columns that are empty
const ownershipState = `
	SELECT id, NULL::uuid, NULL::uuid, CASE WHEN deleted_at IS NULL THEN 'owner' ELSE 'gone' END, owner_id FROM organizations WHERE id = ANY($1)
	UNION ALL SELECT id, organization_id, NULL, CASE WHEN deleted_at IS NULL THEN 'owner' ELSE 'gone' END, owner_id FROM projects WHERE id = ANY($1)
	UNION ALL SELECT organization_id, NULL, actor_id, role, NULL FROM org_members WHERE organization_id = ANY($1)
	UNION ALL SELECT project_id, NULL, actor_id, role, NULL FROM project_members WHERE project_id = ANY($1)
	UNION ALL SELECT id, NULL, NULL, status, NULL FROM invitations WHERE organization_id = ANY($1) OR project_id = ANY($1)
	UNION ALL SELECT id, NULL, NULL, status, NULL FROM ownership_transfers WHERE organization_id = ANY($1) OR project_id = ANY($1)`

// stored is what the database holds, told as the model tells it.
func (h *history) stored(t *rapid.T) []string {
	name := map[uuid.UUID]string{}
	ids := make([]uuid.UUID, 0, len(h.m.places))
	gone := map[string]bool{}
	for _, p := range h.m.places {
		name[p.id] = p.name
		ids = append(ids, p.id)
	}
	for i, a := range h.who {
		name[a.ID] = fmt.Sprintf("p%d", i)
	}
	for i, inv := range h.m.invitations {
		name[inv.id] = fmt.Sprintf("invitation %d", i)
	}
	for i, x := range h.m.transfers {
		name[x.id] = fmt.Sprintf("transfer %d", i)
	}
	rows, err := h.Pool.Query(t.Context(), ownershipState, ids)
	if err != nil {
		t.Fatalf("read the state: %v", err)
	}
	type fact struct {
		of            uuid.UUID
		org, whom, by *uuid.UUID
		word          string
	}
	facts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (f fact, err error) {
		return f, row.Scan(&f.of, &f.org, &f.whom, &f.word, &f.by)
	})
	if err != nil {
		t.Fatalf("read the state: %v", err)
	}
	var out []string
	for _, f := range facts {
		of := name[f.of]
		switch {
		case f.word == "gone":
			gone[of] = true
			out = append(out, of+" is gone")
		case f.by != nil:
			org := "nobody"
			if f.org != nil {
				org = name[*f.org]
			}
			out = append(out, fmt.Sprintf("%s is owned by %s in %s", of, name[*f.by], org))
		case f.whom != nil:
			out = append(out, fmt.Sprintf("%s has %s as %s", of, name[*f.whom], f.word))
		default:
			out = append(out, fmt.Sprintf("%s is %s", of, f.word))
		}
	}
	// Who was in something that is gone has no power through it.
	out = slices.DeleteFunc(out, func(line string) bool {
		of, _, has := strings.Cut(line, " has ")
		return has && gone[of]
	})
	slices.Sort(out)
	return out
}

// check compares all the database holds with the model (O3, O5, O6), and
// then what one person sees of one place (O1, O7).
func (h *history) check(t *rapid.T) {
	want, got := h.m.state(), h.stored(t)
	if !slices.Equal(want, got) {
		var diff []string
		for _, l := range want {
			if !slices.Contains(got, l) {
				diff = append(diff, "  want: "+l)
			}
		}
		for _, l := range got {
			if !slices.Contains(want, l) {
				diff = append(diff, "  got:  "+l)
			}
		}
		t.Fatalf("O3/O5/O6: the database disagrees with the laws:\n%s", strings.Join(diff, "\n"))
	}
	who, of := someone(t, "looks"), h.somewhere(t, "at")
	roles := map[uuid.UUID]string{}
	sees, _ := h.ask(t, of.power(who) >= member, who, of, "see who is in "+of.name, func(ctx context.Context, _ *models.Identity) error {
		if of.isOrg {
			list, err := h.members.ListOrganizationMembers(ctx, of.id)
			for _, m := range list {
				roles[m.ActorID] = m.Role.String()
			}
			return err
		}
		list, err := h.members.ListProjectMembers(ctx, of.id)
		for _, m := range list {
			roles[m.ActorID] = m.Role.String()
		}
		return err
	})
	if !sees {
		return
	}
	for i, a := range h.who {
		want := of.power(i).String()
		if want == "none" {
			want = ""
		}
		if roles[a.ID] != want {
			t.Fatalf("O1: %s lists p%d as %q, want %q", of.name, i, roles[a.ID], want)
		}
	}
}

func TestOwnershipOracle(t *testing.T) {
	w := newTown(t)
	rapid.Check(t, func(t *rapid.T) {
		h := &history{town: w}
		w.legal.Required = false
		h.begin(t)
		actions := map[string]func(*rapid.T){
			"makeOrg":          h.makeOrg,
			"makeProject":      h.makeProject,
			"invite":           h.invite,
			"answerInvitation": h.answerInvitation,
			"manageInvitation": h.manageInvitation,
			"changeRole":       h.changeRole,
			"turnOnSender":     h.turnOnSender,
			"remove":           h.remove,
			"removeNobody":     h.removeNobody,
			"leave":            h.leave,
			"handOver":         h.handOver,
			"answerTransfer":   h.answerTransfer,
			"takeBack":         h.takeBack,
			"erase":            h.erase,
			"age":              h.age,
			"":                 h.check,
		}
		for range 2 { // twice as long as rapid makes them
			t.Repeat(actions)
		}
	})
}
