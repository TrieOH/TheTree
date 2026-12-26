package invitations

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/emails"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

const (
	InvitationTTL         = 7 * 24 * time.Hour
	MaxPendingInvitations = 50
	invitationTokenBytes  = 32

	NotificationKindInvitationAccepted = "invitation_accepted"
	NotificationKindInvitationDeclined = "invitation_declined"
)

type Deps struct {
	DB      *sqlc.DB
	Authz   *authz.Service
	Audit   *audit.Log
	Jobs    libjobs.Enqueuer
	AppURL  string
	AppName string
	// MaxPending overrides MaxPendingInvitations when > 0 (used in tests).
	MaxPending int
	// Now overrides time.Now when non-nil (used in tests).
	Now func() time.Time
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

func (o *Operations) maxPending() int {
	if o.MaxPending > 0 {
		return o.MaxPending
	}
	return MaxPendingInvitations
}

// GenerateToken mints a cryptographically random 32-byte URL-safe token and
// its hex-encoded SHA-256 hash. Only the hash is persisted.
func GenerateToken() (raw, hash string, err error) {
	buf := make([]byte, invitationTokenBytes)
	_, err = rand.Read(buf)
	if err != nil {
		return "", "", fmt.Errorf("generate invitation token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashToken(raw), nil
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

type invitationNotificationPayload struct {
	InvitationID uuid.UUID                   `json:"invitation_id"`
	TargetKind   models.InvitationTargetKind `json:"target_kind"`
	TargetID     uuid.UUID                   `json:"target_id"`
	TargetName   string                      `json:"target_name"`
	TargetPfpURL *string                     `json:"target_pfp_url,omitempty"`
	Role         models.InvitationRole       `json:"role"`
	InvitedBy    uuid.UUID                   `json:"invited_by"`
	Status       string                      `json:"status"`
}

type invitationResponseNotificationPayload struct {
	InvitationID uuid.UUID                   `json:"invitation_id"`
	TargetKind   models.InvitationTargetKind `json:"target_kind"`
	TargetID     uuid.UUID                   `json:"target_id"`
	TargetName   string                      `json:"target_name"`
	Email        string                      `json:"email"`
	Role         models.InvitationRole       `json:"role"`
	ActorID      uuid.UUID                   `json:"actor_id"`
}

// target is what an invitation is to: an organization or a project.
type target struct {
	kind           models.InvitationTargetKind
	id             uuid.UUID
	name           string
	pfpURL         *string
	organizationID *uuid.UUID // the target's, when it's an organization
	projectID      *uuid.UUID // the target's, when it's a project
	project        *models.Project
}

func orgTarget(org *models.Organization) target {
	return target{kind: models.InvitationTargetKindOrganization, id: org.ID, name: org.Name, pfpURL: org.PfpURL, organizationID: &org.ID}
}

func projectTarget(project *models.Project) target {
	return target{kind: models.InvitationTargetKindProject, id: project.ID, name: project.Name, pfpURL: project.LogoURL, projectID: &project.ID, project: project}
}

func (o *Operations) CreateOrganizationInvitation(ctx context.Context, caller *models.Identity, in models.CreateOrganizationInvitationInput) (*models.Invitation, error) {
	// CheckOrg runs FIRST so non-members and non-existent orgs both get 404.
	err := o.Authz.CheckOrg(ctx, in.OrganizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	org, err := o.DB.GetOrganizationByID(ctx, in.OrganizationID)
	if err != nil {
		return nil, err
	}
	t := orgTarget(org)
	email, invitee, err := o.checkNew(ctx, caller, t, string(in.Email), in.Role)
	if err != nil {
		return nil, err
	}
	if invitee != nil {
		err = o.outsideOrg(ctx, org.ID, invitee.ID)
		if err != nil {
			return nil, err
		}
	}
	return o.invite(ctx, caller, t, email, in.Role, invitee)
}

func (o *Operations) CreateProjectInvitation(ctx context.Context, caller *models.Identity, in models.CreateProjectInvitationInput) (*models.Invitation, error) {
	// CheckProject runs FIRST before reading invitee/email data.
	err := o.Authz.CheckProject(ctx, in.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	project, err := o.DB.GetProjectByID(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	t := projectTarget(project)
	email, invitee, err := o.checkNew(ctx, caller, t, string(in.Email), in.Role)
	if err != nil {
		return nil, err
	}
	if invitee != nil {
		err = o.outsideProject(ctx, project, invitee.ID)
		if err != nil {
			return nil, err
		}
	}
	return o.invite(ctx, caller, t, email, in.Role, invitee)
}

// checkNew checks a new invitation by the caller. It gives the address to
// invite, normalized, which can't be the caller's, and the account that has
// it, if any.
func (o *Operations) checkNew(ctx context.Context, caller *models.Identity, t target, raw string, role models.InvitationRole) (string, *models.Actor, error) {
	err := o.checkSender(ctx, caller.Sub.ID, t, role)
	if err != nil {
		return "", nil, err
	}
	email := strings.TrimSpace(strings.ToLower(raw))
	invitee, err := o.invitee(ctx, email)
	if err != nil {
		return "", nil, err
	}
	if invitee != nil && invitee.ID == caller.Sub.ID {
		return "", nil, errs.ErrInviteSelf
	}
	return email, invitee, nil
}

// checkSender is who may invite somebody to t as role: an admin of it, and an
// owner to make another one. Sending an invitation asks it, and so does
// accepting one: it is only as good as whoever sent it.
func (o *Operations) checkSender(ctx context.Context, senderID uuid.UUID, t target, role models.InvitationRole) error {
	atLeast := models.InvitationRoleAdmin
	if role == models.InvitationRoleOwner {
		atLeast = role
	}
	var err error
	if t.project != nil {
		err = o.Authz.CheckProjectOf(ctx, senderID, t.project, models.ProjectRole(atLeast))
	} else {
		err = o.Authz.CheckOrgOf(ctx, senderID, t.id, models.OrganizationRole(atLeast))
	}
	if err != nil {
		return err
	}
	sender, err := o.DB.GetActorByID(ctx, senderID)
	if err != nil {
		return err
	}
	if sender.DeactivatedAt != nil {
		return libauthz.ErrInsufficientRole
	}
	return nil
}

func (o *Operations) outsideOrg(ctx context.Context, orgID, actorID uuid.UUID) error {
	inOrg, err := o.inOrg(ctx, actorID, orgID)
	if err == nil && inOrg {
		err = errs.ErrAlreadyOrgMember
	}
	return err
}

// outsideProject refuses somebody who is in the project already, by
// themselves or through its organization.
func (o *Operations) outsideProject(ctx context.Context, project *models.Project, actorID uuid.UUID) error {
	member, err := o.DB.GetProjectMemberByID(ctx, sqlc.GetProjectMemberByIDParams{ActorID: actorID, ProjectID: project.ID})
	if err != nil {
		return err
	}
	if member != nil {
		return errs.ErrAlreadyProjectMember
	}
	if project.OrganizationID == nil {
		return nil
	}
	inOrg, err := o.inOrg(ctx, actorID, *project.OrganizationID)
	if err == nil && inOrg {
		err = errs.ErrOrgMemberAlreadyInProject
	}
	return err
}

// invitee is the platform account with this email, nil when there is none yet.
func (o *Operations) invitee(ctx context.Context, email string) (*models.Actor, error) {
	actor, err := o.DB.GetActorByEmail(ctx, sqlc.GetActorByEmailParams{Email: email})
	if errors.Is(err, database.ErrNotFound) {
		return nil, nil //nolint:nilnil // whoever has no account signs up from the email
	}
	return actor, err
}

func (o *Operations) inOrg(ctx context.Context, actorID, orgID uuid.UUID) (bool, error) {
	_, err := o.DB.GetOrganizationMember(ctx, sqlc.GetOrganizationMemberParams{ActorID: actorID, OrganizationID: orgID})
	if errors.Is(err, database.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// invite offers email a role in t, by email and, when they have an account
// already, in the app.
func (o *Operations) invite(ctx context.Context, caller *models.Identity, t target, email string, role models.InvitationRole, invitee *models.Actor) (*models.Invitation, error) {
	pending, err := o.DB.CountActivePendingInvitations(ctx, sqlc.CountActivePendingInvitationsParams{OrganizationID: t.organizationID, ProjectID: t.projectID})
	if err != nil {
		return nil, err
	}
	if pending >= o.maxPending() {
		return nil, errs.ErrTooManyPendingInvitations
	}
	rawToken, tokenHash, err := GenerateToken()
	if err != nil {
		return nil, err
	}

	created, err := o.DB.InTx(ctx, func(ctx context.Context) (*models.Invitation, error) {
		// An expired one nobody swept yet would still count as pending.
		stale, err := o.DB.ExpireStaleInvitations(ctx, sqlc.ExpireStaleInvitationsParams{OrganizationID: t.organizationID, ProjectID: t.projectID, Email: email})
		if err != nil {
			return nil, err
		}
		for _, id := range stale {
			err = o.resolveNotifications(ctx, t.kind, id, models.InvitationStatusExpired)
			if err != nil {
				return nil, err
			}
		}
		created, err := o.DB.CreateInvitation(ctx, sqlc.CreateInvitationParams{
			TargetKind:     t.kind,
			OrganizationID: t.organizationID,
			ProjectID:      t.projectID,
			Email:          email,
			Role:           role,
			InvitedBy:      caller.Sub.ID,
			TokenHash:      tokenHash,
			ExpiresAt:      o.now().Add(InvitationTTL),
		})
		if err != nil || invitee == nil {
			return created, err
		}
		return created, o.notifyInvitee(ctx, invitee.ID, invitationNotificationPayload{
			InvitationID: created.ID,
			TargetKind:   t.kind,
			TargetID:     t.id,
			TargetName:   t.name,
			TargetPfpURL: t.pfpURL,
			Role:         created.Role,
			InvitedBy:    created.InvitedBy,
		})
	})
	if err != nil {
		return nil, err
	}

	o.Audit.Observe(ctx, invitationEvent(models.AuditInvitationCreated, created))
	o.enqueueInvitationEmail(ctx, t, created, rawToken, caller.Sub.ID)
	return created, nil
}

// invitationEvent is something done with an invitation. The invited email
// isn't among the values: the entry names the invitation.
func invitationEvent(action models.AuditAction, inv *models.Invitation) audit.Event {
	return audit.Event{
		Action:         action,
		Target:         &inv.ID,
		ProjectID:      inv.ProjectID,
		OrganizationID: inv.OrganizationID,
		After:          audit.Fields{"role": inv.Role},
	}
}

// notifyInvitee puts a pending invitation among the invitee's notifications.
func (o *Operations) notifyInvitee(ctx context.Context, inviteeID uuid.UUID, payload invitationNotificationPayload) error {
	payload.Status = string(models.InvitationStatusPending)
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = o.DB.CreateNotification(ctx, sqlc.CreateNotificationParams{
		ActorID:     inviteeID,
		Kind:        payload.TargetKind.NotificationKind(),
		Category:    models.NotificationCategoryAction,
		Payload:     raw,
		ReferenceID: &payload.InvitationID,
	})
	return err
}

// resolveNotifications marks an invitation's notifications as over: there is
// nothing left to answer.
func (o *Operations) resolveNotifications(ctx context.Context, kind models.InvitationTargetKind, invitationID uuid.UUID, status models.InvitationStatus) error {
	return o.DB.ResolveNotificationsByReference(ctx, sqlc.ResolveNotificationsByReferenceParams{
		Status:      string(status),
		Kind:        kind.NotificationKind(),
		ReferenceID: &invitationID,
	})
}

func (o *Operations) enqueueInvitationEmail(ctx context.Context, t target, inv *models.Invitation, rawToken string, inviterID uuid.UUID) {
	if o.Jobs == nil {
		return
	}
	var inviterHandle string
	profile, err := o.DB.GetActorProfile(ctx, &inviterID)
	if err == nil && profile != nil && profile.Handle != nil {
		inviterHandle = *profile.Handle
	}
	err = o.Jobs.Enqueue(ctx, emails.SendInvitationEmailArgs{
		TargetKind:    t.kind,
		TargetName:    t.name,
		Role:          inv.Role,
		ToEmail:       inv.Email,
		Token:         rawToken,
		InviterHandle: inviterHandle,
		AppURL:        o.AppURL,
		AppName:       o.AppName,
		ExpiryDays:    int(InvitationTTL / (24 * time.Hour)),
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to enqueue invitation email",
			slog.String("to", inv.Email),
			telemetry.Err(err),
		)
	}
}

func (o *Operations) ListOrganizationInvitations(ctx context.Context, organizationID uuid.UUID, status *models.InvitationStatus) ([]models.Invitation, error) {
	err := o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListInvitations(ctx, sqlc.ListInvitationsParams{OrganizationID: &organizationID, Status: (*string)(status)})
}

func (o *Operations) ListProjectInvitations(ctx context.Context, projectID uuid.UUID, status *models.InvitationStatus) ([]models.Invitation, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListInvitations(ctx, sqlc.ListInvitationsParams{ProjectID: &projectID, Status: (*string)(status)})
}

func (o *Operations) RevokeOrganizationInvitation(ctx context.Context, organizationID, invitationID uuid.UUID) error {
	err := o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}
	return o.revoke(ctx, invitationID, organizationID)
}

func (o *Operations) RevokeProjectInvitation(ctx context.Context, projectID, invitationID uuid.UUID) error {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	return o.revoke(ctx, invitationID, projectID)
}

func (o *Operations) revoke(ctx context.Context, invitationID, targetID uuid.UUID) error {
	inv, err := o.pendingFor(ctx, invitationID, targetID)
	if err != nil {
		return err
	}
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		err := o.DB.RevokeInvitation(ctx, inv.ID)
		if err != nil {
			return err
		}
		return o.resolveNotifications(ctx, inv.TargetKind, inv.ID, models.InvitationStatusRevoked)
	})
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, invitationEvent(models.AuditInvitationRevoked, inv))
	return nil
}

func (o *Operations) ResendOrganizationInvitation(ctx context.Context, caller *models.Identity, organizationID, invitationID uuid.UUID) (*models.Invitation, error) {
	err := o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.resend(ctx, caller, invitationID, organizationID)
}

func (o *Operations) ResendProjectInvitation(ctx context.Context, caller *models.Identity, projectID, invitationID uuid.UUID) (*models.Invitation, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.resend(ctx, caller, invitationID, projectID)
}

// resend emails the invitation again with a new token, so the old link stops
// working, and gives it its whole lifetime back.
func (o *Operations) resend(ctx context.Context, caller *models.Identity, invitationID, targetID uuid.UUID) (*models.Invitation, error) {
	inv, err := o.pendingFor(ctx, invitationID, targetID)
	if err != nil {
		return nil, err
	}
	t, err := o.targetOf(ctx, inv)
	if err != nil {
		return nil, err
	}
	rawToken, tokenHash, err := GenerateToken()
	if err != nil {
		return nil, err
	}
	updated, err := o.DB.ResendInvitation(ctx, sqlc.ResendInvitationParams{ID: inv.ID, TokenHash: tokenHash, ExpiresAt: o.now().Add(InvitationTTL)})
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, invitationEvent(models.AuditInvitationResent, updated))
	o.enqueueInvitationEmail(ctx, t, updated, rawToken, caller.Sub.ID)
	return updated, nil
}

// pendingFor is a pending invitation to the target. Another target's looks
// like one that doesn't exist.
func (o *Operations) pendingFor(ctx context.Context, invitationID, targetID uuid.UUID) (*models.Invitation, error) {
	inv, err := o.DB.GetInvitationByID(ctx, invitationID)
	if err != nil {
		return nil, err
	}
	id := inv.OrganizationID
	if inv.TargetKind == models.InvitationTargetKindProject {
		id = inv.ProjectID
	}
	if id == nil || *id != targetID {
		return nil, errs.ErrInvitationNotFound
	}
	return inv, o.pending(inv)
}

func (o *Operations) pending(inv *models.Invitation) error {
	if inv.Status != models.InvitationStatusPending {
		return errs.ErrInvitationNotPending
	}
	if !inv.ExpiresAt.After(o.now()) {
		return errs.ErrInvitationExpired
	}
	return nil
}

func (o *Operations) PreviewInvitation(ctx context.Context, token string) (*models.InvitationPreview, error) {
	if token == "" {
		return nil, errs.ErrInvitationNotFound
	}
	return o.DB.GetInvitationPreviewByTokenHash(ctx, HashToken(token))
}

func (o *Operations) AcceptInvitation(ctx context.Context, caller *models.Identity, invitationID uuid.UUID) (*models.Invitation, error) {
	inv, err := o.DB.GetInvitationByID(ctx, invitationID)
	if err != nil {
		return nil, err
	}
	return o.accept(ctx, caller, inv)
}

func (o *Operations) AcceptInvitationByToken(ctx context.Context, caller *models.Identity, in models.AcceptInvitationByTokenInput) (*models.Invitation, error) {
	if in.Token == "" {
		return nil, errs.ErrInvitationNotFound
	}
	inv, err := o.DB.GetInvitationByTokenHash(ctx, HashToken(in.Token))
	if err != nil {
		return nil, err
	}
	return o.accept(ctx, caller, inv)
}

func (o *Operations) accept(ctx context.Context, caller *models.Identity, inv *models.Invitation) (*models.Invitation, error) {
	t, err := o.checkInvitee(ctx, caller, inv)
	if err != nil {
		return nil, err
	}
	err = o.checkSender(ctx, inv.InvitedBy, t, inv.Role)
	if errors.Is(err, libauthz.ErrInsufficientRole) || errors.Is(err, database.ErrNotFound) {
		return nil, errs.ErrInvitationNoLongerValid
	}
	if err != nil {
		return nil, err
	}
	if t.project != nil {
		err = o.outsideProject(ctx, t.project, caller.Sub.ID)
	} else {
		err = o.outsideOrg(ctx, t.id, caller.Sub.ID)
	}
	if err != nil {
		return nil, err
	}
	return o.respond(ctx, caller, inv, t, NotificationKindInvitationAccepted, func(ctx context.Context) (*models.Invitation, error) {
		accepted, err := o.DB.AcceptInvitation(ctx, sqlc.AcceptInvitationParams{ID: inv.ID, AcceptedBy: &caller.Sub.ID})
		if err != nil {
			return nil, err
		}
		if inv.TargetKind == models.InvitationTargetKindProject {
			err = o.DB.AddProjectMember(ctx, sqlc.AddProjectMemberParams{
				ProjectID: *inv.ProjectID,
				ActorID:   caller.Sub.ID,
				Role:      models.ProjectRole(inv.Role),
				Metadata:  json.RawMessage("{}"),
			})
		} else {
			err = o.DB.AddOrganizationMember(ctx, sqlc.AddOrganizationMemberParams{
				OrganizationID: *inv.OrganizationID,
				ActorID:        caller.Sub.ID,
				Role:           models.OrganizationRole(inv.Role),
			})
		}
		if err != nil {
			return nil, err
		}
		return accepted, o.Audit.Record(ctx, invitationEvent(models.AuditInvitationAccepted, inv))
	})
}

func (o *Operations) DeclineInvitation(ctx context.Context, caller *models.Identity, invitationID uuid.UUID) (*models.Invitation, error) {
	inv, err := o.DB.GetInvitationByID(ctx, invitationID)
	if err != nil {
		return nil, err
	}
	t, err := o.checkInvitee(ctx, caller, inv)
	if err != nil {
		return nil, err
	}
	declined, err := o.respond(ctx, caller, inv, t, NotificationKindInvitationDeclined, func(ctx context.Context) (*models.Invitation, error) {
		return o.DB.DeclineInvitation(ctx, inv.ID)
	})
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, invitationEvent(models.AuditInvitationDeclined, inv))
	return declined, nil
}

// respond answers an invitation as its invitee: write records the answer, and
// whoever invited them is notified with it, all or nothing.
func (o *Operations) respond(ctx context.Context, caller *models.Identity, inv *models.Invitation, t target, notification string, write func(context.Context) (*models.Invitation, error)) (*models.Invitation, error) {
	payload, err := json.Marshal(invitationResponseNotificationPayload{
		InvitationID: inv.ID,
		TargetKind:   inv.TargetKind,
		TargetID:     t.id,
		TargetName:   t.name,
		Email:        inv.Email,
		Role:         inv.Role,
		ActorID:      caller.Sub.ID,
	})
	if err != nil {
		return nil, err
	}

	return o.DB.InTx(ctx, func(ctx context.Context) (*models.Invitation, error) {
		answered, err := write(ctx)
		if err != nil {
			return nil, err
		}
		err = o.resolveNotifications(ctx, inv.TargetKind, inv.ID, answered.Status)
		if err != nil {
			return nil, err
		}
		_, err = o.DB.CreateNotification(ctx, sqlc.CreateNotificationParams{
			ActorID:     inv.InvitedBy,
			Kind:        notification,
			Category:    models.NotificationCategoryInfo,
			Payload:     payload,
			ReferenceID: &inv.ID,
		})
		return answered, err
	})
}

// checkInvitee refuses anybody but the invitation's invitee, with a verified
// email, while it is pending. It gives what the invitation is to.
func (o *Operations) checkInvitee(ctx context.Context, caller *models.Identity, inv *models.Invitation) (target, error) {
	actor, err := o.DB.GetActorByID(ctx, caller.Sub.ID)
	if err != nil {
		return target{}, err
	}
	if actor.VerifiedAt == nil {
		return target{}, errs.ErrEmailNotVerified
	}
	// Return 404 on email mismatch so callers cannot probe other people's invitation IDs.
	if actor.Email == nil || !strings.EqualFold(*actor.Email, inv.Email) {
		return target{}, errs.ErrInvitationNotFound
	}
	err = o.pending(inv)
	if err != nil {
		return target{}, err
	}
	return o.targetOf(ctx, inv)
}

// targetOf is what an invitation is to. One whose target is gone is gone too.
func (o *Operations) targetOf(ctx context.Context, inv *models.Invitation) (target, error) {
	switch {
	case inv.TargetKind == models.InvitationTargetKindOrganization && inv.OrganizationID != nil:
		org, err := o.DB.GetOrganizationByID(ctx, *inv.OrganizationID)
		if err != nil {
			return target{}, err
		}
		return orgTarget(org), nil
	case inv.TargetKind == models.InvitationTargetKindProject && inv.ProjectID != nil:
		project, err := o.DB.GetProjectByID(ctx, *inv.ProjectID)
		if err != nil {
			return target{}, err
		}
		return projectTarget(project), nil
	}
	return target{}, errs.ErrInvitationNotFound
}

// BackfillNotificationsForActor inserts action notifications for any pending,
// non-expired invitations matching the actor's email. Idempotent: skips any
// invitation that already has a notification for this actor.
func (o *Operations) BackfillNotificationsForActor(ctx context.Context, actorID uuid.UUID, email string) error {
	normalized := strings.TrimSpace(strings.ToLower(email))
	if normalized == "" {
		return nil
	}
	waiting, err := o.DB.ListPendingInvitationsForEmail(ctx, normalized)
	if err != nil {
		return err
	}
	for _, inv := range waiting {
		notified, err := o.DB.NotificationExistsForActorAndReference(ctx, sqlc.NotificationExistsForActorAndReferenceParams{
			ActorID:     actorID,
			Kind:        inv.TargetKind.NotificationKind(),
			ReferenceID: &inv.ID,
		})
		if err != nil {
			return err
		}
		if notified {
			continue
		}
		var targetID uuid.UUID
		if inv.OrganizationID != nil {
			targetID = *inv.OrganizationID
		} else if inv.ProjectID != nil {
			targetID = *inv.ProjectID
		}
		err = o.notifyInvitee(ctx, actorID, invitationNotificationPayload{
			InvitationID: inv.ID,
			TargetKind:   inv.TargetKind,
			TargetID:     targetID,
			TargetName:   inv.TargetName,
			TargetPfpURL: inv.TargetPfpURL,
			Role:         inv.Role,
			InvitedBy:    inv.InvitedBy,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// RevokeSentBy takes back what a person who was just banned invited others to,
// in the caller's transaction.
func (o *Operations) RevokeSentBy(ctx context.Context, actorID uuid.UUID) error {
	revoked, err := o.DB.RevokeInvitationsSentBy(ctx, actorID)
	if err != nil {
		return err
	}
	for _, inv := range revoked {
		err = o.DB.ResolveNotificationsByReference(ctx, sqlc.ResolveNotificationsByReferenceParams{
			Status:      string(models.InvitationStatusRevoked),
			Kind:        inv.TargetKind.NotificationKind(),
			ReferenceID: &inv.ID,
		})
		if err != nil {
			return err
		}
	}
	return nil
}
