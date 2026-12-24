package invitations_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/emails"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/invitations"
	"IdentityX/internal/features/notifications"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/jobs"
	"IdentityX/internal/keys"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testops"
	"IdentityX/internal/testseed"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

type invDBFixture struct {
	pool     *pgxpool.Pool
	db       *sqlc.DB
	invOps   *invitations.Operations
	notifOps *notifications.Operations
	orgOps   *organizations.Operations
	projOps  *projects.Operations
	enq      libjobs.Enqueuer
	enqueued []emails.SendInvitationEmailArgs
	owner    *models.Actor
	invitee  *models.Actor
	org      *models.Organization
	project  *models.Project
}

func newInvDBFixture(t *testing.T) *invDBFixture {
	t.Helper()
	w := testseed.New(t)
	ctx := context.Background()

	ctrl := mock.NewMockController(t)
	enq := mock.Mock[libjobs.Enqueuer](ctrl)
	f := &invDBFixture{pool: w.Pool, db: w.DB, enq: enq}
	mock.When(enq.Enqueue(mock.AnyContext(), mock.Any[libjobs.Job]())).
		ThenAnswer(func(args []any) []any {
			if a, ok := args[1].(emails.SendInvitationEmailArgs); ok {
				f.enqueued = append(f.enqueued, a)
			}
			return []any{nil}
		})

	f.invOps = invitations.New(invitations.Deps{
		DB: w.DB, Authz: w.Authz, Audit: w.Audit, Jobs: enq, Tx: w.Tx,
		AppURL: "https://app.trieoh.com", AppName: "TrieOH",
	})
	f.notifOps = notifications.New(notifications.Deps{DB: w.DB})
	f.orgOps = organizations.New(organizations.Deps{
		DB: w.DB, Schemas: profileschemas.NewStore(w.DB), Authz: w.Authz, Audit: w.Audit, Tx: w.Tx, Transfers: testops.Transfers(w, testops.Legal(w)),
	})
	keysMgr := keys.NewManager(w.DB, keys.Config{
		KeyLifetime:    168 * time.Hour,
		RefreshTTL:     7 * time.Hour,
		RotateInterval: 1 * time.Hour,
	}, keys.WithKeyGen(func() (*crypto.KeyPair, error) {
		return &crypto.KeyPair{Public: "pub", EncryptedPrivate: "enc", Algorithm: "test"}, nil
	}))
	f.projOps = projects.New(projects.Deps{
		DB: w.DB, Keys: keysMgr, Authz: w.Authz, Audit: w.Audit, Tx: w.Tx, Legal: testops.Legal(w), Transfers: testops.Transfers(w, testops.Legal(w)),
	})

	f.owner = seedVerifiedActor(t, w.DB, "inv-owner@trieoh.com")
	f.invitee = seedVerifiedActor(t, w.DB, "inv-invitee@trieoh.com")

	ownerHandle := new("inv-owner")
	ownerPfp := new("https://cdn.example.com/owner.png")
	_, err := w.DB.UpsertActorProfile(ctx, sqlc.UpsertActorProfileParams{
		ActorID: &f.owner.ID, Handle: ownerHandle, PfpUrl: ownerPfp, Visibility: new(string(models.ProfileVisibilityPrivate)), Profile: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatalf("upsert owner profile: %v", err)
	}

	orgPfp := new("https://cdn.example.com/org.png")
	org, err := f.orgOps.CreateOrganization(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.CreateOrganizationInput{
		Name: "Invite Co", Slug: "invite-co", PfpURL: orgPfp,
	})
	if err != nil {
		t.Fatalf("CreateOrganization: %v", err)
	}
	f.org = org

	projLogo := new("https://cdn.example.com/project-logo.png")
	proj, err := f.projOps.CreateProject(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.CreateProjectInput{
		Name: "Invite Project", BrandSlug: "inviteproj", LogoURL: projLogo,
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	f.project = proj
	return f
}

func seedVerifiedActor(t *testing.T, db *sqlc.DB, email string) *models.Actor {
	t.Helper()
	ctx := context.Background()
	a, err := db.RegisterActor(ctx, sqlc.RegisterActorParams{AuthMethod: models.PasswordAuthMethod, Email: &email, Type: models.HumanActorType})
	if err != nil {
		t.Fatalf("register %s: %v", email, err)
	}
	err = db.UpdateActorVerifiedAt(ctx, sqlc.UpdateActorVerifiedAtParams{ActorID: a.ID, VerifiedAt: new(time.Now())})
	if err != nil {
		t.Fatalf("verify %s: %v", email, err)
	}
	return a
}

func actorCtx(a *models.Actor) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: a.ID, Type: models.HumanActorType},
	})
}

func (f *invDBFixture) lastToken(t *testing.T) string {
	t.Helper()
	if len(f.enqueued) == 0 {
		t.Fatal("expected at least one enqueued invitation email")
	}
	return f.enqueued[len(f.enqueued)-1].Token
}

func assertPayloadStatus(t *testing.T, raw json.RawMessage, want string) {
	t.Helper()
	var m map[string]any
	err := json.Unmarshal(raw, &m)
	if err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if m["status"] != want {
		t.Fatalf("want payload status %q, got %v", want, m["status"])
	}
}

func TestInvitationCreatePreviewAcceptDeclineRevokeResendRealDB(t *testing.T) {
	f := newInvDBFixture(t)
	var firstInv *models.Invitation
	var firstToken string

	t.Run("create, duplicate rejection, and notification", func(t *testing.T) {
		firstInv, firstToken = f.testCreateAndDuplicate(t)
	})
	t.Run("preview and inviter private profile visibility", func(t *testing.T) {
		f.testPreviewAndInviterVisibility(t, firstInv, firstToken)
	})
	t.Run("resend rotates token", func(t *testing.T) {
		f.testResendRotatesToken(t, firstInv, firstToken)
	})
	t.Run("decline resolves notification and hides private profile", func(t *testing.T) {
		f.testDeclineLifecycle(t, firstInv)
	})
	t.Run("re-invite and accept by token", func(t *testing.T) {
		f.testAcceptByTokenLifecycle(t)
	})
	t.Run("revoke resolves notification and invalidates token", func(t *testing.T) {
		f.testRevokeLifecycle(t)
	})
}

func (f *invDBFixture) testCreateAndDuplicate(t *testing.T) (*models.Invitation, string) {
	t.Helper()
	ownerCtx := actorCtx(f.owner)
	inv, err := f.invOps.CreateOrganizationInvitation(ownerCtx, testseed.Caller(ownerCtx), models.CreateOrganizationInvitationInput{
		OrganizationID: f.org.ID, Email: "INV-INVITEE@trieoh.com", Role: models.InvitationRoleAdmin,
	})
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	if inv.Email != "inv-invitee@trieoh.com" || inv.Status != models.InvitationStatusPending {
		t.Fatalf("unexpected invitation: %+v", inv)
	}
	if len(f.enqueued) != 1 || f.enqueued[0].ToEmail != "inv-invitee@trieoh.com" {
		t.Fatalf("expected 1 enqueued email, got %+v", f.enqueued)
	}

	_, err = f.invOps.CreateOrganizationInvitation(ownerCtx, testseed.Caller(ownerCtx), models.CreateOrganizationInvitationInput{
		OrganizationID: f.org.ID, Email: "inv-invitee@trieoh.com", Role: models.InvitationRoleMember,
	})
	if !errors.Is(err, errs.ErrInvitationAlreadyPending) {
		t.Fatalf("duplicate pending: want ErrInvitationAlreadyPending, got %v", err)
	}

	notifs, err := f.notifOps.ListMyNotifications(actorCtx(f.invitee), testseed.Caller(actorCtx(f.invitee)), models.ListNotificationsInput{})
	if err != nil || len(notifs.Items) != 1 || notifs.UnreadCount != 1 {
		t.Fatalf("expected 1 unread notification, got %+v (err=%v)", notifs, err)
	}
	if notifs.Items[0].Kind != models.InvitationTargetKindOrganization.NotificationKind() || notifs.Items[0].Category != models.NotificationCategoryAction {
		t.Fatalf("unexpected notification: %+v", notifs.Items[0])
	}
	return inv, f.lastToken(t)
}

func (f *invDBFixture) testPreviewAndInviterVisibility(t *testing.T, inv *models.Invitation, token string) {
	t.Helper()
	ctx := context.Background()
	prev, err := f.invOps.PreviewInvitation(ctx, token)
	if err != nil {
		t.Fatalf("preview valid token: %v", err)
	}
	if prev.ID != inv.ID || prev.TargetName != "Invite Co" || prev.Role != models.InvitationRoleAdmin || prev.InviterHandle == nil || *prev.InviterHandle != "inv-owner" {
		t.Fatalf("unexpected preview: %+v", prev)
	}
	_, err = f.invOps.PreviewInvitation(ctx, "bogus-token")
	if !errors.Is(err, errs.ErrInvitationNotFound) {
		t.Fatalf("preview bogus: want ErrInvitationNotFound, got %v", err)
	}

	caller := models.ProfileCaller{ID: &f.invitee.ID}
	_, err = f.db.GetVisiblePlatformProfile(ctx, sqlc.GetVisiblePlatformProfileParams{ActorID: &f.owner.ID, CallerID: caller.ID})
	if err != nil {
		t.Fatalf("invitee should see inviter private profile while pending: %v", err)
	}
	batch, err := f.db.GetPlatformActorProfilesByIDs(ctx, sqlc.GetPlatformActorProfilesByIDsParams{ActorIds: []uuid.UUID{f.owner.ID}, CallerID: caller.ID})
	if err != nil || len(batch) != 1 {
		t.Fatalf("batch should include inviter while pending: len=%d err=%v", len(batch), err)
	}
	_, err = f.db.GetProfileByHandle(ctx, sqlc.GetProfileByHandleParams{Handle: new("inv-owner"), CallerID: caller.ID})
	if err != nil {
		t.Fatalf("by-handle should see inviter while pending: %v", err)
	}
}

func (f *invDBFixture) testResendRotatesToken(t *testing.T, inv *models.Invitation, oldToken string) {
	t.Helper()
	ctx := context.Background()
	resent, err := f.invOps.ResendOrganizationInvitation(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.ResendOrganizationInvitationInput{
		OrganizationID: f.org.ID, InvitationID: inv.ID,
	})
	if err != nil {
		t.Fatalf("resend: %v", err)
	}
	newToken := f.lastToken(t)
	if newToken == oldToken || resent.TokenHash == inv.TokenHash {
		t.Fatalf("resend must rotate token")
	}
	_, err = f.invOps.PreviewInvitation(ctx, oldToken)
	if !errors.Is(err, errs.ErrInvitationNotFound) {
		t.Fatalf("old token should be invalid after resend, got %v", err)
	}
	_, err = f.invOps.PreviewInvitation(ctx, newToken)
	if err != nil {
		t.Fatalf("new token should preview cleanly: %v", err)
	}
}

func (f *invDBFixture) testDeclineLifecycle(t *testing.T, inv *models.Invitation) {
	t.Helper()
	ctx := context.Background()
	emailCountBefore := len(f.enqueued)
	declined, err := f.invOps.DeclineInvitation(actorCtx(f.invitee), testseed.Caller(actorCtx(f.invitee)), inv.ID)
	if err != nil || declined.Status != models.InvitationStatusDeclined || declined.RespondedAt == nil {
		t.Fatalf("unexpected decline result: %+v (err=%v)", declined, err)
	}
	if len(f.enqueued) != emailCountBefore {
		t.Fatalf("decline must NOT enqueue any email")
	}

	notifsAfter, err := f.notifOps.ListMyNotifications(actorCtx(f.invitee), testseed.Caller(actorCtx(f.invitee)), models.ListNotificationsInput{})
	if err != nil || notifsAfter.UnreadCount != 0 || notifsAfter.Items[0].ReadAt == nil {
		t.Fatalf("expected resolved/read invitee notification, got %+v (err=%v)", notifsAfter, err)
	}
	assertPayloadStatus(t, notifsAfter.Items[0].Payload, "declined")

	ownerNotifs, err := f.notifOps.ListMyNotifications(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.ListNotificationsInput{})
	if err != nil || len(ownerNotifs.Items) != 1 || ownerNotifs.Items[0].Kind != invitations.NotificationKindInvitationDeclined {
		t.Fatalf("expected invitation_declined notification for inviter, got %+v (err=%v)", ownerNotifs, err)
	}

	_, err = f.db.GetVisiblePlatformProfile(ctx, sqlc.GetVisiblePlatformProfileParams{ActorID: &f.owner.ID, CallerID: &f.invitee.ID})
	if !errors.Is(err, errs.ErrProfileNotFound) {
		t.Fatalf("inviter private profile should be hidden after decline, got %v", err)
	}
}

func (f *invDBFixture) testAcceptByTokenLifecycle(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	inv2, err := f.invOps.CreateOrganizationInvitation(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.CreateOrganizationInvitationInput{
		OrganizationID: f.org.ID, Email: "inv-invitee@trieoh.com", Role: models.InvitationRoleAdmin,
	})
	if err != nil {
		t.Fatalf("re-invite after decline: %v", err)
	}
	acceptToken := f.lastToken(t)
	emailCountBefore := len(f.enqueued)

	accepted, err := f.invOps.AcceptInvitationByToken(actorCtx(f.invitee), testseed.Caller(actorCtx(f.invitee)), models.AcceptInvitationByTokenInput{Token: acceptToken})
	if err != nil || accepted.ID != inv2.ID || accepted.Status != models.InvitationStatusAccepted || accepted.AcceptedBy == nil || *accepted.AcceptedBy != f.invitee.ID {
		t.Fatalf("unexpected accept result: %+v (err=%v)", accepted, err)
	}
	if len(f.enqueued) != emailCountBefore {
		t.Fatalf("accept must NOT enqueue any email")
	}

	member, err := f.db.GetOrganizationMember(ctx, sqlc.GetOrganizationMemberParams{ActorID: f.invitee.ID, OrganizationID: f.org.ID})
	if err != nil || member.Role != models.OrganizationRoleAdmin {
		t.Fatalf("expected invitee to be org admin member, got %+v (err=%v)", member, err)
	}

	ownerNotifs, err := f.notifOps.ListMyNotifications(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.ListNotificationsInput{})
	if err != nil || len(ownerNotifs.Items) != 2 || ownerNotifs.Items[0].Kind != invitations.NotificationKindInvitationAccepted {
		t.Fatalf("expected invitation_accepted notification for inviter, got %+v (err=%v)", ownerNotifs, err)
	}
}

func (f *invDBFixture) testRevokeLifecycle(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	third := seedVerifiedActor(t, f.db, "inv-third@trieoh.com")
	inv3, err := f.invOps.CreateOrganizationInvitation(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.CreateOrganizationInvitationInput{
		OrganizationID: f.org.ID, Email: "inv-third@trieoh.com", Role: models.InvitationRoleMember,
	})
	if err != nil {
		t.Fatalf("create inv3: %v", err)
	}
	thirdToken := f.lastToken(t)
	err = f.invOps.RevokeOrganizationInvitation(actorCtx(f.owner), models.RevokeOrganizationInvitationInput{
		OrganizationID: f.org.ID, InvitationID: inv3.ID,
	})
	if err != nil {
		t.Fatalf("revoke inv3: %v", err)
	}
	_, err = f.invOps.PreviewInvitation(ctx, thirdToken)
	if !errors.Is(err, errs.ErrInvitationNotFound) {
		t.Fatalf("revoked token should fail preview, got %v", err)
	}
	thirdNotifs, err := f.notifOps.ListMyNotifications(actorCtx(third), testseed.Caller(actorCtx(third)), models.ListNotificationsInput{})
	if err != nil || len(thirdNotifs.Items) != 1 || thirdNotifs.UnreadCount != 0 {
		t.Fatalf("revoked notification should be read, got %+v (err=%v)", thirdNotifs, err)
	}
	assertPayloadStatus(t, thirdNotifs.Items[0].Payload, "revoked")
}

func TestInvitationBackfillOnVerifyAndExpiryCleanupRealDB(t *testing.T) {
	f := newInvDBFixture(t)
	ownerCtx := actorCtx(f.owner)

	unknownEmail := "future-user@trieoh.com"
	inv, err := f.invOps.CreateOrganizationInvitation(ownerCtx, testseed.Caller(ownerCtx), models.CreateOrganizationInvitationInput{
		OrganizationID: f.org.ID, Email: unknownEmail, Role: models.InvitationRoleMember,
	})
	if err != nil || inv.Email != unknownEmail || inv.Status != models.InvitationStatusPending {
		t.Fatalf("invite unknown email: %+v (err=%v)", inv, err)
	}

	newActor := registerAndVerifyActor(t, f, unknownEmail)

	t.Run("backfill on email verify is created and idempotent", func(t *testing.T) {
		f.testBackfillIdempotency(t, newActor, unknownEmail, inv.ID)
	})
	t.Run("expiry list filter and cleanup worker", func(t *testing.T) {
		f.testExpiryCleanup(t, newActor, inv.ID)
	})
}

func (f *invDBFixture) testBackfillIdempotency(t *testing.T, newActor *models.Actor, email string, invID uuid.UUID) {
	t.Helper()
	newActorCtx := actorCtx(newActor)
	notifs, err := f.notifOps.ListMyNotifications(newActorCtx, testseed.Caller(newActorCtx), models.ListNotificationsInput{})
	if err != nil || len(notifs.Items) != 1 || notifs.UnreadCount != 1 {
		t.Fatalf("expected 1 backfilled notification, got %+v (err=%v)", notifs, err)
	}
	if notifs.Items[0].ReferenceID == nil || *notifs.Items[0].ReferenceID != invID {
		t.Fatalf("backfilled notification reference mismatch: %+v", notifs.Items[0])
	}
	err = f.invOps.BackfillNotificationsForActor(context.Background(), newActor.ID, email)
	if err != nil {
		t.Fatalf("second backfill: %v", err)
	}
	notifs2, _ := f.notifOps.ListMyNotifications(newActorCtx, testseed.Caller(newActorCtx), models.ListNotificationsInput{})
	if len(notifs2.Items) != 1 {
		t.Fatalf("backfill must be idempotent, got %d items", len(notifs2.Items))
	}
}

func (f *invDBFixture) testExpiryCleanup(t *testing.T, newActor *models.Actor, invID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	_, err := f.pool.Exec(ctx, `UPDATE invitations SET expires_at = NOW() - INTERVAL '1 hour' WHERE id = $1`, invID)
	if err != nil {
		t.Fatalf("backdate expires_at: %v", err)
	}

	expiredStatus := new(models.InvitationStatusExpired)
	listed, err := f.invOps.ListOrganizationInvitations(actorCtx(f.owner), models.ListOrganizationInvitationsInput{
		OrganizationID: f.org.ID, Status: expiredStatus,
	})
	if err != nil || len(listed) != 1 || listed[0].Status != models.InvitationStatusExpired {
		t.Fatalf("expected expired invitation in list, got %+v (err=%v)", listed, err)
	}

	err = jobs.Registry(jobs.Deps{DB: f.db}).Dispatch(ctx, libjobs.Envelope{Kind: jobs.CleanupInvitations})
	if err != nil {
		t.Fatalf("cleanup invitations: %v", err)
	}

	afterCleanup, err := f.db.GetInvitationByID(ctx, invID)
	if err != nil || afterCleanup.Status != models.InvitationStatusExpired {
		t.Fatalf("expected status=expired after cleanup, got %+v (err=%v)", afterCleanup, err)
	}
	notifsAfterCleanup, err := f.notifOps.ListMyNotifications(actorCtx(newActor), testseed.Caller(actorCtx(newActor)), models.ListNotificationsInput{})
	if err != nil || notifsAfterCleanup.UnreadCount != 0 || notifsAfterCleanup.Items[0].ReadAt == nil {
		t.Fatalf("expected expired notification to be resolved & read, got %+v (err=%v)", notifsAfterCleanup, err)
	}
	assertPayloadStatus(t, notifsAfterCleanup.Items[0].Payload, "expired")
}

func registerAndVerifyActor(t *testing.T, f *invDBFixture, email string) *models.Actor {
	t.Helper()
	ctx := context.Background()
	actionTokens := tokens.NewActionTokenManager(f.db, []byte("test-hmac-secret-32-bytes-minimum!!"), tokens.ActionTokenConfig{
		VerifyTTL: time.Hour,
		ResetTTL:  time.Hour,
	})
	ctrl := mock.NewMockController(t)
	authnOps := authn.New(authn.Deps{
		DB:           f.db,
		ActionTokens: actionTokens,
		EmailSender:  mock.Mock[authn.EmailSender](ctrl),
		Invitations:  f.invOps,
		Tx:           database.NewPGXTxRunner(f.pool),
	})

	newActor, err := f.db.RegisterActor(ctx, sqlc.RegisterActorParams{AuthMethod: models.PasswordAuthMethod, Email: &email, Type: models.HumanActorType})
	if err != nil {
		t.Fatalf("register future user: %v", err)
	}
	verifyToken, _, err := actionTokens.Mint(ctx, models.EmailVerifyActionTokenPurpose, newActor.ID, nil)
	if err != nil {
		t.Fatalf("mint verify token: %v", err)
	}
	err = authnOps.PostVerifyEmail(ctx, models.VerifyEmailInput{Token: verifyToken})
	if err != nil {
		t.Fatalf("PostVerifyEmail: %v", err)
	}
	return newActor
}

func TestProjectInvitationLifecycleRealDB(t *testing.T) {
	f := newInvDBFixture(t)
	var firstInv *models.Invitation
	var firstToken string

	t.Run("create, duplicate rejection, and notification", func(t *testing.T) {
		firstInv, firstToken = f.testProjectCreateAndDuplicate(t)
	})
	t.Run("preview returns project name and logo_url", func(t *testing.T) {
		f.testProjectPreview(t, firstInv, firstToken)
	})
	t.Run("resend rotates token and sends project email", func(t *testing.T) {
		f.testProjectResend(t, firstInv, firstToken)
	})
	t.Run("decline resolves project_invitation notification and notifies inviter", func(t *testing.T) {
		f.testProjectDecline(t, firstInv)
	})
	t.Run("re-invite and accept by ID adds project_members row", func(t *testing.T) {
		f.testProjectAcceptByID(t)
	})
	t.Run("accept by token adds project_members row", func(t *testing.T) {
		f.testProjectAcceptByToken(t)
	})
	t.Run("revoke resolves project_invitation notification and invalidates token", func(t *testing.T) {
		f.testProjectRevoke(t)
	})
	t.Run("org-inherited member cannot be invited to org project", func(t *testing.T) {
		f.testOrgMemberRejectedFromOrgProject(t)
	})
}

func (f *invDBFixture) testProjectCreateAndDuplicate(t *testing.T) (*models.Invitation, string) {
	t.Helper()
	ownerCtx := actorCtx(f.owner)
	inv, err := f.invOps.CreateProjectInvitation(ownerCtx, testseed.Caller(ownerCtx), models.CreateProjectInvitationInput{
		ProjectID: f.project.ID, Email: "INV-INVITEE@trieoh.com", Role: models.InvitationRoleAdmin,
	})
	if err != nil {
		t.Fatalf("create project invitation: %v", err)
	}
	if inv.TargetKind != models.InvitationTargetKindProject || inv.ProjectID == nil || *inv.ProjectID != f.project.ID || inv.Email != "inv-invitee@trieoh.com" || inv.Status != models.InvitationStatusPending {
		t.Fatalf("unexpected project invitation: %+v", inv)
	}
	lastEmail := f.enqueued[len(f.enqueued)-1]
	if lastEmail.TargetKind != models.InvitationTargetKindProject || lastEmail.TargetName != f.project.Name || lastEmail.ToEmail != "inv-invitee@trieoh.com" {
		t.Fatalf("unexpected enqueued project email: %+v", lastEmail)
	}

	_, err = f.invOps.CreateProjectInvitation(ownerCtx, testseed.Caller(ownerCtx), models.CreateProjectInvitationInput{
		ProjectID: f.project.ID, Email: "inv-invitee@trieoh.com", Role: models.InvitationRoleMember,
	})
	if !errors.Is(err, errs.ErrInvitationAlreadyPending) {
		t.Fatalf("duplicate pending project invite: want ErrInvitationAlreadyPending, got %v", err)
	}

	notifs, err := f.notifOps.ListMyNotifications(actorCtx(f.invitee), testseed.Caller(actorCtx(f.invitee)), models.ListNotificationsInput{})
	if err != nil || len(notifs.Items) != 1 || notifs.UnreadCount != 1 {
		t.Fatalf("expected 1 unread project notification, got %+v (err=%v)", notifs, err)
	}
	if notifs.Items[0].Kind != models.InvitationTargetKindProject.NotificationKind() || notifs.Items[0].Category != models.NotificationCategoryAction {
		t.Fatalf("unexpected notification: %+v", notifs.Items[0])
	}
	assertProjectNotificationPayload(t, notifs.Items[0].Payload, f.project)
	return inv, f.lastToken(t)
}

func assertProjectNotificationPayload(t *testing.T, raw json.RawMessage, project *models.Project) {
	t.Helper()
	var payload map[string]any
	err := json.Unmarshal(raw, &payload)
	if err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload["target_kind"] != "project" || payload["target_name"] != project.Name || payload["target_pfp_url"] != *project.LogoURL || payload["status"] != "pending" {
		t.Fatalf("unexpected project notification payload: %+v", payload)
	}
}

func (f *invDBFixture) testProjectPreview(t *testing.T, inv *models.Invitation, token string) {
	t.Helper()
	prev, err := f.invOps.PreviewInvitation(context.Background(), token)
	if err != nil {
		t.Fatalf("preview project token: %v", err)
	}
	if prev.ID != inv.ID || prev.TargetKind != models.InvitationTargetKindProject || prev.TargetName != f.project.Name || prev.TargetPfpURL == nil || *prev.TargetPfpURL != *f.project.LogoURL || prev.Role != models.InvitationRoleAdmin || prev.InviterHandle == nil || *prev.InviterHandle != "inv-owner" {
		t.Fatalf("unexpected project preview: %+v", prev)
	}
}

func (f *invDBFixture) testProjectResend(t *testing.T, inv *models.Invitation, oldToken string) {
	t.Helper()
	ctx := context.Background()
	resent, err := f.invOps.ResendProjectInvitation(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.ResendProjectInvitationInput{
		ProjectID: f.project.ID, InvitationID: inv.ID,
	})
	if err != nil {
		t.Fatalf("resend project invitation: %v", err)
	}
	newToken := f.lastToken(t)
	if newToken == oldToken || resent.TokenHash == inv.TokenHash {
		t.Fatalf("resend must rotate token")
	}
	if f.enqueued[len(f.enqueued)-1].TargetKind != models.InvitationTargetKindProject {
		t.Fatalf("resend must enqueue project_invite email, got %+v", f.enqueued[len(f.enqueued)-1])
	}
	_, err = f.invOps.PreviewInvitation(ctx, oldToken)
	if !errors.Is(err, errs.ErrInvitationNotFound) {
		t.Fatalf("old token should be invalid after resend, got %v", err)
	}
	_, err = f.invOps.PreviewInvitation(ctx, newToken)
	if err != nil {
		t.Fatalf("new token should preview cleanly: %v", err)
	}
}

func (f *invDBFixture) testProjectDecline(t *testing.T, inv *models.Invitation) {
	t.Helper()
	emailCountBefore := len(f.enqueued)
	declined, err := f.invOps.DeclineInvitation(actorCtx(f.invitee), testseed.Caller(actorCtx(f.invitee)), inv.ID)
	if err != nil || declined.Status != models.InvitationStatusDeclined || declined.RespondedAt == nil {
		t.Fatalf("unexpected decline result: %+v (err=%v)", declined, err)
	}
	if len(f.enqueued) != emailCountBefore {
		t.Fatalf("decline must NOT enqueue any email")
	}

	notifsAfter, err := f.notifOps.ListMyNotifications(actorCtx(f.invitee), testseed.Caller(actorCtx(f.invitee)), models.ListNotificationsInput{})
	if err != nil || notifsAfter.UnreadCount != 0 || notifsAfter.Items[0].ReadAt == nil {
		t.Fatalf("expected resolved/read invitee notification, got %+v (err=%v)", notifsAfter, err)
	}
	assertPayloadStatus(t, notifsAfter.Items[0].Payload, "declined")

	ownerNotifs, err := f.notifOps.ListMyNotifications(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.ListNotificationsInput{})
	if err != nil || len(ownerNotifs.Items) != 1 || ownerNotifs.Items[0].Kind != invitations.NotificationKindInvitationDeclined {
		t.Fatalf("expected invitation_declined notification for inviter, got %+v (err=%v)", ownerNotifs, err)
	}
}

func (f *invDBFixture) testProjectAcceptByID(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	inv2, err := f.invOps.CreateProjectInvitation(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.CreateProjectInvitationInput{
		ProjectID: f.project.ID, Email: "inv-invitee@trieoh.com", Role: models.InvitationRoleAdmin,
	})
	if err != nil {
		t.Fatalf("re-invite to project after decline: %v", err)
	}
	emailCountBefore := len(f.enqueued)

	accepted, err := f.invOps.AcceptInvitation(actorCtx(f.invitee), testseed.Caller(actorCtx(f.invitee)), inv2.ID)
	if err != nil || accepted.ID != inv2.ID || accepted.Status != models.InvitationStatusAccepted || accepted.AcceptedBy == nil || *accepted.AcceptedBy != f.invitee.ID {
		t.Fatalf("unexpected accept result: %+v (err=%v)", accepted, err)
	}
	if len(f.enqueued) != emailCountBefore {
		t.Fatalf("accept must NOT enqueue any email")
	}

	member, err := f.db.GetProjectMemberByID(ctx, sqlc.GetProjectMemberByIDParams{ActorID: f.invitee.ID, ProjectID: f.project.ID})
	if err != nil || member.Role != models.ProjectRoleAdmin {
		t.Fatalf("expected invitee to be project admin member, got %+v (err=%v)", member, err)
	}

	ownerNotifs, err := f.notifOps.ListMyNotifications(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.ListNotificationsInput{})
	if err != nil || len(ownerNotifs.Items) != 2 || ownerNotifs.Items[0].Kind != invitations.NotificationKindInvitationAccepted {
		t.Fatalf("expected invitation_accepted notification for inviter, got %+v (err=%v)", ownerNotifs, err)
	}
}

func (f *invDBFixture) testProjectAcceptByToken(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	fourth := seedVerifiedActor(t, f.db, "proj-token-accept@trieoh.com")
	inv, err := f.invOps.CreateProjectInvitation(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.CreateProjectInvitationInput{
		ProjectID: f.project.ID, Email: "proj-token-accept@trieoh.com", Role: models.InvitationRoleMember,
	})
	if err != nil {
		t.Fatalf("create project invite for token accept: %v", err)
	}
	token := f.lastToken(t)
	emailCountBefore := len(f.enqueued)

	accepted, err := f.invOps.AcceptInvitationByToken(actorCtx(fourth), testseed.Caller(actorCtx(fourth)), models.AcceptInvitationByTokenInput{Token: token})
	if err != nil || accepted.ID != inv.ID || accepted.Status != models.InvitationStatusAccepted {
		t.Fatalf("unexpected accept-token result: %+v (err=%v)", accepted, err)
	}
	if len(f.enqueued) != emailCountBefore {
		t.Fatalf("accept-token must NOT enqueue any email")
	}

	member, err := f.db.GetProjectMemberByID(ctx, sqlc.GetProjectMemberByIDParams{ActorID: fourth.ID, ProjectID: f.project.ID})
	if err != nil || member.Role != models.ProjectRoleMember {
		t.Fatalf("expected fourth actor to be project member, got %+v (err=%v)", member, err)
	}
}

func (f *invDBFixture) testProjectRevoke(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	third := seedVerifiedActor(t, f.db, "proj-revoke@trieoh.com")
	inv3, err := f.invOps.CreateProjectInvitation(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.CreateProjectInvitationInput{
		ProjectID: f.project.ID, Email: "proj-revoke@trieoh.com", Role: models.InvitationRoleMember,
	})
	if err != nil {
		t.Fatalf("create inv3: %v", err)
	}
	thirdToken := f.lastToken(t)
	err = f.invOps.RevokeProjectInvitation(actorCtx(f.owner), models.RevokeProjectInvitationInput{
		ProjectID: f.project.ID, InvitationID: inv3.ID,
	})
	if err != nil {
		t.Fatalf("revoke project inv3: %v", err)
	}
	_, err = f.invOps.PreviewInvitation(ctx, thirdToken)
	if !errors.Is(err, errs.ErrInvitationNotFound) {
		t.Fatalf("revoked token should fail preview, got %v", err)
	}
	thirdNotifs, err := f.notifOps.ListMyNotifications(actorCtx(third), testseed.Caller(actorCtx(third)), models.ListNotificationsInput{})
	if err != nil || len(thirdNotifs.Items) != 1 || thirdNotifs.UnreadCount != 0 {
		t.Fatalf("revoked project notification should be read, got %+v (err=%v)", thirdNotifs, err)
	}
	assertPayloadStatus(t, thirdNotifs.Items[0].Payload, "revoked")
}

func (f *invDBFixture) testOrgMemberRejectedFromOrgProject(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	orgProj, err := f.projOps.CreateProject(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.CreateProjectInput{
		OrganizationID: &f.org.ID, Name: "Org Scoped Project", BrandSlug: "orgscopedproj",
	})
	if err != nil {
		t.Fatalf("CreateProject in org: %v", err)
	}
	orgMember := seedVerifiedActor(t, f.db, "org-mem@trieoh.com")
	err = f.db.AddOrganizationMember(ctx, sqlc.AddOrganizationMemberParams{
		ActorID:        orgMember.ID,
		OrganizationID: f.org.ID,
		Role:           models.OrganizationRoleMember,
	})
	if err != nil {
		t.Fatalf("add org member: %v", err)
	}

	_, err = f.invOps.CreateProjectInvitation(actorCtx(f.owner), testseed.Caller(actorCtx(f.owner)), models.CreateProjectInvitationInput{
		ProjectID: orgProj.ID, Email: "org-mem@trieoh.com", Role: models.InvitationRoleMember,
	})
	if !errors.Is(err, errs.ErrOrgMemberAlreadyInProject) {
		t.Fatalf("want ErrOrgMemberAlreadyInProject, got %v", err)
	}
}

func TestProjectInvitationBackfillAndExpiryCleanupRealDB(t *testing.T) {
	f := newInvDBFixture(t)
	ownerCtx := actorCtx(f.owner)

	unknownEmail := "future-proj-user@trieoh.com"
	inv, err := f.invOps.CreateProjectInvitation(ownerCtx, testseed.Caller(ownerCtx), models.CreateProjectInvitationInput{
		ProjectID: f.project.ID, Email: unknownEmail, Role: models.InvitationRoleMember,
	})
	if err != nil || inv.Email != unknownEmail || inv.Status != models.InvitationStatusPending {
		t.Fatalf("invite unknown email to project: %+v (err=%v)", inv, err)
	}

	newActor := registerAndVerifyActor(t, f, unknownEmail)

	t.Run("backfill on email verify is created and idempotent", func(t *testing.T) {
		f.testProjectBackfillIdempotency(t, newActor, unknownEmail, inv.ID)
	})
	t.Run("expiry list filter and cleanup worker", func(t *testing.T) {
		f.testProjectExpiryCleanup(t, newActor, inv.ID)
	})
}

func (f *invDBFixture) testProjectBackfillIdempotency(t *testing.T, newActor *models.Actor, email string, invID uuid.UUID) {
	t.Helper()
	newActorCtx := actorCtx(newActor)
	notifs, err := f.notifOps.ListMyNotifications(newActorCtx, testseed.Caller(newActorCtx), models.ListNotificationsInput{})
	if err != nil || len(notifs.Items) != 1 || notifs.UnreadCount != 1 {
		t.Fatalf("expected 1 backfilled project notification, got %+v (err=%v)", notifs, err)
	}
	if notifs.Items[0].Kind != models.InvitationTargetKindProject.NotificationKind() || notifs.Items[0].ReferenceID == nil || *notifs.Items[0].ReferenceID != invID {
		t.Fatalf("unexpected backfilled project notification: %+v", notifs.Items[0])
	}

	err = f.invOps.BackfillNotificationsForActor(context.Background(), newActor.ID, email)
	if err != nil {
		t.Fatalf("second backfill: %v", err)
	}
	notifs2, _ := f.notifOps.ListMyNotifications(newActorCtx, testseed.Caller(newActorCtx), models.ListNotificationsInput{})
	if len(notifs2.Items) != 1 {
		t.Fatalf("backfill must be idempotent, got %d items", len(notifs2.Items))
	}
}

func (f *invDBFixture) testProjectExpiryCleanup(t *testing.T, newActor *models.Actor, invID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	_, err := f.pool.Exec(ctx, `UPDATE invitations SET expires_at = NOW() - INTERVAL '1 hour' WHERE id = $1`, invID)
	if err != nil {
		t.Fatalf("backdate expires_at: %v", err)
	}

	expiredStatus := new(models.InvitationStatusExpired)
	listed, err := f.invOps.ListProjectInvitations(actorCtx(f.owner), models.ListProjectInvitationsInput{
		ProjectID: f.project.ID, Status: expiredStatus,
	})
	if err != nil || len(listed) != 1 || listed[0].Status != models.InvitationStatusExpired {
		t.Fatalf("expected expired project invitation in list, got %+v (err=%v)", listed, err)
	}

	err = jobs.Registry(jobs.Deps{DB: f.db}).Dispatch(ctx, libjobs.Envelope{Kind: jobs.CleanupInvitations})
	if err != nil {
		t.Fatalf("cleanup invitations: %v", err)
	}

	afterCleanup, err := f.db.GetInvitationByID(ctx, invID)
	if err != nil || afterCleanup.Status != models.InvitationStatusExpired {
		t.Fatalf("expected status=expired after cleanup, got %+v (err=%v)", afterCleanup, err)
	}
	notifsAfterCleanup, err := f.notifOps.ListMyNotifications(actorCtx(newActor), testseed.Caller(actorCtx(newActor)), models.ListNotificationsInput{})
	if err != nil || notifsAfterCleanup.UnreadCount != 0 || notifsAfterCleanup.Items[0].ReadAt == nil {
		t.Fatalf("expected expired project notification to be resolved & read, got %+v (err=%v)", notifsAfterCleanup, err)
	}
	assertPayloadStatus(t, notifsAfterCleanup.Items[0].Payload, "expired")
}
