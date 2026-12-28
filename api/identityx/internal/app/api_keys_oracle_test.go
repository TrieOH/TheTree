package app

// Oracle: API keys.
//
// Owns what an API key can do, who makes and ends one, and when it stops by
// itself. It makes up long histories of keys in three projects, with their
// services, machines and users, and the accounts that run them. It calls the
// real operations over a real database, and compares the answer, then every
// key, ban and notice stored, and then whether each key works, with a model
// that applies the laws the simple way.
//
// Laws (approved by Sophia Hoffmann, MintzyG, 2026-12-26). There is one kind
// of key. Its actor is a service, a machine or a user of a project:
//
//  K1  Only the exact secret works. It is shown once and never stored.
//
//  K2  A revoked or expired key never works again.
//
//  K3  A key is its actor, and never gets more than that actor has.
//
//  K4  Only project actors have keys. IdentityX accounts don't.
//
//  K5  A key works only in its own project.
//
//  K6  It stops while its project is deleted, paused or banned, or its actor
//      is banned or closed. It works again if that is undone.
//
//  K7  Admins and owners of the project, signed in, list and revoke every key
//      in it. They make them only for services and machines.
//
//  K8  Services and machines make, list and revoke keys only for their
//      project's users.
//
//  K9  Services and machines ban users of their project, but lift only a ban
//      that a service or machine made. Admins and owners lift any.
//
//  K10 In IdentityX a user's key can't see other users, change the account,
//      make keys or name somebody's IP.
//
//  K11 Revoking a key can also revoke the keys made with it.
//
//  K12 Changing or resetting a password can also revoke that user's keys.
//
//  K13 Removing a member can also revoke the keys of services and machines
//      they made there. When they leave, close their account or get banned,
//      those keys stay, and the project's owner is told.
//
//  K14 A refused request changes nothing, and another project's key looks
//      like one that doesn't exist.
//
// Limits (what this oracle does not check, and why):
//   - The app checks that a key is of its own project with the Go SDK, which
//     has its own test for it.
//   - Another running instance still takes a stopped key for 30 seconds. Here
//     there is one; a key it remembers is only tried for making another.
//   - Who may remove whom is the ownership oracle's.
//   - The routes that take no key at all, like the account's own, say so in
//     the spec.
//   - Requests go one at a time.
//   - Keys expire by aging rows, not by waiting.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/db"
	"IdentityX/internal/features/members"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/ops"
	"IdentityX/models"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/cache"
	"github.com/TrieOH/ts/kit/types"
	"github.com/jackc/pgx/v5"
	"pgregory.net/rapid"
)

// ── Model ────────────────────────────────────────────────────────────────

// site is a project. A personal one has no organization.
type site struct {
	name         string
	id           uuid.UUID
	owner        *actor
	org          *club
	roles        map[*actor]models.ProjectRole // given in it directly
	gone, banned bool
}

type club struct {
	id    uuid.UUID
	roles map[*actor]models.ProjectRole
}

// there is whether anybody finds the project.
func (p *site) there() bool { return !p.gone && !p.paused() }

func (p *site) paused() bool { return p.org == nil && p.owner.closed }

func (p *site) open() bool {
	return p.there() && !p.banned && (p.org != nil || p.owner.ban == nil)
}

func (p *site) admin(a *actor) bool {
	return p.roles[a].Rank() >= models.ProjectRoleAdmin.Rank() ||
		p.org != nil && p.org.roles[a].Rank() >= models.ProjectRoleAdmin.Rank()
}

// actor is somebody with an account of IdentityX, or in a project.
type actor struct {
	name   string
	id     uuid.UUID
	email  string
	kind   models.ActorType
	in     *site // nil for IdentityX itself
	closed bool
	ban    *sentence
}

type sentence struct{ by *actor }

func (a *actor) person() bool { return a.kind == models.HumanActorType }

func (a *actor) active() bool { return !a.closed && a.ban == nil }

// secretKey is an API key.
type secretKey struct {
	name          string // in this history
	label         string // stored, "" for none
	id            uuid.UUID
	raw           string
	of, by        *actor
	with          *secretKey
	revoked, over bool
	expires       bool
	revokedAt     *time.Time       // as first stored
	remembered    *models.Identity // by an instance that looked it up before
}

// refusal is why the key doesn't work, "" when it does (K2, K6).
func (k *secretKey) refusal() string {
	switch {
	case k.revoked || !k.of.active() || !k.of.in.open():
		return "invalid-api-key"
	case k.over:
		return "api-key-expired"
	}
	return ""
}

// notice tells a project's owner of the keys that somebody left (K13).
type notice struct {
	to, left *actor
	in       *site
	keys     int
}

// ── Driver ───────────────────────────────────────────────────────────────

type keyHouse struct {
	*house

	projects *projects.Operations
	members  *members.Operations
	orgs     *organizations.Operations
	profiles *profiles.Operations
	hash     string
}

// keyring is one history. Of the getting-in oracle's it only uses do.
type keyring struct {
	*entry

	at      *keyHouse
	sites   []*site
	actors  []*actor
	keys    []*secretKey
	notices []notice
}

func newKeyHouse(t *testing.T) *keyHouse {
	t.Helper()
	w := newHouse(t)
	legal := ops.Legal(w.World)
	moves := ops.Transfers(w.World, legal)
	hash, err := crypto.Hash(string(secret(1)), crypto.Default)
	if err != nil {
		t.Fatal(err)
	}
	return &keyHouse{
		house:    w,
		projects: projects.New(projects.Deps{Members: ops.Members(w.World), DB: w.DB, Authz: w.Authz, Audit: w.Audit, Legal: legal, Transfers: moves}),
		orgs:     organizations.New(organizations.Deps{Members: ops.Members(w.World), DB: w.DB, Authz: w.Authz, Audit: w.Audit, Transfers: moves}),
		members:  members.New(members.Deps{DB: w.DB, Authz: w.Authz, Rules: ops.Members(w.World), Audit: w.Audit}),
		profiles: profiles.New(profiles.Deps{DB: w.DB, Authz: w.Authz}),
		hash:     hash,
	}
}

func (h *keyring) actor(name string, kind models.ActorType, in *site) *actor {
	a := &actor{name: name, kind: kind, in: in, email: fmt.Sprintf("%s@k%d.test", name, h.story)}
	edits := []func(*db.RegisterActorParams){testsetup.OfType(kind), testsetup.Verified}
	if a.person() {
		edits = append(edits, testsetup.WithHash(h.at.hash))
	}
	if in != nil {
		edits = append(edits, testsetup.InProject(in.id))
	}
	a.id = h.Actor(a.email, edits...).ID
	h.actors = append(h.actors, a)
	return a
}

func (h *keyring) site(name string, owner *actor, org *club, roles map[*actor]models.ProjectRole) {
	p := &site{name: name, owner: owner, org: org, roles: map[*actor]models.ProjectRole{}}
	var in *models.Organization
	if org != nil {
		in = &models.Organization{ID: org.id}
	}
	made := h.Project(&models.Actor{ID: owner.id}, in, p.name)
	p.id = made.ID
	h.SigningKey(&p.id)
	for a, role := range roles {
		h.ProjectMember(made, &models.Actor{ID: a.id}, role)
		p.roles[a] = role
	}
	h.sites = append(h.sites, p)
}

// begin starts with keys of every sort already made, by the rules.
func (h *keyring) begin(t *rapid.T) {
	ana, bob := h.actor("ana", models.HumanActorType, nil), h.actor("bob", models.HumanActorType, nil)
	cleo, dave := h.actor("cleo", models.HumanActorType, nil), h.actor("dave", models.HumanActorType, nil)
	made := h.Org(&models.Actor{ID: ana.id}, fmt.Sprintf("club%d", h.story))
	org := &club{id: made.ID, roles: map[*actor]models.ProjectRole{ana: models.ProjectRoleOwner, bob: models.ProjectRoleAdmin}}
	h.OrgMember(made, &models.Actor{ID: bob.id}, models.OrganizationRoleAdmin)
	type roles = map[*actor]models.ProjectRole
	h.site("shop", ana, org, roles{cleo: models.ProjectRoleAdmin, dave: models.ProjectRoleMember})
	h.site("stall", bob, nil, roles{bob: models.ProjectRoleOwner, ana: models.ProjectRoleAdmin, cleo: models.ProjectRoleAdmin, dave: models.ProjectRoleMember})
	h.site("kiosk", ana, org, nil)
	for _, p := range h.sites {
		server := h.actor(p.name+"-service", models.ServiceActorType, p)
		maria := h.actor(p.name+"-maria", models.HumanActorType, p)
		boss := oneOf(t, "boss", h.those(p.admin), p.admin)
		k := h.make(t, caller{who: boss}, p, server, false)
		h.make(t, caller{who: server, key: k}, p, maria, false)
		if p.name[0] == 'k' {
			continue // only here to be another project
		}
		machine := h.actor(p.name+"-machine", models.MachineActorType, p)
		h.make(t, caller{who: boss}, p, machine, true)
		h.actor(p.name+"-joao", models.HumanActorType, p)
	}
}

func (h *keyring) those(fits func(*actor) bool) []*actor {
	var some []*actor
	for _, a := range h.actors {
		if fits(a) {
			some = append(some, a)
		}
	}
	return some
}

// caller is who makes a request: somebody signed in, or a key.
type caller struct {
	who *actor
	key *secretKey
	// stale is a key that was revoked on another instance, which this one
	// still takes.
	stale bool
}

func (c caller) String() string {
	switch {
	case c.key == nil:
		return c.who.name
	case c.stale:
		return "remembered " + c.key.name
	}
	return c.key.name
}

// sort is what the tally counts callers by.
func (c caller) sort() string {
	switch {
	case c.who.in == nil:
		return "account"
	case c.who.person() && c.key == nil:
		return "user"
	case c.who.person():
		return "user's key"
	}
	return "service"
}

// backendOf is whether it is one of the project's services and machines.
func (c caller) backendOf(p *site) bool { return !c.who.person() && c.who.in == p }

func signedIn(a *actor) *models.Identity {
	id := &models.Identity{
		Sub:         models.Subject{ID: a.id, Email: &a.email, Type: a.kind},
		Cred:        models.Credential{Type: models.TokenCredentialType},
		HasPassword: true,
	}
	if a.in != nil {
		id.Sub.ProjectID = &a.in.id
	}
	return id
}

// ask makes a request. A key that doesn't work is refused before anything
// else.
func (h *keyring) ask(t *rapid.T, name string, c caller, what, want string, request func(ctx context.Context, me *models.Identity) error) bool {
	t.Helper()
	if c.key != nil && !c.stale && c.key.refusal() != "" {
		want = c.key.refusal()
	}
	return h.do(t, name+" by "+c.sort(), c.String()+" "+what, want, func(ctx context.Context) error {
		switch {
		case c.stale:
			ctx = models.WithIdentity(ctx, c.key.remembered)
		case c.key != nil:
			var err error
			ctx, err = h.sessions.APIKey(ctx, c.key.raw)
			if err != nil {
				return err
			}
		default:
			ctx = models.WithIdentity(ctx, signedIn(c.who))
		}
		return request(ctx, testsetup.Caller(ctx))
	})
}

// ── Picks ────────────────────────────────────────────────────────────────

func (h *keyring) aSite(t *rapid.T) *site {
	return oneOf(t, "site", h.sites, func(p *site) bool { return p.open() && p.name[0] != 'k' })
}

func (h *keyring) aKey(t *rapid.T, likely func(*secretKey) bool) *secretKey {
	return oneOf(t, "key", h.keys, func(k *secretKey) bool { return k.refusal() == "" && likely(k) })
}

// aCaller is mostly somebody who may look after the project's keys.
func (h *keyring) aCaller(t *rapid.T, p *site) caller {
	switch rapid.IntRange(0, 9).Draw(t, "caller") {
	case 0, 1, 2, 3:
		if who := oneOf(t, "who", h.those(func(a *actor) bool { return a.in == nil && a.active() }), p.admin); who != nil {
			return caller{who: who}
		}
	case 4:
		users := h.those(func(a *actor) bool { return a.in != nil && a.person() && a.active() && a.in.open() })
		if len(users) > 0 {
			return caller{who: oneOf(t, "user", users, func(a *actor) bool { return a.in == p })}
		}
	case 5:
		k := h.aKey(t, func(k *secretKey) bool { return k.of.person() && k.of.in == p })
		return caller{who: k.of, key: k}
	}
	k := h.aKey(t, func(k *secretKey) bool { return !k.of.person() && k.of.in == p })
	return caller{who: k.of, key: k}
}

// barred is why the caller may not look after the project's keys and users,
// "" when they may (K5, K7, K8, K10).
func barred(c caller, p *site) string {
	switch {
	case !p.there():
		return "not-found"
	case c.backendOf(p) || c.who.in == nil && p.admin(c.who):
		return ""
	}
	return "insufficient-role"
}

// ── Keys ─────────────────────────────────────────────────────────────────

func (h *keyring) makeKey(t *rapid.T) {
	p := h.aSite(t)
	c := h.aCaller(t, p)
	of := oneOf(t, "of", h.actors, func(a *actor) bool { return a.in == p && a.person() == c.backendOf(p) })
	h.make(t, c, p, of, chance(t, "expires", 3))
}

// restock makes sure a project has a service with a key that works, which
// makes one for a user.
func (h *keyring) restock(t *rapid.T) {
	p := h.sites[rapid.IntRange(0, 1).Draw(t, "site")]
	bosses := h.those(func(a *actor) bool { return a.active() && p.admin(a) })
	if !p.open() || len(bosses) == 0 {
		return
	}
	of := oneOf(t, "server", h.those(func(a *actor) bool { return a.in == p && !a.person() }), func(*actor) bool { return true })
	k := h.make(t, caller{who: bosses[rapid.IntRange(0, len(bosses)-1).Draw(t, "boss")]}, p, of, false)
	users := h.those(func(a *actor) bool { return a.in == p && a.person() })
	h.make(t, caller{who: of, key: k}, p, users[rapid.IntRange(0, len(users)-1).Draw(t, "user")], rapid.Bool().Draw(t, "expires"))
}

// makeLate is a revoked key that another instance still takes, making one.
func (h *keyring) makeLate(t *rapid.T) {
	k := oneOf(t, "key", h.keys, func(k *secretKey) bool { return k.revoked && !k.of.person() && k.of.in.open() })
	if k.of.person() || k.over || k.remembered == nil { // nil when it was made while it couldn't work
		return
	}
	users := h.those(func(a *actor) bool { return a.in == k.of.in && a.person() })
	h.make(t, caller{who: k.of, key: k, stale: true}, k.of.in, users[rapid.IntRange(0, len(users)-1).Draw(t, "of")], false)
}

func (h *keyring) make(t *rapid.T, c caller, p *site, of *actor, expires bool) *secretKey {
	want := barred(c, p)
	switch {
	case want != "":
	case of.in != p: // K4, K5
		want = "not-found"
	case of.person() != c.backendOf(p): // K7, K8
		want = "insufficient-role"
	case c.stale && c.key.revoked: // K2
		want = "invalid-api-key"
	}
	var expiry *time.Time
	if expires {
		expiry = new(time.Now().Add(24 * time.Hour).Truncate(time.Microsecond))
	}
	name := "make a user's key"
	if !of.person() {
		name = "make a service's key"
	}
	if c.stale {
		name = "make with a remembered key"
	}
	var label *string
	if !chance(t, "unnamed", 4) {
		label = new(fmt.Sprintf("key %d", len(h.keys)+1))
	}
	var out *models.CreateAPIKeyResponse
	if !h.ask(t, name, c, "for "+of.name+" in "+p.name, want, func(ctx context.Context, me *models.Identity) (err error) {
		out, err = h.house.keys.CreateAPIKey(ctx, me, of.id, label, new("test"), expiry, p.id)
		return err
	}) {
		return nil
	}
	k := &secretKey{name: fmt.Sprintf("k%d(%s)", len(h.keys)+1, of.name), id: out.Key.ID, raw: out.RawKey, of: of, by: c.who, expires: expires}
	if label != nil {
		k.label = *label
	}
	if c.backendOf(p) {
		k.with = c.key
	}
	stored := testsetup.Read[string](h.World, `SELECT string_agg(r, ' ') FROM (
		SELECT k::text AS r FROM api_keys k WHERE id = $1 UNION ALL SELECT a::text FROM audit_log a WHERE target_id = $1) all_of_it`, k.id)
	if strings.Contains(stored, k.raw[len(k.raw)-64:]) {
		t.Fatalf("K1: the secret of %s is stored", k.name)
	}
	h.keys = append(h.keys, k)
	if k.refusal() == "" {
		ctx, err := h.sessions.APIKey(context.Background(), k.raw)
		if err != nil {
			t.Fatalf("the new key %s doesn't work: %v", k.name, err)
		}
		k.remembered = testsetup.Caller(ctx)
	}
	return k
}

func (h *keyring) revoke(t *rapid.T) {
	p := h.aSite(t)
	c := h.aCaller(t, p)
	k := h.aKey(t, func(k *secretKey) bool { return k.of.in == p && (k.of.person() || !c.backendOf(p)) })
	h.end(t, c, p, k, rapid.Bool().Draw(t, "leaked"))
}

// clean is an admin revoking a service's key that made others.
func (h *keyring) clean(t *rapid.T) {
	k := oneOf(t, "key", h.keys, func(k *secretKey) bool {
		return k.of.in.there() && slices.ContainsFunc(h.keys, func(m *secretKey) bool { return m.with == k && !m.revoked })
	})
	bosses := h.those(func(a *actor) bool { return a.active() && k.of.in.admin(a) })
	if len(bosses) > 0 {
		h.end(t, caller{who: bosses[rapid.IntRange(0, len(bosses)-1).Draw(t, "who")]}, k.of.in, k, rapid.Bool().Draw(t, "leaked"))
	}
}

func (h *keyring) end(t *rapid.T, c caller, p *site, k *secretKey, leaked bool) {
	want := barred(c, p)
	if want == "" && (k.of.in != p || c.backendOf(p) && !k.of.person()) { // K8, K14
		want = "not-found"
	}
	name, tick := "revoke", &leaked
	if leaked {
		name = "revoke leaked"
	} else if chance(t, "untold", 2) {
		tick = nil
	}
	if h.ask(t, name, c, k.name+" in "+p.name, want, func(ctx context.Context, _ *models.Identity) error {
		return h.house.keys.RevokeAPIKey(ctx, p.id, k.id, tick)
	}) {
		k.revoked = true
		h.revokeThose(func(m *secretKey) bool { return leaked && m.with == k }) // K11
	}
}

func (h *keyring) revokeThose(which func(*secretKey) bool) {
	for _, k := range h.keys {
		if which(k) {
			k.revoked = true
		}
	}
}

func (h *keyring) list(t *rapid.T) {
	p := h.aSite(t)
	c := h.aCaller(t, p)
	var only *actor
	var id *uuid.UUID
	if chance(t, "only", 3) {
		only = oneOf(t, "of", h.actors, func(a *actor) bool { return a.in == p })
		id = &only.id
	}
	var got []models.APIKey
	if !h.ask(t, "list", c, "the keys of "+p.name, barred(c, p), func(ctx context.Context, _ *models.Identity) (err error) {
		got, err = h.house.keys.ListAPIKeys(ctx, p.id, id)
		return err
	}) {
		return
	}
	var want, listed []string
	for _, k := range h.keys {
		if k.of.in == p && (only == nil || k.of == only) && (k.of.person() || !c.backendOf(p)) {
			want = append(want, k.id.String())
		}
	}
	for _, k := range got {
		listed = append(listed, k.ID.String())
	}
	slices.Sort(want)
	slices.Sort(listed)
	if !slices.Equal(want, listed) {
		t.Fatalf("K7/K8: %s sees the keys %v of %s, want %v", c, listed, p.name, want)
	}
}

// forge tries a secret that is almost right (K1).
func (h *keyring) forge(t *rapid.T) {
	k, other := h.aKey(t, func(*secretKey) bool { return true }), h.aKey(t, func(*secretKey) bool { return true })
	raw := k.raw
	switch rapid.IntRange(0, 3).Draw(t, "how") {
	case 0:
		last := "x"
		if strings.HasSuffix(raw, last) {
			last = "y"
		}
		raw = raw[:len(raw)-1] + last
	case 1:
		raw = raw[:len(raw)-1]
	case 2:
		raw += "x"
	default:
		if k == other {
			return
		}
		raw = raw[:len(raw)-64] + other.raw[len(other.raw)-64:]
	}
	h.do(t, "forge", k.name, "invalid-api-key", func(ctx context.Context) error {
		_, err := h.sessions.APIKey(ctx, raw)
		return err
	})
}

func (h *keyring) expire(t *rapid.T) {
	k := h.aKey(t, func(k *secretKey) bool { return k.expires })
	if !k.expires || k.over {
		return
	}
	h.Exec(`UPDATE api_keys SET expires_at = $2 WHERE id = $1`, k.id, time.Now().Add(-time.Second))
	cache.Forget(context.Background(), cachetags.ApiKeys)
	k.over = true
}

// look is what somebody with a key tries in IdentityX itself (K3, K5, K10).
func (h *keyring) look(t *rapid.T) {
	p := h.aSite(t)
	c := h.aCaller(t, p)
	other := oneOf(t, "other", h.those(func(a *actor) bool { return a.in == p }), func(a *actor) bool { return a.person() && a != c.who })
	may := "insufficient-role"
	if !p.there() && c.who.in != p {
		may = "not-found"
	}
	if c.who.in == nil {
		return // members read them too, which is another oracle's
	}
	reads := may
	if c.backendOf(p) {
		reads = ""
	}
	switch rapid.IntRange(0, 4).Draw(t, "what") {
	case 0:
		h.ask(t, "list users", c, "in "+p.name, reads, func(ctx context.Context, _ *models.Identity) error {
			_, err := h.house.actors.ListActors(ctx, p.id)
			return err
		})
	case 1:
		if other == c.who {
			reads = ""
		}
		h.ask(t, "read a user", c, other.name, reads, func(ctx context.Context, me *models.Identity) error {
			_, err := h.house.actors.GetActor(ctx, me, other.id, p.id)
			return err
		})
	case 2:
		h.ask(t, "find by email", c, other.name, reads, func(ctx context.Context, _ *models.Identity) error {
			_, err := h.house.actors.GetActorByEmail(ctx, other.email, p.id)
			return err
		})
	case 3:
		h.ask(t, "read some users", c, other.name, reads, func(ctx context.Context, _ *models.Identity) error {
			_, err := h.house.actors.BatchGetActors(ctx, p.id, []uuid.UUID{other.id})
			return err
		})
	default:
		h.ask(t, "make an actor", c, "in "+p.name, may, func(ctx context.Context, _ *models.Identity) error {
			_, err := h.house.actors.CreateActor(ctx, models.CreateActorInput{ProjectID: &p.id, Type: models.ServiceActorType, AuthMethod: models.APIKeyAuthMethod})
			return err
		})
	}
}

// profile is a user, or their key, editing their own profile (K10).
func (h *keyring) profile(t *rapid.T) {
	k := h.aKey(t, func(k *secretKey) bool { return k.of.person() })
	if !k.of.person() || !k.of.active() || !k.of.in.open() {
		return
	}
	c, want := caller{who: k.of, key: k}, "insufficient-role"
	if rapid.Bool().Draw(t, "signedIn") {
		c, want = caller{who: k.of}, ""
	}
	h.ask(t, "edit their profile", c, "", want, func(ctx context.Context, me *models.Identity) error {
		_, err := h.at.profiles.UpsertProjectProfile(ctx, me, models.UpsertProfileInput{ActorID: k.of.id, Profile: json.RawMessage(`{}`)}, k.of.in.id)
		return err
	})
}

// ── People ───────────────────────────────────────────────────────────────

// banUser bans one of a project's users, or lifts the ban.
func (h *keyring) banUser(t *rapid.T) {
	p, lift := h.aSite(t), rapid.Bool().Draw(t, "lift")
	c := h.aCaller(t, p)
	a := oneOf(t, "user", h.actors, func(a *actor) bool {
		return a.in == p && a.person() && (a.ban != nil) == lift && a != c.who
	})
	if lift {
		h.liftBan(t, c, p, a)
		return
	}
	if chance(t, "aServer", 5) {
		a = oneOf(t, "server", h.actors, func(a *actor) bool { return a.in == p && !a.person() })
	}
	want := barred(c, p)
	switch {
	case want != "":
	case a.in != p:
		want = "not-found"
	case !a.person():
		want = "not-bannable"
	case a.ban != nil:
		want = "already-banned"
	}
	if h.ask(t, "ban a user", c, a.name+" in "+p.name, want, func(ctx context.Context, me *models.Identity) error {
		_, err := h.moderation.BanProjectUser(ctx, me, p.id, a.id, "Broke the rules.")
		return err
	}) {
		a.ban = &sentence{by: c.who}
	}
}

func (h *keyring) liftBan(t *rapid.T, c caller, p *site, a *actor) {
	want, name := barred(c, p), "lift a service's ban"
	if a.ban != nil && a.ban.by.person() {
		name = "lift an admin's ban"
	}
	switch {
	case want != "":
	case a.in != p || a.ban == nil:
		want = "not-found"
	case c.backendOf(p) && a.ban.by.person(): // K9
		want = "banned-by-admin"
	}
	if h.ask(t, name, c, "of "+a.name+" in "+p.name, want, func(ctx context.Context, me *models.Identity) error {
		return h.moderation.UnbanProjectUser(ctx, me, p.id, a.id)
	}) {
		a.ban = nil
	}
}

// newPassword changes or resets a password, with the tick or without (K12).
func (h *keyring) newPassword(t *rapid.T) {
	a := oneOf(t, "who", h.those(func(a *actor) bool { return a.person() && a.active() && (a.in == nil || a.in.open()) }), func(a *actor) bool {
		return slices.ContainsFunc(h.keys, func(k *secretKey) bool { return k.of == a && !k.revoked })
	})
	if a == nil {
		return
	}
	tick, wrong := rapid.Bool().Draw(t, "tick"), chance(t, "wrong", 4)
	set := h.changePassword
	if rapid.Bool().Draw(t, "reset") {
		set = h.resetPassword
	}
	if set(t, a, tick, wrong) && tick {
		h.revokeThose(func(k *secretKey) bool { return k.of == a })
	}
}

func (h *keyring) resetPassword(t *rapid.T, a *actor, tick, wrong bool) bool {
	want := ""
	if wrong {
		want = whatever
	}
	return h.do(t, "reset a password", fmt.Sprintf("%s, tick %v", a.name, tick), want, func(ctx context.Context) error {
		var in *uuid.UUID
		if a.in != nil {
			in = &a.in.id
		}
		token, _, err := h.action.Mint(ctx, models.PasswordResetActionTokenPurpose, a.id, in)
		if err != nil {
			return err
		}
		if wrong {
			token += "x"
		}
		return h.authn.PostResetPassword(ctx, models.ResetPasswordInput{Token: token, Password: secret(1), RevokeAPIKeys: &tick})
	})
}

func (h *keyring) changePassword(t *rapid.T, a *actor, tick, wrong bool) bool {
	current, want := secret(1), ""
	if wrong {
		current, want = secret(2), "invalid-current-password"
	}
	return h.do(t, "change a password", fmt.Sprintf("%s, tick %v", a.name, tick), want, func(ctx context.Context) error {
		return h.authn.PostChangePassword(ctx, signedIn(a), models.ChangePasswordInput{CurrentPassword: string(current), NewPassword: secret(1), RevokeAPIKeys: &tick})
	})
}

// madeBy is whether it is a service's or machine's key that somebody made.
func madeBy(k *secretKey, a *actor) bool { return k.by == a && !k.of.person() }

// tell is the notices of an account that goes from the projects where it
// holds (K13).
func (h *keyring) tell(left *actor, where func(*site) bool) {
	for _, p := range h.sites {
		n := 0
		for _, k := range h.keys {
			if k.of.in == p && madeBy(k, left) && !k.revoked && !k.over {
				n++
			}
		}
		if n > 0 && where(p) && !p.gone && p.owner != left && p.owner.active() {
			h.notices = append(h.notices, notice{to: p.owner, left: left, in: p, keys: n})
		}
	}
}

func anywhere(*site) bool { return true }

// goes takes a member out of a project or of the organization: they leave, or
// somebody removes them.
func (h *keyring) goes(t *rapid.T) {
	type spot struct {
		p *site
		a *actor
	}
	var spots []spot
	for _, a := range h.actors {
		for _, p := range h.sites {
			if _, in := p.roles[a]; in && p.owner != a && p.there() {
				spots = append(spots, spot{p, a})
			}
		}
	}
	org := h.sites[0].org
	inOrg := h.those(func(a *actor) bool { return org.roles[a] == models.ProjectRoleAdmin })
	for _, a := range inOrg {
		spots = append(spots, spot{nil, a})
	}
	if len(spots) == 0 {
		return
	}
	at := oneOf(t, "spot", spots, func(s spot) bool {
		return slices.ContainsFunc(h.keys, func(k *secretKey) bool { return madeBy(k, s.a) && !k.revoked && (s.p == nil || k.of.in == s.p) })
	})
	where, roles, owner, name := func(p *site) bool { return p.org != nil }, org.roles, h.sites[0].owner, "the organization"
	if at.p != nil {
		where, roles, owner, name = func(p *site) bool { return p == at.p }, at.p.roles, at.p.owner, at.p.name
	}
	h.goesFrom(t, at.p, at.a, club{id: org.id, roles: roles}, owner, name, where)
}

// goesFrom takes a out of a project, or of the organization when from is nil.
// where holds for the projects that at is about.
func (h *keyring) goesFrom(t *rapid.T, from *site, a *actor, at club, owner *actor, name string, where func(*site) bool) {
	if a.active() && rapid.Bool().Draw(t, "leaves") {
		if h.do(t, "leave", a.name+" "+name, "", func(ctx context.Context) error {
			me := signedIn(a)
			ctx = models.WithIdentity(ctx, me)
			if from == nil {
				return h.at.members.LeaveOrganization(ctx, me, at.id)
			}
			return h.at.members.LeaveProject(ctx, me, from.id)
		}) {
			h.tell(a, where)
			delete(at.roles, a)
		}
		return
	}
	by, tick, want := owner, rapid.Bool().Draw(t, "tick"), ""
	if dave := h.actors[3]; chance(t, "by a member", 4) && dave != a && at.roles[dave].Rank() < models.ProjectRoleAdmin.Rank() && (from == nil || !from.admin(dave)) {
		by, want = dave, whatever // a member removes nobody
	}
	if !by.active() {
		return
	}
	if h.do(t, "remove", fmt.Sprintf("%s from %s, by %s, tick %v", a.name, name, by.name, tick), want, func(ctx context.Context) error {
		me := signedIn(by)
		ctx = models.WithIdentity(ctx, me)
		if from == nil {
			return h.at.members.RemoveOrganizationMember(ctx, me, models.RemoveOrganizationMemberInput{OrganizationID: at.id, ActorEmail: types.Email(a.email), RevokeAPIKeys: &tick})
		}
		return h.at.members.RemoveProjectMember(ctx, me, models.RemoveProjectMemberInput{ProjectID: from.id, ActorEmail: types.Email(a.email), RevokeAPIKeys: &tick})
	}) {
		delete(at.roles, a)
		if tick {
			h.revokeThose(func(k *secretKey) bool { return madeBy(k, a) && where(k.of.in) })
		}
	}
}

// joins gives somebody who is out of a project, or of the organization, a role
// in it again.
func (h *keyring) joins(t *rapid.T) {
	a, org := h.actors[rapid.IntRange(0, 3).Draw(t, "who")], h.sites[0].org
	if chance(t, "organization", 3) {
		if org.roles[a] == "" {
			h.OrgMember(&models.Organization{ID: org.id}, &models.Actor{ID: a.id}, models.OrganizationRoleAdmin)
			org.roles[a] = models.ProjectRoleAdmin
		}
		return
	}
	p := h.sites[rapid.IntRange(0, 1).Draw(t, "site")]
	if p.roles[a] == "" {
		h.ProjectMember(&models.Project{ID: p.id}, &models.Actor{ID: a.id}, models.ProjectRoleAdmin)
		p.roles[a] = models.ProjectRoleAdmin
	}
}

// banAccount bans an account of IdentityX, or lifts the ban.
func (h *keyring) banAccount(t *rapid.T) {
	a, me := h.actors[rapid.IntRange(0, 3).Draw(t, "who")], signedIn(&actor{id: h.admin.ID, kind: models.HumanActorType})
	if a.ban != nil {
		if h.do(t, "unban an account", a.name, "", func(ctx context.Context) error {
			return h.moderation.UnbanPlatformUser(models.WithIdentity(ctx, me), me, a.id)
		}) {
			a.ban = nil
		}
		return
	}
	if !chance(t, "ban", 3) {
		return // a history where everybody is banned teaches little
	}
	if h.do(t, "ban an account", a.name, "", func(ctx context.Context) error {
		_, err := h.moderation.BanPlatformUser(models.WithIdentity(ctx, me), me, a.id, "Broke the rules.")
		return err
	}) {
		h.tell(a, anywhere)
		a.ban = &sentence{by: &actor{kind: models.HumanActorType}}
	}
}

// close closes an account, or signs in to one again.
func (h *keyring) close(t *rapid.T) {
	people := h.those(func(a *actor) bool {
		return a.person() && a.ban == nil && a != h.actors[0] && (a.in == nil || a.in.open())
	})
	a := oneOf(t, "who", people, func(a *actor) bool { return a.closed })
	if a == nil {
		return
	}
	if a.closed {
		if h.do(t, "come back", a.name, "", func(ctx context.Context) error {
			in := models.IDXLoginInput{Email: types.Email(a.email), Password: secret(1)}
			if a.in != nil {
				in.ProjectID = &a.in.id
			}
			_, err := h.authn.PostLogin(ctx, in)
			return err
		}) {
			a.closed = false
		}
		return
	}
	if !chance(t, "close", 2) {
		return
	}
	names := []string{}
	for _, p := range h.sites {
		if p.org == nil && p.owner == a && !p.gone {
			names = append(names, p.name)
		}
	}
	if h.do(t, "close an account", a.name, "", func(ctx context.Context) error {
		return h.authn.PostDeactivate(ctx, signedIn(a), &names)
	}) {
		h.tell(a, anywhere)
		a.closed = true
	}
}

// closeSite bans a project, lifts that, or deletes it.
func (h *keyring) closeSite(t *rapid.T) {
	p := h.sites[rapid.IntRange(0, 1).Draw(t, "site")]
	if !p.there() {
		return
	}
	if chance(t, "delete", 5) && p.owner.active() {
		if h.do(t, "delete a project", p.name, "", func(ctx context.Context) error {
			me := signedIn(p.owner)
			return h.at.projects.DeleteProject(models.WithIdentity(ctx, me), me, p.id)
		}) {
			p.gone = true
		}
		return
	}
	if !p.banned && !chance(t, "ban", 3) {
		return
	}
	me := signedIn(&actor{id: h.admin.ID, kind: models.HumanActorType})
	if h.do(t, "ban a project, or lift it", p.name, "", func(ctx context.Context) error {
		ctx = models.WithIdentity(ctx, me)
		if p.banned {
			return h.moderation.UnbanProject(ctx, me, p.id)
		}
		_, err := h.moderation.BanProject(ctx, me, p.id, "Broke the rules.")
		return err
	}) {
		p.banned = !p.banned
	}
}

// ── Check ────────────────────────────────────────────────────────────────

func (h *keyring) check(t *rapid.T) {
	h.Jobs.Take()
	want, got := h.modelledKeys(), h.storedKeys(t)
	if !slices.Equal(want, got) {
		t.Fatalf("what is stored isn't what the laws say\nwant:\n  %s\ngot:\n  %s", strings.Join(want, "\n  "), strings.Join(got, "\n  "))
	}
	for _, k := range h.keys {
		h.try(t, k)
		if !k.revoked {
			continue
		}
		at := testsetup.Read[time.Time](h.World, `SELECT revoked_at FROM api_keys WHERE id = $1`, k.id)
		if k.revokedAt != nil && !k.revokedAt.Equal(at) {
			t.Fatalf("K2: the key %s was revoked at %v, and now it says %v", k.name, k.revokedAt, at)
		}
		k.revokedAt = &at
	}
}

// try looks a key up, which gives its actor and nothing else (K3).
func (h *keyring) try(t *rapid.T, k *secretKey) {
	ctx, err := h.sessions.APIKey(context.Background(), k.raw)
	got := ""
	if err != nil {
		got = problemOf(err).Type
	}
	if got != k.refusal() {
		t.Fatalf("K2/K6: the key %s answers %q, want %q", k.name, got, k.refusal())
	}
	project, server := h.house.keys.KeyProject(context.Background(), k.raw)
	if names := got == "" && !k.of.person(); server != names || names && project != k.of.in.id.String() {
		t.Fatalf("K10: the key %s names IPs for %q: %v, want %v", k.name, project, server, names)
	}
	if err != nil {
		return
	}
	me := testsetup.Caller(ctx)
	if me.Sub.ID != k.of.id || me.Sub.ProjectID == nil || *me.Sub.ProjectID != k.of.in.id || me.Sub.Type != k.of.kind ||
		me.Sub.Email == nil || *me.Sub.Email != k.of.email || me.Sub.VerifiedAt == nil ||
		me.Cred.Type != models.APIKeyCredentialType || me.Cred.ID == nil || *me.Cred.ID != k.id || me.HasPassword != k.of.person() {
		t.Fatalf("K3: the key %s says it is %+v with %+v", k.name, me.Sub, me.Cred)
	}
}

func (h *keyring) modelledKeys() []string {
	var out []string
	for _, k := range h.keys {
		with := "-"
		if k.with != nil {
			with = k.with.id.String()
		}
		out = append(out, fmt.Sprintf("key %v %q of %v in %v by %v with %s revoked=%v expires=%v over=%v", k.id, k.label, k.of.id, k.of.in.id, k.by.id, with, k.revoked, k.expires, k.over))
	}
	for _, a := range h.actors {
		if a.ban != nil && a.in != nil {
			out = append(out, fmt.Sprintf("ban of %v by %v", a.id, a.ban.by.id))
		}
	}
	for _, n := range h.notices {
		out = append(out, fmt.Sprintf("notice to %v: %v left %d keys in %v", n.to.id, n.left.id, n.keys, n.in.id))
	}
	slices.Sort(out)
	return out
}

func (h *keyring) storedKeys(t *rapid.T) []string {
	sites, people := make([]uuid.UUID, len(h.sites)), make([]uuid.UUID, 4)
	for i, p := range h.sites {
		sites[i] = p.id
	}
	for i, a := range h.actors[:4] {
		people[i] = a.id
	}
	rows, err := h.Pool.Query(context.Background(), `
		SELECT format('key %s "%s" of %s in %s by %s with %s revoked=%s expires=%s over=%s', id, name, subject_id, project_id, created_by, COALESCE(created_with::text, '-'),
			(revoked_at IS NOT NULL)::text, (expires_at IS NOT NULL)::text, COALESCE(expires_at < $3, false)::text)
		FROM api_keys WHERE project_id = ANY($1) OR subject_id = ANY($2)
		UNION ALL
		SELECT format('ban of %s by %s', actor_id, banned_by) FROM bans WHERE kind = 'user' AND lifted_at IS NULL AND project_id = ANY($1)
		UNION ALL
		SELECT format('notice to %s: %s left %s keys in %s', actor_id, payload->>'member_id', payload->>'keys', payload->>'project_id')
		FROM notifications WHERE kind = 'api_keys_left' AND actor_id = ANY($2)`, sites, people, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

func TestAPIKeysOracle(t *testing.T) {
	slow := crypto.Default
	crypto.Default.Memory, crypto.Default.Iterations = 64, 1
	t.Cleanup(func() { crypto.Default = slow })
	w := newKeyHouse(t)
	stories := 0
	rapid.Check(t, func(t *rapid.T) {
		stories++
		h := &keyring{entry: &entry{house: w.house, story: stories}, at: w}
		h.begin(t)
		actions := map[string]func(*rapid.T){
			"makeKey":     h.makeKey,
			"restock":     h.restock,
			"makeLate":    h.makeLate,
			"revoke":      h.revoke,
			"clean":       h.clean,
			"list":        h.list,
			"forge":       h.forge,
			"expire":      h.expire,
			"look":        h.look,
			"profile":     h.profile,
			"banUser":     h.banUser,
			"newPassword": h.newPassword,
			"goes":        h.goes,
			"joins":       h.joins,
			"banAccount":  h.banAccount,
			"close":       h.close,
			"closeSite":   h.closeSite,
			"":            h.check,
		}
		for range 2 { // twice as long as rapid makes them
			t.Repeat(actions)
		}
	})
	for _, name := range slices.Sorted(maps.Keys(w.tally)) {
		t.Logf("%-45s done %5d, refused %5d", name, w.tally[name][0], w.tally[name][1])
	}
}
