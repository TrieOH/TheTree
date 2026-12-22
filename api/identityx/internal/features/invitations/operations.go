// Package invitations is the invitations feature: its repo, handlers and
// operations. Build wires it.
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
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

const (
	// InvitationTTL is how long an invitation stays valid before expiring.
	InvitationTTL = 7 * 24 * time.Hour
	// MaxPendingInvitations caps concurrent pending invitations per target.
	MaxPendingInvitations = 50
	invitationTokenBytes  = 32

	NotificationKindOrgInvitation      = "org_invitation"
	NotificationKindProjectInvitation  = "project_invitation"
	NotificationKindInvitationAccepted = "invitation_accepted"
	NotificationKindInvitationDeclined = "invitation_declined"
)

type Deps struct {
	Invitations   ports.InvitationRepo
	Notifications ports.NotificationRepo
	Orgs          ports.OrganizationRepo
	Projects      ports.ProjectRepo
	Actors        ports.ActorRepo
	Profiles      ports.ProfileRepo
	Authz         *authz.Service
	Audit         *audit.Log
	Jobs          libjobs.Enqueuer
	Tx            database.TxRunner
	AppURL        string
	AppName       string
	// MaxPending overrides MaxPendingInvitations when > 0 (used in tests).
	MaxPending int
	// Now overrides time.Now when non-nil (used in tests).
	Now func() time.Time
}

type Operations struct{ Deps }

var _ ports.InvitationBackfiller = (*Operations)(nil)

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

// HashToken returns the hex-encoded SHA-256 digest of a raw invitation token.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func notificationKindForTarget(kind models.InvitationTargetKind) string {
	if kind == models.InvitationTargetKindProject {
		return NotificationKindProjectInvitation
	}
	return NotificationKindOrgInvitation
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

func (o *Operations) resolveOrgInvitee(ctx context.Context, org *models.Organization, email string) (*models.Actor, bool, error) {
	invitee, err := o.Actors.GetByEmail(ctx, email, nil)
	if errors.Is(err, database.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if invitee.ID == org.OwnerID {
		return nil, false, errs.ErrAlreadyOrgMember
	}
	_, err = o.Orgs.GetMember(ctx, invitee.ID, org.ID)
	if err == nil {
		return nil, false, errs.ErrAlreadyOrgMember
	}
	if !errors.Is(err, database.ErrNotFound) {
		return nil, false, err
	}
	return invitee, true, nil
}

func (o *Operations) createOrgInviteNotification(ctx context.Context, inv *models.Invitation, org *models.Organization, inviteeID uuid.UUID) error {
	payloadBytes, err := json.Marshal(invitationNotificationPayload{
		InvitationID: inv.ID,
		TargetKind:   models.InvitationTargetKindOrganization,
		TargetID:     org.ID,
		TargetName:   org.Name,
		TargetPfpURL: org.PfpURL,
		Role:         inv.Role,
		InvitedBy:    inv.InvitedBy,
		Status:       string(models.InvitationStatusPending),
	})
	if err != nil {
		return err
	}
	_, err = o.Notifications.Create(ctx, models.Notification{
		ActorID:     inviteeID,
		Kind:        NotificationKindOrgInvitation,
		Category:    models.NotificationCategoryAction,
		Payload:     payloadBytes,
		ReferenceID: &inv.ID,
	})
	return err
}

func (o *Operations) CreateOrganizationInvitation(ctx context.Context, in models.CreateOrganizationInvitationInput) (*models.Invitation, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	// CheckOrg runs FIRST so non-members and non-existent orgs both get 404.
	minRole := models.OrganizationRoleAdmin
	if in.Role == models.InvitationRoleOwner {
		minRole = models.OrganizationRoleOwner
	}
	err = o.Authz.CheckOrg(ctx, in.OrganizationID, minRole)
	if err != nil {
		return nil, err
	}

	email := strings.TrimSpace(strings.ToLower(in.Email))
	caller, err := o.Actors.GetByID(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}
	if caller.Email != nil && strings.EqualFold(*caller.Email, email) {
		return nil, errs.ErrInviteSelf
	}

	org, err := o.Orgs.GetByID(ctx, in.OrganizationID)
	if err != nil {
		return nil, err
	}

	invitee, hasInvitee, err := o.resolveOrgInvitee(ctx, org, email)
	if err != nil {
		return nil, err
	}

	pendingCount, err := o.Invitations.CountActivePendingByOrganization(ctx, org.ID)
	if err != nil {
		return nil, err
	}
	if pendingCount >= o.maxPending() {
		return nil, errs.ErrTooManyPendingInvitations
	}

	rawToken, tokenHash, err := GenerateToken()
	if err != nil {
		return nil, err
	}
	expiresAt := o.now().Add(InvitationTTL)

	var created *models.Invitation
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		staleIDs, txErr := o.Invitations.ExpireStaleForOrgEmail(ctx, org.ID, email)
		if txErr != nil {
			return txErr
		}
		for _, staleID := range staleIDs {
			txErr = o.Notifications.ResolveByReference(ctx, NotificationKindOrgInvitation, staleID, string(models.InvitationStatusExpired))
			if txErr != nil {
				return txErr
			}
		}

		created, txErr = o.Invitations.Create(ctx, models.Invitation{
			TargetKind:     models.InvitationTargetKindOrganization,
			OrganizationID: &org.ID,
			Email:          email,
			Role:           in.Role,
			InvitedBy:      ident.Sub.ID,
			Status:         models.InvitationStatusPending,
			TokenHash:      tokenHash,
			ExpiresAt:      expiresAt,
		})
		if txErr != nil {
			return txErr
		}

		if hasInvitee {
			return o.createOrgInviteNotification(ctx, created, org, invitee.ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	o.Audit.Observe(ctx, invitationEvent(models.AuditInvitationCreated, created))
	o.enqueueInvitationEmail(ctx, models.InvitationTargetKindOrganization, org.Name, created.Role, email, rawToken, ident.Sub.ID)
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

func (o *Operations) enqueueInvitationEmail(ctx context.Context, targetKind models.InvitationTargetKind, targetName string, role models.InvitationRole, toEmail, rawToken string, inviterID uuid.UUID) {
	if o.Jobs == nil {
		return
	}
	var inviterHandle string
	if o.Profiles != nil {
		prof, err := o.Profiles.Get(ctx, inviterID)
		if err == nil && prof != nil && prof.Handle != nil {
			inviterHandle = *prof.Handle
		}
	}
	err := o.Jobs.Enqueue(ctx, emails.SendInvitationEmailArgs{
		TargetKind:    targetKind,
		TargetName:    targetName,
		Role:          role,
		ToEmail:       toEmail,
		Token:         rawToken,
		InviterHandle: inviterHandle,
		AppURL:        o.AppURL,
		AppName:       o.AppName,
		ExpiryDays:    int(InvitationTTL / (24 * time.Hour)),
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to enqueue invitation email",
			slog.String("to", toEmail),
			telemetry.Err(err),
		)
	}
}

func (o *Operations) ListOrganizationInvitations(ctx context.Context, in models.ListOrganizationInvitationsInput) ([]models.Invitation, error) {
	err := o.Authz.CheckOrg(ctx, in.OrganizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	items, err := o.Invitations.ListByOrganization(ctx, in.OrganizationID, in.Status)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = make([]models.Invitation, 0)
	}
	return items, nil
}

func (o *Operations) RevokeOrganizationInvitation(ctx context.Context, in models.RevokeOrganizationInvitationInput) error {
	err := o.Authz.CheckOrg(ctx, in.OrganizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}

	inv, err := o.Invitations.GetByID(ctx, in.InvitationID)
	if err != nil {
		return err
	}
	if inv.OrganizationID == nil || *inv.OrganizationID != in.OrganizationID {
		return errs.ErrInvitationNotFound
	}
	if inv.Status != models.InvitationStatusPending {
		return errs.ErrInvitationNotPending
	}
	if !inv.ExpiresAt.After(o.now()) {
		return errs.ErrInvitationExpired
	}

	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		_, txErr := o.Invitations.RevokeForOrganization(ctx, inv.ID, in.OrganizationID)
		if txErr != nil {
			if errors.Is(txErr, database.ErrNotFound) {
				return errs.ErrInvitationNotPending
			}
			return txErr
		}
		return o.Notifications.ResolveByReference(ctx, NotificationKindOrgInvitation, inv.ID, string(models.InvitationStatusRevoked))
	})
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, invitationEvent(models.AuditInvitationRevoked, inv))
	return nil
}

func (o *Operations) ResendOrganizationInvitation(ctx context.Context, in models.ResendOrganizationInvitationInput) (*models.Invitation, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	err = o.Authz.CheckOrg(ctx, in.OrganizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	inv, err := o.Invitations.GetByID(ctx, in.InvitationID)
	if err != nil {
		return nil, err
	}
	if inv.OrganizationID == nil || *inv.OrganizationID != in.OrganizationID {
		return nil, errs.ErrInvitationNotFound
	}
	if inv.Status != models.InvitationStatusPending {
		return nil, errs.ErrInvitationNotPending
	}
	if !inv.ExpiresAt.After(o.now()) {
		return nil, errs.ErrInvitationExpired
	}

	org, err := o.Orgs.GetByID(ctx, in.OrganizationID)
	if err != nil {
		return nil, err
	}

	rawToken, tokenHash, err := GenerateToken()
	if err != nil {
		return nil, err
	}
	expiresAt := o.now().Add(InvitationTTL)

	updated, err := o.Invitations.ResendForOrganization(ctx, inv.ID, in.OrganizationID, tokenHash, expiresAt)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, errs.ErrInvitationNotPending
		}
		return nil, err
	}

	o.Audit.Observe(ctx, invitationEvent(models.AuditInvitationResent, updated))
	o.enqueueInvitationEmail(ctx, models.InvitationTargetKindOrganization, org.Name, updated.Role, updated.Email, rawToken, ident.Sub.ID)
	return updated, nil
}

func (o *Operations) resolveProjectInvitee(ctx context.Context, project *models.Project, email string) (*models.Actor, bool, error) {
	invitee, err := o.Actors.GetByEmail(ctx, email, nil)
	if errors.Is(err, database.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if invitee.ID == project.OwnerID {
		return nil, false, errs.ErrAlreadyProjectMember
	}
	_, err = o.Projects.GetMember(ctx, invitee.ID, project.ID)
	if err == nil {
		return nil, false, errs.ErrAlreadyProjectMember
	}
	if !errors.Is(err, database.ErrNotFound) {
		return nil, false, err
	}
	if project.OrganizationID != nil {
		_, err = o.Orgs.GetMember(ctx, invitee.ID, *project.OrganizationID)
		if err == nil {
			return nil, false, errs.ErrOrgMemberAlreadyInProject
		}
		if !errors.Is(err, database.ErrNotFound) {
			return nil, false, err
		}
	}
	return invitee, true, nil
}

func (o *Operations) createProjectInviteNotification(ctx context.Context, inv *models.Invitation, project *models.Project, inviteeID uuid.UUID) error {
	payloadBytes, err := json.Marshal(invitationNotificationPayload{
		InvitationID: inv.ID,
		TargetKind:   models.InvitationTargetKindProject,
		TargetID:     project.ID,
		TargetName:   project.Name,
		TargetPfpURL: project.LogoURL,
		Role:         inv.Role,
		InvitedBy:    inv.InvitedBy,
		Status:       string(models.InvitationStatusPending),
	})
	if err != nil {
		return err
	}
	_, err = o.Notifications.Create(ctx, models.Notification{
		ActorID:     inviteeID,
		Kind:        NotificationKindProjectInvitation,
		Category:    models.NotificationCategoryAction,
		Payload:     payloadBytes,
		ReferenceID: &inv.ID,
	})
	return err
}

func (o *Operations) CreateProjectInvitation(ctx context.Context, in models.CreateProjectInvitationInput) (*models.Invitation, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	// CheckProject runs FIRST before reading invitee/email data.
	minRole := models.ProjectRoleAdmin
	if in.Role == models.InvitationRoleOwner {
		minRole = models.ProjectRoleOwner
	}
	err = o.Authz.CheckProject(ctx, in.ProjectID, minRole)
	if err != nil {
		return nil, err
	}

	email := strings.TrimSpace(strings.ToLower(in.Email))
	caller, err := o.Actors.GetByID(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}
	if caller.Email != nil && strings.EqualFold(*caller.Email, email) {
		return nil, errs.ErrInviteSelf
	}

	project, err := o.Projects.GetByID(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}

	invitee, hasInvitee, err := o.resolveProjectInvitee(ctx, project, email)
	if err != nil {
		return nil, err
	}

	pendingCount, err := o.Invitations.CountActivePendingByProject(ctx, project.ID)
	if err != nil {
		return nil, err
	}
	if pendingCount >= o.maxPending() {
		return nil, errs.ErrTooManyPendingInvitations
	}

	rawToken, tokenHash, err := GenerateToken()
	if err != nil {
		return nil, err
	}
	expiresAt := o.now().Add(InvitationTTL)

	var created *models.Invitation
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		staleIDs, txErr := o.Invitations.ExpireStaleForProjectEmail(ctx, project.ID, email)
		if txErr != nil {
			return txErr
		}
		for _, staleID := range staleIDs {
			txErr = o.Notifications.ResolveByReference(ctx, NotificationKindProjectInvitation, staleID, string(models.InvitationStatusExpired))
			if txErr != nil {
				return txErr
			}
		}

		created, txErr = o.Invitations.Create(ctx, models.Invitation{
			TargetKind: models.InvitationTargetKindProject,
			ProjectID:  &project.ID,
			Email:      email,
			Role:       in.Role,
			InvitedBy:  ident.Sub.ID,
			Status:     models.InvitationStatusPending,
			TokenHash:  tokenHash,
			ExpiresAt:  expiresAt,
		})
		if txErr != nil {
			return txErr
		}

		if hasInvitee {
			return o.createProjectInviteNotification(ctx, created, project, invitee.ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	o.Audit.Observe(ctx, invitationEvent(models.AuditInvitationCreated, created))
	o.enqueueInvitationEmail(ctx, models.InvitationTargetKindProject, project.Name, created.Role, email, rawToken, ident.Sub.ID)
	return created, nil
}

func (o *Operations) ListProjectInvitations(ctx context.Context, in models.ListProjectInvitationsInput) ([]models.Invitation, error) {
	err := o.Authz.CheckProject(ctx, in.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	items, err := o.Invitations.ListByProject(ctx, in.ProjectID, in.Status)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = make([]models.Invitation, 0)
	}
	return items, nil
}

func (o *Operations) RevokeProjectInvitation(ctx context.Context, in models.RevokeProjectInvitationInput) error {
	err := o.Authz.CheckProject(ctx, in.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}

	inv, err := o.Invitations.GetByID(ctx, in.InvitationID)
	if err != nil {
		return err
	}
	if inv.ProjectID == nil || *inv.ProjectID != in.ProjectID {
		return errs.ErrInvitationNotFound
	}
	if inv.Status != models.InvitationStatusPending {
		return errs.ErrInvitationNotPending
	}
	if !inv.ExpiresAt.After(o.now()) {
		return errs.ErrInvitationExpired
	}

	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		_, txErr := o.Invitations.RevokeForProject(ctx, inv.ID, in.ProjectID)
		if txErr != nil {
			if errors.Is(txErr, database.ErrNotFound) {
				return errs.ErrInvitationNotPending
			}
			return txErr
		}
		return o.Notifications.ResolveByReference(ctx, NotificationKindProjectInvitation, inv.ID, string(models.InvitationStatusRevoked))
	})
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, invitationEvent(models.AuditInvitationRevoked, inv))
	return nil
}

func (o *Operations) ResendProjectInvitation(ctx context.Context, in models.ResendProjectInvitationInput) (*models.Invitation, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	err = o.Authz.CheckProject(ctx, in.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}

	inv, err := o.Invitations.GetByID(ctx, in.InvitationID)
	if err != nil {
		return nil, err
	}
	if inv.ProjectID == nil || *inv.ProjectID != in.ProjectID {
		return nil, errs.ErrInvitationNotFound
	}
	if inv.Status != models.InvitationStatusPending {
		return nil, errs.ErrInvitationNotPending
	}
	if !inv.ExpiresAt.After(o.now()) {
		return nil, errs.ErrInvitationExpired
	}

	project, err := o.Projects.GetByID(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}

	rawToken, tokenHash, err := GenerateToken()
	if err != nil {
		return nil, err
	}
	expiresAt := o.now().Add(InvitationTTL)

	updated, err := o.Invitations.ResendForProject(ctx, inv.ID, in.ProjectID, tokenHash, expiresAt)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, errs.ErrInvitationNotPending
		}
		return nil, err
	}

	o.Audit.Observe(ctx, invitationEvent(models.AuditInvitationResent, updated))
	o.enqueueInvitationEmail(ctx, models.InvitationTargetKindProject, project.Name, updated.Role, updated.Email, rawToken, ident.Sub.ID)
	return updated, nil
}

func (o *Operations) PreviewInvitation(ctx context.Context, token string) (*models.InvitationPreview, error) {
	if token == "" {
		return nil, errs.ErrInvitationNotFound
	}
	return o.Invitations.GetPreviewByTokenHash(ctx, HashToken(token))
}

func (o *Operations) AcceptInvitation(ctx context.Context, invitationID uuid.UUID) (*models.Invitation, error) {
	inv, err := o.Invitations.GetByID(ctx, invitationID)
	if err != nil {
		return nil, err
	}
	return o.acceptResolved(ctx, inv)
}

func (o *Operations) AcceptInvitationByToken(ctx context.Context, in models.AcceptInvitationByTokenInput) (*models.Invitation, error) {
	if in.Token == "" {
		return nil, errs.ErrInvitationNotFound
	}
	inv, err := o.Invitations.GetByTokenHash(ctx, HashToken(in.Token))
	if err != nil {
		return nil, err
	}
	return o.acceptResolved(ctx, inv)
}

func (o *Operations) validateInviteeForAction(ctx context.Context, inv *models.Invitation) (*models.Actor, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	caller, err := o.Actors.GetByID(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}
	if caller.VerifiedAt == nil {
		return nil, errs.ErrEmailNotVerified
	}
	// Return 404 on email mismatch so callers cannot probe other people's invitation IDs.
	if caller.Email == nil || !strings.EqualFold(*caller.Email, inv.Email) {
		return nil, errs.ErrInvitationNotFound
	}
	if inv.Status != models.InvitationStatusPending {
		return nil, errs.ErrInvitationNotPending
	}
	if !inv.ExpiresAt.After(o.now()) {
		return nil, errs.ErrInvitationExpired
	}
	return caller, nil
}

func (o *Operations) resolveTarget(ctx context.Context, inv *models.Invitation) (targetID uuid.UUID, targetName string, err error) {
	switch inv.TargetKind {
	case models.InvitationTargetKindOrganization:
		if inv.OrganizationID == nil {
			return uuid.Nil(), "", errs.ErrInvitationNotFound
		}
		org, err := o.Orgs.GetByID(ctx, *inv.OrganizationID)
		if err != nil {
			return uuid.Nil(), "", err
		}
		return org.ID, org.Name, nil
	case models.InvitationTargetKindProject:
		if inv.ProjectID == nil {
			return uuid.Nil(), "", errs.ErrInvitationNotFound
		}
		project, err := o.Projects.GetByID(ctx, *inv.ProjectID)
		if err != nil {
			return uuid.Nil(), "", err
		}
		return project.ID, project.Name, nil
	default:
		return uuid.Nil(), "", errs.ErrInvitationNotFound
	}
}

func (o *Operations) addTargetMember(ctx context.Context, inv *models.Invitation, actorID uuid.UUID) error {
	switch inv.TargetKind {
	case models.InvitationTargetKindOrganization:
		return o.Orgs.AddMember(ctx, models.OrganizationMember{
			OrganizationID: *inv.OrganizationID,
			ActorID:        actorID,
			Role:           models.OrganizationRole(inv.Role),
		})
	case models.InvitationTargetKindProject:
		return o.Projects.AddMember(ctx, models.ProjectMember{
			ProjectID: *inv.ProjectID,
			ActorID:   actorID,
			Role:      models.ProjectRole(inv.Role),
			Metadata:  json.RawMessage("{}"),
		})
	default:
		return errs.ErrInvitationNotFound
	}
}

func (o *Operations) acceptResolved(ctx context.Context, inv *models.Invitation) (*models.Invitation, error) {
	caller, err := o.validateInviteeForAction(ctx, inv)
	if err != nil {
		return nil, err
	}

	targetID, targetName, err := o.resolveTarget(ctx, inv)
	if err != nil {
		return nil, err
	}

	var accepted *models.Invitation
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var txErr error
		accepted, txErr = o.Invitations.Accept(ctx, inv.ID, caller.ID)
		if txErr != nil {
			if errors.Is(txErr, database.ErrNotFound) {
				return errs.ErrInvitationNotPending
			}
			return txErr
		}

		txErr = o.addTargetMember(ctx, inv, caller.ID)
		if txErr != nil {
			return txErr
		}
		txErr = o.Audit.Record(ctx, invitationEvent(models.AuditInvitationAccepted, inv))
		if txErr != nil {
			return txErr
		}

		txErr = o.Notifications.ResolveByReference(ctx, notificationKindForTarget(inv.TargetKind), inv.ID, string(models.InvitationStatusAccepted))
		if txErr != nil {
			return txErr
		}

		payloadBytes, mErr := json.Marshal(invitationResponseNotificationPayload{
			InvitationID: inv.ID,
			TargetKind:   inv.TargetKind,
			TargetID:     targetID,
			TargetName:   targetName,
			Email:        inv.Email,
			Role:         inv.Role,
			ActorID:      caller.ID,
		})
		if mErr != nil {
			return mErr
		}
		_, txErr = o.Notifications.Create(ctx, models.Notification{
			ActorID:     inv.InvitedBy,
			Kind:        NotificationKindInvitationAccepted,
			Category:    models.NotificationCategoryInfo,
			Payload:     payloadBytes,
			ReferenceID: &inv.ID,
		})
		return txErr
	})
	if err != nil {
		return nil, err
	}
	return accepted, nil
}

func (o *Operations) DeclineInvitation(ctx context.Context, invitationID uuid.UUID) (*models.Invitation, error) {
	inv, err := o.Invitations.GetByID(ctx, invitationID)
	if err != nil {
		return nil, err
	}
	caller, err := o.validateInviteeForAction(ctx, inv)
	if err != nil {
		return nil, err
	}

	targetID, targetName, err := o.resolveTarget(ctx, inv)
	if err != nil {
		return nil, err
	}

	var declined *models.Invitation
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var txErr error
		declined, txErr = o.Invitations.Decline(ctx, inv.ID)
		if txErr != nil {
			if errors.Is(txErr, database.ErrNotFound) {
				return errs.ErrInvitationNotPending
			}
			return txErr
		}

		txErr = o.Notifications.ResolveByReference(ctx, notificationKindForTarget(inv.TargetKind), inv.ID, string(models.InvitationStatusDeclined))
		if txErr != nil {
			return txErr
		}

		payloadBytes, mErr := json.Marshal(invitationResponseNotificationPayload{
			InvitationID: inv.ID,
			TargetKind:   inv.TargetKind,
			TargetID:     targetID,
			TargetName:   targetName,
			Email:        inv.Email,
			Role:         inv.Role,
			ActorID:      caller.ID,
		})
		if mErr != nil {
			return mErr
		}
		_, txErr = o.Notifications.Create(ctx, models.Notification{
			ActorID:     inv.InvitedBy,
			Kind:        NotificationKindInvitationDeclined,
			Category:    models.NotificationCategoryInfo,
			Payload:     payloadBytes,
			ReferenceID: &inv.ID,
		})
		return txErr
	})
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, invitationEvent(models.AuditInvitationDeclined, inv))
	return declined, nil
}

// BackfillNotificationsForActor inserts action notifications for any pending,
// non-expired invitations matching the actor's email. Idempotent: skips any
// invitation that already has a notification for this actor.
func (o *Operations) BackfillNotificationsForActor(ctx context.Context, actorID uuid.UUID, email string) error {
	normalized := strings.TrimSpace(strings.ToLower(email))
	if normalized == "" {
		return nil
	}

	pending, err := o.Invitations.ListPendingForEmail(ctx, normalized)
	if err != nil {
		return err
	}
	for _, inv := range pending {
		kind := notificationKindForTarget(inv.TargetKind)
		exists, err := o.Notifications.ExistsForActorAndReference(ctx, actorID, kind, inv.ID)
		if err != nil {
			return err
		}
		if exists {
			continue
		}

		var targetID uuid.UUID
		if inv.OrganizationID != nil {
			targetID = *inv.OrganizationID
		} else if inv.ProjectID != nil {
			targetID = *inv.ProjectID
		}

		payloadBytes, err := json.Marshal(invitationNotificationPayload{
			InvitationID: inv.ID,
			TargetKind:   inv.TargetKind,
			TargetID:     targetID,
			TargetName:   inv.TargetName,
			TargetPfpURL: inv.TargetPfpURL,
			Role:         inv.Role,
			InvitedBy:    inv.InvitedBy,
			Status:       string(models.InvitationStatusPending),
		})
		if err != nil {
			return err
		}

		_, err = o.Notifications.Create(ctx, models.Notification{
			ActorID:     actorID,
			Kind:        kind,
			Category:    models.NotificationCategoryAction,
			Payload:     payloadBytes,
			ReferenceID: &inv.ID,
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
	revoked, err := o.Invitations.RevokeSentBy(ctx, actorID)
	if err != nil {
		return err
	}
	for _, inv := range revoked {
		err = o.Notifications.ResolveByReference(ctx, notificationKindForTarget(inv.TargetKind), inv.ID, string(models.InvitationStatusRevoked))
		if err != nil {
			return err
		}
	}
	return nil
}
