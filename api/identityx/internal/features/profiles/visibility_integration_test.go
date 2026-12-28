package profiles_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/testsetup"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
)

func seedProjectActor(t *testing.T, queries *db.DB, projectID uuid.UUID, actorType models.ActorType, email *string) *models.Actor {
	t.Helper()
	method := models.PasswordAuthMethod
	if actorType == models.ServiceActorType {
		method = models.APIKeyAuthMethod
	}
	actor, err := queries.RegisterActor(context.Background(), db.RegisterActorParams{ProjectID: &projectID, AuthMethod: method, Email: email, Type: actorType})
	if err != nil {
		t.Fatalf("register project actor: %v", err)
	}
	return actor
}

func identCtx(id uuid.UUID, projectID *uuid.UUID, actorType models.ActorType) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: id, ProjectID: projectID, Type: actorType},
	})
}

func mustAddOrgMember(t *testing.T, queries *db.DB, orgID, actorID uuid.UUID, role models.OrganizationRole) {
	t.Helper()
	err := queries.AddOrganizationMember(context.Background(), db.AddOrganizationMemberParams{ActorID: actorID, OrganizationID: orgID, Role: role})
	if err != nil {
		t.Fatalf("add org member: %v", err)
	}
}

func mustAddProjectMember(t *testing.T, queries *db.DB, projectID, actorID uuid.UUID) {
	t.Helper()
	err := queries.AddProjectMember(context.Background(), db.AddProjectMemberParams{
		ProjectID: projectID,
		ActorID:   actorID,
		Role:      models.ProjectRoleMember,
		Metadata:  json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("add project member: %v", err)
	}
}

func TestActorProfileVisibilityDefaultsAndPreservationRealDB(t *testing.T) {
	ctx := context.Background()
	r, ops := newProfilesFixture(t)

	owner := seedActor(t, r, "vis-owner@trieoh.com")
	proj, err := r.CreateProject(ctx, db.CreateProjectParams{
		OwnerID:   new(owner.ID),
		Name:      "Vis App",
		BrandSlug: "visapp",
		Metadata:  json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	pEmail := new("proj-user@trieoh.com")
	projUser := seedProjectActor(t, r, proj.ID, models.HumanActorType, pEmail)

	// Platform actor insert without visibility -> defaults to private.
	platHandle := new("vis-plat")
	p1, err := ops.UpsertPlatformProfile(identCtx(owner.ID, nil, models.HumanActorType), testsetup.Caller(identCtx(owner.ID, nil, models.HumanActorType)), models.UpsertProfileInput{
		ActorID: owner.ID, Handle: (*models.Handle)(platHandle), Profile: json.RawMessage(`{"bio":"v1"}`),
	})
	if err != nil || p1.Visibility != models.ProfileVisibilityPrivate {
		t.Fatalf("platform default want private, got %+v err=%v", p1, err)
	}

	// Toggle platform actor to public.
	pub := new(models.ProfileVisibilityPublic)
	p2, err := ops.UpsertPlatformProfile(identCtx(owner.ID, nil, models.HumanActorType), testsetup.Caller(identCtx(owner.ID, nil, models.HumanActorType)), models.UpsertProfileInput{
		ActorID: owner.ID, Handle: (*models.Handle)(platHandle), Visibility: pub, Profile: json.RawMessage(`{"bio":"v2"}`),
	})
	if err != nil || p2.Visibility != models.ProfileVisibilityPublic {
		t.Fatalf("platform toggle to public failed: %+v err=%v", p2, err)
	}

	// Subsequent upsert omitting visibility MUST preserve public.
	p3, err := ops.UpsertPlatformProfile(identCtx(owner.ID, nil, models.HumanActorType), testsetup.Caller(identCtx(owner.ID, nil, models.HumanActorType)), models.UpsertProfileInput{
		ActorID: owner.ID, Handle: (*models.Handle)(platHandle), Profile: json.RawMessage(`{"bio":"v3"}`),
	})
	if err != nil || p3.Visibility != models.ProfileVisibilityPublic {
		t.Fatalf("platform partial upsert must preserve public, got %+v err=%v", p3, err)
	}

	// Project actor insert without visibility -> defaults to public.
	projHandle := new("vis-proj")
	u1, err := ops.UpsertProjectProfile(identCtx(projUser.ID, &proj.ID, models.HumanActorType), testsetup.Caller(identCtx(projUser.ID, &proj.ID, models.HumanActorType)), models.UpsertProfileInput{
		ActorID: projUser.ID, Handle: (*models.Handle)(projHandle), Profile: json.RawMessage(`{"bio":"v1"}`),
	}, proj.ID)
	if err != nil || u1.Visibility != models.ProfileVisibilityPublic {
		t.Fatalf("project default want public, got %+v err=%v", u1, err)
	}

	// Toggle project actor to private.
	priv := new(models.ProfileVisibilityPrivate)
	u2, err := ops.UpsertProjectProfile(identCtx(projUser.ID, &proj.ID, models.HumanActorType), testsetup.Caller(identCtx(projUser.ID, &proj.ID, models.HumanActorType)), models.UpsertProfileInput{
		ActorID: projUser.ID, Handle: (*models.Handle)(projHandle), Visibility: priv, Profile: json.RawMessage(`{"bio":"v2"}`),
	}, proj.ID)
	if err != nil || u2.Visibility != models.ProfileVisibilityPrivate {
		t.Fatalf("project toggle to private failed: %+v err=%v", u2, err)
	}

	// Subsequent upsert omitting visibility MUST preserve private.
	u3, err := ops.UpsertProjectProfile(identCtx(projUser.ID, &proj.ID, models.HumanActorType), testsetup.Caller(identCtx(projUser.ID, &proj.ID, models.HumanActorType)), models.UpsertProfileInput{
		ActorID: projUser.ID, Handle: (*models.Handle)(projHandle), Profile: json.RawMessage(`{"bio":"v3"}`),
	}, proj.ID)
	if err != nil || u3.Visibility != models.ProfileVisibilityPrivate {
		t.Fatalf("project partial upsert must preserve private, got %+v err=%v", u3, err)
	}
}

type platformVisFixture struct {
	ops            *profiles.Operations
	target         *models.Actor
	pubTarget      *models.Actor
	orgPeer        *models.Actor
	directProjPeer *models.Actor
	orgProjPeer    *models.Actor
	outsider       *models.Actor
	projActor      *models.Actor
	targetHandle   string
	pubHandle      string
}

func newPlatformVisFixture(t *testing.T) *platformVisFixture {
	t.Helper()
	ctx := context.Background()
	r, ops := newProfilesFixture(t)

	f := &platformVisFixture{
		ops:            ops,
		target:         seedActor(t, r, "plat-target@trieoh.com"),
		pubTarget:      seedActor(t, r, "plat-public@trieoh.com"),
		orgPeer:        seedActor(t, r, "plat-org-peer@trieoh.com"),
		directProjPeer: seedActor(t, r, "plat-direct-proj-peer@trieoh.com"),
		orgProjPeer:    seedActor(t, r, "plat-org-proj-peer@trieoh.com"),
		outsider:       seedActor(t, r, "plat-outsider@trieoh.com"),
		targetHandle:   "priv-alice",
		pubHandle:      "pub-bob",
	}

	_, err := ops.UpsertPlatformProfile(identCtx(f.target.ID, nil, models.HumanActorType), testsetup.Caller(identCtx(f.target.ID, nil, models.HumanActorType)), models.UpsertProfileInput{
		ActorID: f.target.ID, Handle: (*models.Handle)(&f.targetHandle), Profile: json.RawMessage(`{"bio":"secret"}`),
	})
	if err != nil {
		t.Fatalf("upsert target: %v", err)
	}
	pub := new(models.ProfileVisibilityPublic)
	_, err = ops.UpsertPlatformProfile(identCtx(f.pubTarget.ID, nil, models.HumanActorType), testsetup.Caller(identCtx(f.pubTarget.ID, nil, models.HumanActorType)), models.UpsertProfileInput{
		ActorID: f.pubTarget.ID, Handle: (*models.Handle)(&f.pubHandle), Visibility: pub, Profile: json.RawMessage(`{"bio":"open"}`),
	})
	if err != nil {
		t.Fatalf("upsert pubTarget: %v", err)
	}

	sharedOrg := seedOrg(t, r, f.target.ID, "Shared Org", "shared-org", models.ProfileVisibilityPrivate)
	mustAddOrgMember(t, r, sharedOrg.ID, f.orgPeer.ID, models.OrganizationRoleMember)

	directProj, err := r.CreateProject(ctx, db.CreateProjectParams{
		OwnerID:   new(f.target.ID),
		Name:      "Direct Proj",
		BrandSlug: "directproj",
		Metadata:  json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("create directProj: %v", err)
	}
	mustAddProjectMember(t, r, directProj.ID, f.target.ID)
	mustAddProjectMember(t, r, directProj.ID, f.directProjPeer.ID)

	parentOrg := seedOrg(t, r, f.orgProjPeer.ID, "Parent Org", "parent-org", models.ProfileVisibilityPrivate)
	orgProj, err := r.CreateProject(ctx, db.CreateProjectParams{
		OrganizationID: &parentOrg.ID,
		OwnerID:        new(f.orgProjPeer.ID),
		Name:           "Org Proj",
		BrandSlug:      "orgproj",
		Metadata:       json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("create orgProj: %v", err)
	}
	mustAddProjectMember(t, r, orgProj.ID, f.target.ID)

	projActorEmail := new("scoped@trieoh.com")
	f.projActor = seedProjectActor(t, r, directProj.ID, models.HumanActorType, projActorEmail)
	_, err = ops.UpsertProjectProfile(identCtx(f.projActor.ID, &directProj.ID, models.HumanActorType), testsetup.Caller(identCtx(f.projActor.ID, &directProj.ID, models.HumanActorType)), models.UpsertProfileInput{
		ActorID: f.projActor.ID, Profile: json.RawMessage(`{"bio":"project"}`),
	}, directProj.ID)
	if err != nil {
		t.Fatalf("upsert projActor: %v", err)
	}
	return f
}

func (f *platformVisFixture) assertPrivateRead(callerCtx context.Context, t *testing.T, wantOK bool) {
	t.Helper()
	got, err := f.ops.GetPlatformProfile(callerCtx, f.target.ID)
	if wantOK && (err != nil || got.ActorID != f.target.ID) {
		t.Fatalf("GetPlatformProfile want 200, got %+v err=%v", got, err)
	}
	if !wantOK && !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("GetPlatformProfile want 404, got %+v err=%v", got, err)
	}

	orgFalse := new(false)
	for _, filter := range []*bool{nil, orgFalse} {
		hp, err := f.ops.GetProfileByHandle(callerCtx, f.targetHandle, filter)
		if wantOK && (err != nil || hp.ActorID == nil || *hp.ActorID != f.target.ID) {
			t.Fatalf("GetProfileByHandle(%v) want 200, got %+v err=%v", filter, hp, err)
		}
		if !wantOK && !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("GetProfileByHandle(%v) want 404, got %+v err=%v", filter, hp, err)
		}
	}
}

func (f *platformVisFixture) assertBatch(t *testing.T) {
	ctx := context.Background()
	reqIDs := []uuid.UUID{f.target.ID, f.pubTarget.ID, f.projActor.ID, uuid.New()}

	for _, deniedCtx := range []context.Context{ctx, identCtx(f.outsider.ID, nil, models.HumanActorType)} {
		items, err := f.ops.BatchGetPlatformProfiles(deniedCtx, reqIDs)
		if err != nil {
			t.Fatalf("denied batch: %v", err)
		}
		if len(items) != 1 || items[0].ActorID != f.pubTarget.ID {
			t.Fatalf("denied batch want only pubTarget, got %+v", items)
		}
	}

	for _, peerCtx := range []context.Context{
		identCtx(f.target.ID, nil, models.HumanActorType),
		identCtx(f.orgPeer.ID, nil, models.HumanActorType),
		identCtx(f.directProjPeer.ID, nil, models.HumanActorType),
		identCtx(f.orgProjPeer.ID, nil, models.HumanActorType),
	} {
		items, err := f.ops.BatchGetPlatformProfiles(peerCtx, reqIDs)
		if err != nil {
			t.Fatalf("peer batch: %v", err)
		}
		if len(items) != 2 {
			t.Fatalf("peer batch want 2 profiles (pubTarget + target), got %+v", items)
		}
	}
}

func TestPrivatePlatformProfileVisibilityMatrixRealDB(t *testing.T) {
	ctx := context.Background()
	f := newPlatformVisFixture(t)

	cases := []struct {
		name      string
		callerCtx context.Context
		wantOK    bool
	}{
		{"anonymous denied", ctx, false},
		{"outsider denied", identCtx(f.outsider.ID, nil, models.HumanActorType), false},
		{"self allowed", identCtx(f.target.ID, nil, models.HumanActorType), true},
		{"shared org member allowed", identCtx(f.orgPeer.ID, nil, models.HumanActorType), true},
		{"shared direct project member allowed", identCtx(f.directProjPeer.ID, nil, models.HumanActorType), true},
		{"shared org-backed project member allowed", identCtx(f.orgProjPeer.ID, nil, models.HumanActorType), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f.assertPrivateRead(tc.callerCtx, t, tc.wantOK)
		})
	}

	t.Run("public platform profile readable anonymously", func(t *testing.T) {
		got, err := f.ops.GetPlatformProfile(ctx, f.pubTarget.ID)
		if err != nil || got.ActorID != f.pubTarget.ID {
			t.Fatalf("want public profile, got %+v err=%v", got, err)
		}
		hp, err := f.ops.GetProfileByHandle(ctx, f.pubHandle, nil)
		if err != nil || hp.ActorID == nil || *hp.ActorID != f.pubTarget.ID {
			t.Fatalf("want public handle profile, got %+v err=%v", hp, err)
		}
	})

	t.Run("project actor returns 404 on platform route", func(t *testing.T) {
		_, err := f.ops.GetPlatformProfile(ctx, f.projActor.ID)
		if !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("want 404, got %v", err)
		}
	})

	t.Run("batchGetPlatformProfiles filters by visibility and scope", f.assertBatch)
}

func TestPrivateProjectProfileVisibilityMatrixRealDB(t *testing.T) {
	ctx := context.Background()
	r, ops := newProfilesFixture(t)

	orgOwner := seedActor(t, r, "proj-org-owner@trieoh.com")
	directMember := seedActor(t, r, "proj-direct-member@trieoh.com")
	outsiderPlat := seedActor(t, r, "proj-outsider-plat@trieoh.com")

	org := seedOrg(t, r, orgOwner.ID, "App Org", "app-org", models.ProfileVisibilityPrivate)
	proj, err := r.CreateProject(ctx, db.CreateProjectParams{
		OrganizationID: &org.ID,
		OwnerID:        new(orgOwner.ID),
		Name:           "Main App",
		BrandSlug:      "mainapp",
		Metadata:       json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("create proj: %v", err)
	}
	mustAddProjectMember(t, r, proj.ID, directMember.ID)

	otherProj, err := r.CreateProject(ctx, db.CreateProjectParams{
		OwnerID:   new(orgOwner.ID),
		Name:      "Other App",
		BrandSlug: "otherapp",
		Metadata:  json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("create otherProj: %v", err)
	}

	e1, e2, e3 := new("u1@app.com"), new("u2@app.com"), new("u3@app.com")
	privUser := seedProjectActor(t, r, proj.ID, models.HumanActorType, e1)
	pubUser := seedProjectActor(t, r, proj.ID, models.HumanActorType, e2)
	otherUser := seedProjectActor(t, r, proj.ID, models.HumanActorType, e3)
	svcActor := seedProjectActor(t, r, proj.ID, models.ServiceActorType, nil)
	otherSvcActor := seedProjectActor(t, r, otherProj.ID, models.ServiceActorType, nil)

	priv := new(models.ProfileVisibilityPrivate)
	privHandle := "priv-proj-u1"
	_, err = ops.UpsertProjectProfile(identCtx(privUser.ID, &proj.ID, models.HumanActorType), testsetup.Caller(identCtx(privUser.ID, &proj.ID, models.HumanActorType)), models.UpsertProfileInput{
		ActorID: privUser.ID, Handle: (*models.Handle)(&privHandle), Visibility: priv, Profile: json.RawMessage(`{"bio":"hidden"}`),
	}, proj.ID)
	if err != nil {
		t.Fatalf("upsert privUser: %v", err)
	}
	pubHandle := new("pub-proj-u2")
	_, err = ops.UpsertProjectProfile(identCtx(pubUser.ID, &proj.ID, models.HumanActorType), testsetup.Caller(identCtx(pubUser.ID, &proj.ID, models.HumanActorType)), models.UpsertProfileInput{
		ActorID: pubUser.ID, Handle: (*models.Handle)(pubHandle), Profile: json.RawMessage(`{"bio":"visible"}`),
	}, proj.ID)
	if err != nil {
		t.Fatalf("upsert pubUser: %v", err)
	}

	assertCanRead := func(name string, callerCtx context.Context, wantOK bool) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			got, err := ops.GetProjectProfile(callerCtx, privUser.ID, proj.ID)
			if wantOK && (err != nil || got.ActorID != privUser.ID) {
				t.Fatalf("GetProjectProfile want 200, got %+v err=%v", got, err)
			}
			if !wantOK && !errors.Is(err, database.ErrNotFound) {
				t.Fatalf("GetProjectProfile want 404, got %+v err=%v", got, err)
			}

			hp, err := ops.GetProfileByHandle(callerCtx, privHandle, nil)
			if wantOK && (err != nil || hp.ActorID == nil || *hp.ActorID != privUser.ID) {
				t.Fatalf("GetProfileByHandle want 200, got %+v err=%v", hp, err)
			}
			if !wantOK && !errors.Is(err, database.ErrNotFound) {
				t.Fatalf("GetProfileByHandle want 404, got %+v err=%v", hp, err)
			}
		})
	}

	assertCanRead("anonymous denied", ctx, false)
	assertCanRead("other regular project user denied", identCtx(otherUser.ID, &proj.ID, models.HumanActorType), false)
	assertCanRead("outsider platform user denied", identCtx(outsiderPlat.ID, nil, models.HumanActorType), false)
	assertCanRead("service actor from other project denied", identCtx(otherSvcActor.ID, &otherProj.ID, models.ServiceActorType), false)
	assertCanRead("self allowed", identCtx(privUser.ID, &proj.ID, models.HumanActorType), true)
	assertCanRead("direct project member allowed", identCtx(directMember.ID, nil, models.HumanActorType), true)
	assertCanRead("org member of project org allowed", identCtx(orgOwner.ID, nil, models.HumanActorType), true)
	assertCanRead("same-project service actor allowed", identCtx(svcActor.ID, &proj.ID, models.ServiceActorType), true)

	t.Run("batchGetProjectProfiles filters private profiles by caller", func(t *testing.T) {
		reqIDs := []uuid.UUID{privUser.ID, pubUser.ID, uuid.New()}
		checkBatch := func(label string, callerCtx context.Context, wantCount int) {
			t.Helper()
			items, err := ops.BatchGetProjectProfiles(callerCtx, proj.ID, reqIDs)
			if err != nil {
				t.Fatalf("%s batch: %v", label, err)
			}
			if len(items) != wantCount {
				t.Fatalf("%s batch want %d items, got %d (%+v)", label, wantCount, len(items), items)
			}
		}

		checkBatch("anonymous", ctx, 1)
		checkBatch("other regular user", identCtx(otherUser.ID, &proj.ID, models.HumanActorType), 1)
		checkBatch("other project service", identCtx(otherSvcActor.ID, &otherProj.ID, models.ServiceActorType), 1)
		checkBatch("self", identCtx(privUser.ID, &proj.ID, models.HumanActorType), 2)
		checkBatch("direct project member", identCtx(directMember.ID, nil, models.HumanActorType), 2)
		checkBatch("org member", identCtx(orgOwner.ID, nil, models.HumanActorType), 2)
		checkBatch("same-project service", identCtx(svcActor.ID, &proj.ID, models.ServiceActorType), 2)
	})
}
