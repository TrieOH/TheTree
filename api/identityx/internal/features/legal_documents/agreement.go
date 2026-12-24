package legal_documents

import (
	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"time"
	"uuid"
)

// The project agreement (ADR-0032) is accepted by a person, as the owner of
// projects. One acceptance covers every project they own, now or later,
// until the next major. An organization's projects are its owner's.

// CurrentAgreement is the published project agreement, nil when there is
// none.
func (o *Operations) CurrentAgreement(ctx context.Context) (*models.LegalDocument, error) {
	return o.currentOrNone(ctx, models.LegalProjectAgreement, nil)
}

// CheckAgreementTick returns the version of the agreement that the signed-in
// caller ticked, with their account, to be recorded once they become an
// owner. An API key can't tick anything.
func (o *Operations) CheckAgreementTick(ctx context.Context, version string, language *models.LegalLanguage) (*models.Actor, *models.ReadLegalDocument, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, nil, err
	}
	if ident.Sub.Type != models.HumanActorType || ident.Cred.Type != models.TokenCredentialType {
		return nil, nil, errs.ErrHumanOnly
	}
	doc, err := o.acceptable(ctx, models.LegalProjectAgreement, nil, version, orPortuguese(language))
	if err != nil {
		return nil, nil, err
	}
	actor, err := o.DB.GetActorByID(ctx, ident.Sub.ID)
	return actor, doc, err
}

// CheckNewProjectOwner refuses a new project whose owner hasn't accepted the
// current major. ticked is whether the caller is ticking it now, which only
// counts for themselves. It asks nothing while acceptance isn't Required.
func (o *Operations) CheckNewProjectOwner(ctx context.Context, ownerID uuid.UUID, ticked bool) error {
	if !o.Required {
		return nil
	}
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}
	if ticked && ident.Sub.ID == ownerID {
		return nil
	}
	needs, err := o.needsAgreement(ctx, ownerID)
	switch {
	case err != nil || needs == nil:
		return err
	case ident.Sub.ID == ownerID:
		return &errs.LegalAcceptanceRequiredError{Documents: []string{string(models.LegalProjectAgreement)}}
	}
	return errs.ErrOwnerAgreementRequired
}

// needsAgreement is the current agreement when the person still has to
// accept it, and nil otherwise.
func (o *Operations) needsAgreement(ctx context.Context, ownerID uuid.UUID) (*models.LegalDocument, error) {
	current, err := o.CurrentAgreement(ctx)
	if err != nil || current == nil {
		return nil, err
	}
	accepted, err := o.DB.HasAcceptedLegalMajor(ctx, sqlc.HasAcceptedLegalMajorParams{ActorID: ownerID, Kind: string(current.Kind), Major: current.Version.Major})
	if err != nil || accepted {
		return nil, err
	}
	owner, err := o.DB.GetActorByID(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	exempt, err := o.exempt(ctx, owner)
	if err != nil || exempt {
		return nil, err
	}
	return current, nil
}

// CheckTransferConsent returns what a person accepts by taking a project
// over: the version they ticked. The tick is asked for each time, though
// they may have accepted it for another project, since this one is new to
// them. It's nil, with their account, when there is nothing to accept.
func (o *Operations) CheckTransferConsent(ctx context.Context, version *string, language *models.LegalLanguage) (*models.Actor, *models.ReadLegalDocument, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, nil, err
	}
	if version != nil {
		return o.CheckAgreementTick(ctx, *version, language)
	}
	actor, err := o.DB.GetActorByID(ctx, ident.Sub.ID)
	if err != nil {
		return nil, nil, err
	}
	current, err := o.CurrentAgreement(ctx)
	if err != nil || current == nil {
		return actor, nil, err
	}
	exempt, err := o.exempt(ctx, actor)
	if err != nil {
		return nil, nil, err
	}
	if !exempt {
		return nil, nil, &errs.LegalAcceptanceRequiredError{Documents: []string{string(current.Kind)}}
	}
	return actor, nil, nil
}

// AsksNewOwner reports whether a project's new owner has to accept the
// agreement before it's theirs.
func (o *Operations) AsksNewOwner(ctx context.Context) (bool, error) {
	if !o.Required {
		return false, nil
	}
	current, err := o.CurrentAgreement(ctx)
	return current != nil, err
}

// TellNewOwner puts the agreement in front of somebody who became an owner
// without accepting it, which happens while acceptance isn't Required: they
// weren't there when it was announced. Call it in the transaction that makes
// them the owner.
func (o *Operations) TellNewOwner(ctx context.Context, ownerID uuid.UUID) error {
	current, err := o.needsAgreement(ctx, ownerID)
	if err != nil || current == nil {
		return err
	}
	n, err := notification(models.NotificationLegalPublished, models.NotificationCategoryAction, current, nil, nil)
	if err != nil {
		return err
	}
	_, err = o.DB.NotifyActiveHumanOnce(ctx, sqlc.NotifyActiveHumanOnceParams{
		ActorID:     ownerID,
		Kind:        n.Kind,
		Category:    string(n.Category),
		Payload:     n.Payload,
		ReferenceID: *n.ReferenceID,
	})
	return err
}

// ProjectClosed reports whether nobody may sign in to the project because
// its owner is late with the agreement. Nothing is read while acceptance
// isn't Required.
func (o *Operations) ProjectClosed(ctx context.Context, projectID uuid.UUID) (bool, error) {
	if !o.Required {
		return false, nil
	}
	standing, err := o.DB.GetProjectAgreement(ctx, projectID)
	if err != nil {
		return false, err
	}
	return overdue(standing.DueAt, time.Now()), nil
}

func overdue(due *time.Time, now time.Time) bool { return due != nil && !now.Before(*due) }

// GetProjectAgreement is where a project stands with the agreement, for its
// owner and admins.
func (o *Operations) GetProjectAgreement(ctx context.Context, projectID uuid.UUID) (*models.ProjectAgreement, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	standing, err := o.DB.GetProjectAgreement(ctx, projectID)
	if err != nil {
		return nil, err
	}
	current, err := o.CurrentAgreement(ctx)
	if err != nil {
		return nil, err
	}
	late := overdue(standing.DueAt, time.Now())
	out := &models.ProjectAgreement{Deadline: standing.DueAt, SignInBlocked: o.Required && late}
	if current != nil {
		out.CurrentVersion = &current.Version
	}
	switch {
	case late:
		out.State = models.AgreementOverdue
	case standing.DueAt != nil:
		out.State = models.AgreementPending
	case current != nil && standing.SignedMajor >= current.Version.Major:
		out.State = models.AgreementAccepted
	case standing.Exempt:
		out.State = models.AgreementExempt
	case standing.Migrated:
		out.State = models.AgreementMigrated
	default:
		out.State = models.AgreementNotPublished
	}
	return out, nil
}

// ownerStanding is where a person stands with the agreement, for the first
// of their projects it's due for. It's empty for who owns none.
func (o *Operations) ownerStanding(ctx context.Context, actor *models.Actor) ([]models.LegalStanding, error) {
	if actor.ProjectID != nil {
		return nil, nil
	}
	owned, err := o.DB.ListOwnerAgreements(ctx, &actor.ID)
	if err != nil || len(owned) == 0 {
		return nil, err
	}
	list, err := o.DB.ListLegalStatus(ctx, sqlc.ListLegalStatusParams{ActorID: actor.ID, Kinds: kindNames([]models.LegalDocumentKind{models.LegalProjectAgreement})})
	if err != nil || len(list) == 0 {
		return nil, err
	}
	// Standing doesn't know what the migration gave each project.
	list[0].DueAt = nil
	for _, p := range owned {
		if p.DueAt != nil && (list[0].DueAt == nil || p.DueAt.Before(*list[0].DueAt)) {
			list[0].DueAt = p.DueAt
		}
	}
	return list, nil
}
