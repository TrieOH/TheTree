// Package transfers moves projects and organizations from one owner to
// another (ADR-0032). Whoever owns a project answers for it, so a new owner
// accepts the project agreement first: until they do, the transfer only
// waits here, and everything stays with its owner. The projects and
// organizations features check who may start one and cross this one to do it.
// Build wires it.
package transfers

import (
	"context"
	"encoding/json"
	"errors"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/verification"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
)

// TransferTTL is how long the new owner has to answer, the same as an
// invitation.
const TransferTTL = 7 * 24 * time.Hour

type Deps struct {
	DB *sqlc.DB
	// Legal knows whether a new owner has to accept the project agreement,
	// and records that they did.
	Legal *legal_documents.Operations
	Authz *authz.Service
	Audit *audit.Log
	// Verification looks at a project again once it has another owner: who
	// answers for it and the agreement were the last one's.
	Verification *verification.Operations
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// ── starting ──────────────────────────────────────────────────────────────

// StartProject moves the project to newOwnerID's own account, or to toOrgID,
// whose owner newOwnerID is. It's done at once when the owner stays the same
// or has nothing to accept, and offered to them otherwise. The caller has
// checked that whoever asks may.
func (o *Operations) StartProject(ctx context.Context, project *models.Project, toOrgID *uuid.UUID, newOwnerID uuid.UUID) (*models.TransferredProject, error) {
	owner, err := o.Authz.ProjectOwner(ctx, project)
	if err != nil {
		return nil, err
	}
	asks := false
	if owner != newOwnerID {
		err = o.CheckNewOwner(ctx, newOwnerID)
		if err != nil {
			return nil, err
		}
		asks, err = o.Legal.AsksNewOwner(ctx)
		if err != nil {
			return nil, err
		}
	}
	if asks {
		offered, err := o.offer(ctx, sqlc.CreateOwnershipTransferParams{ProjectID: &project.ID, ToOrganizationID: toOrgID, FromOwnerID: owner, ToOwnerID: newOwnerID})
		if err != nil {
			return nil, err
		}
		return &models.TransferredProject{Project: *project, PendingTransfer: offered}, nil
	}

	moved, err := o.DB.InTx(ctx, func(ctx context.Context) (*models.Project, error) {
		err := o.CancelOf(ctx, &project.ID, nil)
		if err != nil {
			return nil, err
		}
		moved, err := o.moveProject(ctx, project, toOrgID, newOwnerID, nil)
		if err != nil || owner == newOwnerID {
			return moved, err
		}
		return moved, o.Legal.TellNewOwner(ctx, newOwnerID)
	})
	if err != nil {
		return nil, err
	}
	purgeMove(ctx, project, toOrgID)
	o.Verification.Refresh(ctx, project.ID)
	return &models.TransferredProject{Project: *moved}, nil
}

// StartOrganization is StartProject for an organization with everything in
// it. One without projects has nothing to answer for yet.
func (o *Operations) StartOrganization(ctx context.Context, org *models.Organization, newOwnerID uuid.UUID) (*models.TransferredOrganization, error) {
	err := o.CheckNewOwner(ctx, newOwnerID)
	if err != nil {
		return nil, err
	}
	hasProjects, err := o.DB.OrganizationHasActiveProjects(ctx, &org.ID)
	if err != nil {
		return nil, err
	}
	asks := false
	if hasProjects {
		asks, err = o.Legal.AsksNewOwner(ctx)
		if err != nil {
			return nil, err
		}
	}
	if asks {
		offered, err := o.offer(ctx, sqlc.CreateOwnershipTransferParams{OrganizationID: &org.ID, FromOwnerID: org.OwnerID, ToOwnerID: newOwnerID})
		if err != nil {
			return nil, err
		}
		return &models.TransferredOrganization{Organization: *org, PendingTransfer: offered}, nil
	}

	moved, err := o.DB.InTx(ctx, func(ctx context.Context) (*models.Organization, error) {
		moved, err := o.moveOrganization(ctx, org, newOwnerID, nil)
		if err != nil || !hasProjects {
			return moved, err
		}
		return moved, o.Legal.TellNewOwner(ctx, newOwnerID)
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Org(org.ID))
	o.Verification.RefreshOwned(ctx, newOwnerID)
	return &models.TransferredOrganization{Organization: *moved}, nil
}

// CheckNewOwner refuses somebody banned as the owner of anything more. The
// answer doesn't say that they are: whoever asks may be a stranger to them.
func (o *Operations) CheckNewOwner(ctx context.Context, ownerID uuid.UUID) error {
	banned, err := o.DB.IsActorBanned(ctx, &ownerID)
	if err != nil {
		return err
	}
	if banned {
		return errs.ErrOwnerUnavailable
	}
	return nil
}

func (o *Operations) offer(ctx context.Context, in sqlc.CreateOwnershipTransferParams) (*models.OwnershipTransfer, error) {
	in.ExpiresAt = time.Now().Add(TransferTTL)
	event := new(transferEvent(&models.OwnershipTransfer{
		ProjectID: in.ProjectID, OrganizationID: in.OrganizationID, ToOrganizationID: in.ToOrganizationID, ToOwnerID: in.ToOwnerID,
	}, models.AuditProjectTransferOffered, models.AuditOrganizationTransferOffered))
	var offered *models.OwnershipTransfer
	err := o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		// One nobody answered must not stand in the way until the daily
		// cleanup.
		err := ExpirePending(ctx, o.DB)
		if err != nil {
			return err
		}
		id, err := o.DB.CreateOwnershipTransfer(ctx, in)
		if err != nil {
			return err
		}
		offered, err = o.DB.GetOwnershipTransfer(ctx, id)
		if err != nil {
			return err
		}
		return o.notify(ctx, offered, in.ToOwnerID, models.NotificationTransferOffered, models.NotificationCategoryAction)
	})
	return offered, err
}

// ── moving ────────────────────────────────────────────────────────────────

// moveProject gives the project its new owner, in the caller's transaction.
// accepted is the agreement they ticked for it, if they did.
func (o *Operations) moveProject(ctx context.Context, project *models.Project, toOrgID *uuid.UUID, newOwnerID uuid.UUID, accepted *models.ReadLegalDocument) (*models.Project, error) {
	oldOwnerID, err := o.Authz.ProjectOwner(ctx, project)
	if err != nil {
		return nil, err
	}
	moved, err := o.DB.TransferProject(ctx, sqlc.TransferProjectParams{OrganizationID: toOrgID, OwnerID: &newOwnerID, ID: project.ID})
	if err != nil {
		return nil, err
	}
	if oldOwnerID != newOwnerID {
		// They named who answered for the project until now.
		err = o.DB.DeleteProjectLegalIdentity(ctx, project.ID)
		if err != nil {
			return nil, err
		}
	}
	if toOrgID != nil {
		// They reach it through the organization from now on.
		err = o.DB.RemoveProjectMembersInOrganization(ctx, sqlc.RemoveProjectMembersInOrganizationParams{ProjectID: project.ID, OrganizationID: *toOrgID})
	} else {
		err = o.makeOwner(ctx, project, newOwnerID)
	}
	if err != nil {
		return nil, err
	}
	after := audit.Fields{"owner_id": moved.OwnerID, "organization_id": moved.OrganizationID}
	if accepted != nil {
		after["agreement_version"] = accepted.Version.String()
	}
	// The entry belongs to the organization the project leaves, if any; the
	// one it joins sees it as part of the project.
	return moved, o.Audit.Record(ctx, audit.Event{
		Action:         models.AuditProjectTransferred,
		Target:         &project.ID,
		OrganizationID: project.OrganizationID,
		Before:         audit.Fields{"owner_id": project.OwnerID, "organization_id": project.OrganizationID},
		After:          after,
	})
}

// makeOwner gives the new owner of a personal project their role. The last
// one stays on as an admin, unless they had it through an organization.
func (o *Operations) makeOwner(ctx context.Context, project *models.Project, newOwnerID uuid.UUID) error {
	err := o.DB.UpsertProjectMemberRole(ctx, sqlc.UpsertProjectMemberRoleParams{
		ProjectID: project.ID,
		ActorID:   newOwnerID,
		Role:      models.ProjectRoleOwner,
		Metadata:  json.RawMessage("{}"),
	})
	if err != nil || project.OrganizationID != nil || project.OwnerID == newOwnerID {
		return err
	}
	_, err = o.DB.UpdateProjectMemberRole(ctx, sqlc.UpdateProjectMemberRoleParams{
		Role:      models.ProjectRoleAdmin,
		ProjectID: project.ID,
		ActorID:   project.OwnerID,
	})
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	return err
}

func (o *Operations) moveOrganization(ctx context.Context, org *models.Organization, newOwnerID uuid.UUID, accepted *models.ReadLegalDocument) (*models.Organization, error) {
	// What was offered to the last owner, or by them, isn't the new one's.
	err := o.CancelOf(ctx, nil, &org.ID)
	if err != nil {
		return nil, err
	}
	err = o.DB.TransferOrganizationOwnership(ctx, sqlc.TransferOrganizationOwnershipParams{OwnerID: newOwnerID, ID: org.ID})
	if err != nil {
		return nil, err
	}
	moved, err := o.DB.GetOrganizationByID(ctx, org.ID)
	if err != nil {
		return nil, err
	}
	after := audit.Fields{"owner_id": newOwnerID}
	if accepted != nil {
		after["agreement_version"] = accepted.Version.String()
	}
	return moved, o.Audit.Record(ctx, audit.Event{
		Action: models.AuditOrganizationTransferred,
		Target: &org.ID,
		Before: audit.Fields{"owner_id": org.OwnerID},
		After:  after,
	})
}

// purgeMove clears the public pages that list the project under an owner.
func purgeMove(ctx context.Context, before *models.Project, toOrgID *uuid.UUID) {
	if before.OrganizationID != nil {
		httpcache.Purge(ctx, cachetags.Org(*before.OrganizationID))
	} else {
		httpcache.Purge(ctx, cachetags.Profile(before.OwnerID))
	}
	if toOrgID != nil {
		httpcache.Purge(ctx, cachetags.Org(*toOrgID))
	}
}

// ── answering ─────────────────────────────────────────────────────────────

// ListMyTransfers is what the caller was offered and can still answer.
func (o *Operations) ListMyTransfers(ctx context.Context, caller *models.Identity) ([]models.OwnershipTransfer, error) {
	return o.DB.ListPendingTransfersToOwner(ctx, caller.Sub.ID)
}

// offeredToCaller is a pending transfer to the caller, in person. Anybody
// else's doesn't exist for them.
func (o *Operations) offeredToCaller(ctx context.Context, caller *models.Identity, id uuid.UUID) (*models.OwnershipTransfer, error) {
	err := requireInPerson(caller)
	if err != nil {
		return nil, err
	}
	t, err := o.DB.GetOwnershipTransfer(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.ToOwnerID != caller.Sub.ID {
		return nil, &database.NotFoundError{Named: errs.ErrTransferNotFound}
	}
	if t.Status != models.TransferPending || !t.ExpiresAt.After(time.Now()) {
		return nil, errs.ErrTransferNotPending
	}
	return t, nil
}

func requireInPerson(caller *models.Identity) error {
	if caller.Sub.Type != models.HumanActorType || caller.Cred.Type != models.TokenCredentialType {
		return errs.ErrHumanOnly
	}
	return nil
}

// AcceptTransfer makes the caller the owner of what they were offered, with
// the agreement they tick, together.
func (o *Operations) AcceptTransfer(ctx context.Context, caller *models.Identity, transferID uuid.UUID, agreementVersion *string, agreementLanguage *models.LegalLanguage) (*models.OwnershipTransfer, error) {
	t, err := o.offeredToCaller(ctx, caller, transferID)
	if err != nil {
		return nil, err
	}
	actor, agreement, err := o.Legal.CheckTransferConsent(ctx, agreementVersion, agreementLanguage)
	if err != nil {
		return nil, err
	}
	var ticked []models.ReadLegalDocument
	if agreement != nil {
		ticked = append(ticked, *agreement)
	}

	var project *models.Project
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		err := o.close(ctx, t, models.TransferAccepted)
		if err != nil {
			return err
		}
		// A ban may have landed since their session was checked.
		err = o.CheckNewOwner(ctx, t.ToOwnerID)
		if err != nil {
			return err
		}
		ticked, err = o.Legal.RecordAcceptances(ctx, actor, ticked, models.LegalAcceptedAtOwnershipTransfer)
		if err != nil {
			return err
		}
		if t.ProjectID != nil {
			project, err = o.completeProject(ctx, t, agreement)
		} else {
			err = o.completeOrganization(ctx, t, agreement)
		}
		if err != nil {
			return err
		}
		return o.notify(ctx, t, t.FromOwnerID, models.NotificationTransferAccepted, models.NotificationCategoryInfo)
	})
	if err != nil {
		return nil, err
	}
	o.Legal.ObserveAcceptances(ctx, actor, ticked)
	if project != nil {
		purgeMove(ctx, project, t.ToOrganizationID)
	} else {
		httpcache.Purge(ctx, cachetags.Org(*t.OrganizationID))
	}
	// All of them, since the agreement they ticked covers the others too.
	o.Verification.RefreshOwned(ctx, t.ToOwnerID)
	return o.DB.GetOwnershipTransfer(ctx, t.ID)
}

// completeProject returns the project as it was. A lot can change in a week:
// the project must still be of whoever offered it, and the organization it
// goes to, the caller's.
func (o *Operations) completeProject(ctx context.Context, t *models.OwnershipTransfer, agreement *models.ReadLegalDocument) (*models.Project, error) {
	project, err := o.DB.GetProjectByID(ctx, *t.ProjectID)
	if err != nil {
		return nil, err
	}
	owner, err := o.Authz.ProjectOwner(ctx, project)
	if err != nil {
		return nil, err
	}
	if owner != t.FromOwnerID {
		return nil, errs.ErrTransferNotPending
	}
	if t.ToOrganizationID != nil {
		org, err := o.DB.GetOrganizationByID(ctx, *t.ToOrganizationID)
		if err != nil {
			return nil, err
		}
		if org.OwnerID != t.ToOwnerID {
			return nil, errs.ErrTransferNotPending
		}
	}
	_, err = o.moveProject(ctx, project, t.ToOrganizationID, t.ToOwnerID, agreement)
	return project, err
}

func (o *Operations) completeOrganization(ctx context.Context, t *models.OwnershipTransfer, agreement *models.ReadLegalDocument) error {
	org, err := o.DB.GetOrganizationByID(ctx, *t.OrganizationID)
	if err != nil {
		return err
	}
	if org.OwnerID != t.FromOwnerID {
		return errs.ErrTransferNotPending
	}
	_, err = o.DB.GetOrganizationMember(ctx, sqlc.GetOrganizationMemberParams{ActorID: t.ToOwnerID, OrganizationID: org.ID})
	if errors.Is(err, database.ErrNotFound) {
		return errs.ErrNotOrgMember
	}
	if err != nil {
		return err
	}
	_, err = o.moveOrganization(ctx, org, t.ToOwnerID, agreement)
	return err
}

// DeclineTransfer leaves everything with its owner, and tells them.
func (o *Operations) DeclineTransfer(ctx context.Context, caller *models.Identity, transferID uuid.UUID) (*models.OwnershipTransfer, error) {
	t, err := o.offeredToCaller(ctx, caller, transferID)
	if err != nil {
		return nil, err
	}
	event := new(transferEvent(t, models.AuditProjectTransferDeclined, models.AuditOrganizationTransferDeclined))
	err = o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		err := o.close(ctx, t, models.TransferDeclined)
		if err != nil {
			return err
		}
		return o.notify(ctx, t, t.FromOwnerID, models.NotificationTransferDeclined, models.NotificationCategoryInfo)
	})
	if err != nil {
		return nil, err
	}
	return o.DB.GetOwnershipTransfer(ctx, t.ID)
}

// ── the owner's side ──────────────────────────────────────────────────────

// GetProjectTransfer is what the project waits on, for its owner and admins.
func (o *Operations) GetProjectTransfer(ctx context.Context, projectID uuid.UUID) (*models.OwnershipTransfer, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.GetPendingTransferOf(ctx, sqlc.GetPendingTransferOfParams{ProjectID: &projectID})
}

// GetOrganizationTransfer is GetProjectTransfer for an organization.
func (o *Operations) GetOrganizationTransfer(ctx context.Context, organizationID uuid.UUID) (*models.OwnershipTransfer, error) {
	err := o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.GetPendingTransferOf(ctx, sqlc.GetPendingTransferOfParams{OrganizationID: &organizationID})
}

// CancelProjectTransfer takes the offer back, by the project's owner in
// person.
func (o *Operations) CancelProjectTransfer(ctx context.Context, projectID uuid.UUID) error {
	err := o.Authz.CheckProjectOwner(ctx, projectID)
	if err != nil {
		return err
	}
	return o.cancel(ctx, &projectID, nil)
}

// CancelOrganizationTransfer is CancelProjectTransfer for an organization.
func (o *Operations) CancelOrganizationTransfer(ctx context.Context, caller *models.Identity, organizationID uuid.UUID) error {
	err := requireInPerson(caller)
	if err != nil {
		return err
	}
	// First, so nobody outside learns that the organization exists.
	err = o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleOwner)
	if err != nil {
		return err
	}
	org, err := o.DB.GetOrganizationByID(ctx, organizationID)
	if err != nil {
		return err
	}
	if org.OwnerID != caller.Sub.ID {
		return libauthz.ErrInsufficientRole
	}
	return o.cancel(ctx, nil, &organizationID)
}

func (o *Operations) cancel(ctx context.Context, projectID, organizationID *uuid.UUID) error {
	t, err := o.DB.GetPendingTransferOf(ctx, sqlc.GetPendingTransferOfParams{ProjectID: projectID, OrganizationID: organizationID})
	if err != nil {
		return err
	}
	event := new(transferEvent(t, models.AuditProjectTransferCancelled, models.AuditOrganizationTransferCancelled))
	return o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		return o.close(ctx, t, models.TransferCancelled)
	})
}

// ── what every change shares ──────────────────────────────────────────────

// CancelOf drops what is pending of a project, or of an organization, its
// projects and the projects offered to it, in the caller's transaction: they
// were deleted, or moved some other way.
func (o *Operations) CancelOf(ctx context.Context, projectID, organizationID *uuid.UUID) error {
	ids, err := o.DB.CancelTransfersOf(ctx, sqlc.CancelTransfersOfParams{ProjectID: projectID, OrganizationID: organizationID})
	if err != nil {
		return err
	}
	return resolveOffers(ctx, o.DB, ids, models.TransferCancelled)
}

// CancelOfBanned drops what a person who was just banned was offered, and what
// they offered of their own projects, in the caller's transaction. An
// organization they were already giving away, or a project of one, can still
// go: a ban doesn't close those, and nobody else could hand them over.
func (o *Operations) CancelOfBanned(ctx context.Context, actorID uuid.UUID) error {
	ids, err := o.DB.CancelTransfersOfBanned(ctx, actorID)
	if err != nil {
		return err
	}
	return resolveOffers(ctx, o.DB, ids, models.TransferCancelled)
}

// ExpirePending ends the transfers nobody answered in time. The daily cleanup
// runs it too.
func ExpirePending(ctx context.Context, db *sqlc.DB) error {
	ids, err := db.ExpireOwnershipTransfers(ctx)
	if err != nil {
		return err
	}
	return resolveOffers(ctx, db, ids, models.TransferExpired)
}

func resolveOffers(ctx context.Context, db *sqlc.DB, ids []uuid.UUID, status models.TransferStatus) error {
	for _, id := range ids {
		err := db.ResolveNotificationsByReference(ctx, sqlc.ResolveNotificationsByReferenceParams{
			Status:      string(status),
			Kind:        models.NotificationTransferOffered,
			ReferenceID: &id,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// close ends the transfer and its notification. Somebody else may have ended
// it a moment ago.
func (o *Operations) close(ctx context.Context, t *models.OwnershipTransfer, status models.TransferStatus) error {
	err := o.DB.CloseOwnershipTransfer(ctx, sqlc.CloseOwnershipTransferParams{ID: t.ID, Status: status})
	if err != nil {
		return err
	}
	return resolveOffers(ctx, o.DB, []uuid.UUID{t.ID}, status)
}

func (o *Operations) notify(ctx context.Context, t *models.OwnershipTransfer, to uuid.UUID, kind string, category models.NotificationCategory) error {
	fields := map[string]any{
		"transfer_id": t.ID, "project_id": t.ProjectID, "organization_id": t.OrganizationID,
		"to_organization_id": t.ToOrganizationID, "name": t.Name, "logo_url": t.LogoURL,
		"from_owner_id": t.FromOwnerID, "to_owner_id": t.ToOwnerID, "expires_at": t.ExpiresAt,
	}
	if kind == models.NotificationTransferOffered {
		fields["status"] = models.TransferPending
	}
	payload, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	_, err = o.DB.CreateNotification(ctx, sqlc.CreateNotificationParams{
		ActorID: to, Kind: kind, Category: category, Payload: payload, ReferenceID: &t.ID,
	})
	return err
}

// transferEvent names who the project or the organization was offered to.
func transferEvent(t *models.OwnershipTransfer, ofProject, ofOrganization models.AuditAction) audit.Event {
	if t.ProjectID == nil {
		return audit.Event{Action: ofOrganization, Target: t.OrganizationID, After: audit.Fields{"owner_id": t.ToOwnerID}}
	}
	return audit.Event{
		Action: ofProject, Target: t.ProjectID,
		After: audit.Fields{"owner_id": t.ToOwnerID, "organization_id": t.ToOrganizationID},
	}
}
