package projects

import (
	"context"
	"strings"
	"unicode/utf8"
	"uuid"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/types"
)

const maxDescription = 500

// details are what a new project says about itself and who answers for it,
// checked.
type details struct {
	description  string
	supportEmail *string
	legalName    string
	taxID        *types.TaxID // nil when none was sent
}

func (o *Operations) checkDetails(in models.CreateProjectInput) (details, error) {
	var d details
	var err error
	if in.Description != nil {
		d.description, err = checkDescription(*in.Description)
		if err != nil {
			return details{}, err
		}
	}
	if in.SupportEmail != nil {
		d.supportEmail, err = checkSupportEmail(*in.SupportEmail)
		if err != nil {
			return details{}, err
		}
	}
	if in.LegalName != nil || in.TaxID != nil {
		d.legalName, d.taxID, err = checkLegalIdentity(in.LegalName, in.TaxID)
		if err != nil {
			return details{}, err
		}
	}
	// The one switch of everything the fronts have to send first.
	if !o.Legal.Required {
		return d, nil
	}
	var missing []string
	if d.supportEmail == nil {
		missing = append(missing, "support_email")
	}
	if d.taxID == nil {
		missing = append(missing, "legal_name", "tax_id")
	}
	if len(missing) > 0 {
		return details{}, &errs.ProjectDetailsRequiredError{Fields: missing}
	}
	return d, nil
}

func checkDescription(s string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxDescription {
		return "", errs.ErrProjectDescriptionTooLong
	}
	return s, nil
}

func checkSupportEmail(s string) (*string, error) {
	email, ok := types.ParseEmail(s)
	if !ok {
		return nil, errs.ErrInvalidSupportEmail
	}
	return new(string(email)), nil
}

func checkLegalIdentity(legalName, taxID *string) (string, *types.TaxID, error) {
	if legalName == nil || taxID == nil || strings.TrimSpace(*legalName) == "" {
		return "", nil, errs.ErrLegalIdentityIncomplete
	}
	id, err := types.ParseTaxID(*taxID)
	if err != nil {
		return "", nil, errs.ErrInvalidTaxID
	}
	return strings.TrimSpace(*legalName), &id, nil
}

// consent is the project agreement as the caller ticked it for a new
// project. It's empty when they didn't.
type consent struct {
	actor *models.Actor
	docs  []models.ReadLegalDocument
}

// checkAgreement checks the tick that came with a new project, and that its
// owner is covered.
func (o *Operations) checkAgreement(ctx context.Context, ownerID uuid.UUID, version *string, language *models.LegalLanguage) (*consent, error) {
	c := &consent{}
	if version != nil {
		actor, doc, err := o.Legal.CheckAgreementTick(ctx, *version, language)
		if err != nil {
			return nil, err
		}
		c.actor, c.docs = actor, []models.ReadLegalDocument{*doc}
	}
	return c, o.Legal.CheckNewProjectOwner(ctx, ownerID, version != nil)
}

func (c *consent) observe(ctx context.Context, legal *legal_documents.Operations) {
	if c.actor != nil {
		legal.ObserveAcceptances(ctx, c.actor, c.docs)
	}
}

// keepDetails stores what came with a new project, in the transaction that
// creates it.
func (o *Operations) keepDetails(ctx context.Context, project *models.Project, d details, c *consent) error {
	if d.taxID != nil {
		_, err := o.storeLegalIdentity(ctx, project.ID, d.legalName, *d.taxID)
		if err != nil {
			return err
		}
	}
	if c.actor != nil {
		var err error
		c.docs, err = o.Legal.RecordAcceptances(ctx, c.actor, c.docs, models.LegalAcceptedAtProjectCreation)
		if err != nil {
			return err
		}
	}
	return o.Legal.TellNewOwner(ctx, project.OwnerID)
}

// checkUpdate checks and cleans the fields that need it.
func (o *Operations) checkUpdate(ctx context.Context, project *models.Project, in *models.UpdateProjectInput) error {
	if in.Description.Value != nil {
		description, err := checkDescription(*in.Description.Value)
		if err != nil {
			return err
		}
		in.Description.Value = &description
	}
	if in.SupportEmail != nil {
		supportEmail, err := checkSupportEmail(*in.SupportEmail)
		if err != nil {
			return err
		}
		in.SupportEmail = supportEmail
	}
	if in.ShowOnProfile == nil {
		return nil
	}
	// It tells everybody who owns the project, so no admin decides it.
	err := o.Authz.CheckProjectOwner(ctx, project.ID)
	if err != nil {
		return err
	}
	if *in.ShowOnProfile && project.OrganizationID != nil {
		return errs.ErrOrgProjectOnProfile
	}
	return nil
}

// publicFields are what an update can change, for the audit log. The support
// email shows only as changed.
func publicFields(p *models.Project) audit_log.Fields {
	return audit_log.Fields{
		"name": p.Name, "logo_url": p.LogoURL, "description": p.Description,
		"support_email": p.SupportEmail, "show_on_profile": p.ShowOnProfile,
	}
}

// purgePublic clears every public page the project can be on.
func purgePublic(ctx context.Context, project *models.Project) {
	httpcache.Purge(ctx, cachetags.Directory)
	if project.OrganizationID != nil {
		httpcache.Purge(ctx, cachetags.Org(*project.OrganizationID))
		return
	}
	httpcache.Purge(ctx, cachetags.Profile(project.OwnerID))
}

// ── who answers for the project ───────────────────────────────────────────

// GetProjectLegalIdentity is the legal name and masked tax id, for the
// project's owner in person.
func (o *Operations) GetProjectLegalIdentity(ctx context.Context, projectID uuid.UUID) (*models.ProjectLegalIdentity, error) {
	err := o.Authz.CheckProjectOwner(ctx, projectID)
	if err != nil {
		return nil, err
	}
	stored, err := o.DB.GetProjectLegalIdentity(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return o.openLegalIdentity(stored)
}

// SetProjectLegalIdentity replaces them.
func (o *Operations) SetProjectLegalIdentity(ctx context.Context, in models.SetProjectLegalIdentityInput) (*models.ProjectLegalIdentity, error) {
	err := o.Authz.CheckProjectOwner(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	name, id, err := checkLegalIdentity(&in.LegalName, &in.TaxID)
	if err != nil {
		return nil, err
	}
	stored, err := o.DB.InTx(ctx, func(ctx context.Context) (*models.StoredLegalIdentity, error) {
		return o.storeLegalIdentity(ctx, in.ProjectID, name, *id)
	})
	if err != nil {
		return nil, err
	}
	o.Verification.Refresh(ctx, in.ProjectID)
	return o.openLegalIdentity(stored)
}

// storeLegalIdentity seals and stores the identity with its audit entry,
// which has neither of its values, in the caller's transaction.
func (o *Operations) storeLegalIdentity(ctx context.Context, projectID uuid.UUID, legalName string, id types.TaxID) (*models.StoredLegalIdentity, error) {
	sealed, err := o.Vault.EncryptPrivateKey([]byte(id.Reveal()))
	if err != nil {
		return nil, err
	}
	stored, err := o.DB.SetProjectLegalIdentity(ctx, db.SetProjectLegalIdentityParams{
		ProjectID:      projectID,
		LegalName:      legalName,
		TaxIDType:      id.Type(),
		EncryptedTaxID: sealed,
	})
	if err != nil {
		return nil, err
	}
	return stored, o.Audit.Record(ctx, audit_log.Event{
		Action: models.AuditProjectLegalIdentitySet, Target: &projectID, After: audit_log.Fields{"type": id.Type()},
	})
}

func (o *Operations) openLegalIdentity(stored *models.StoredLegalIdentity) (*models.ProjectLegalIdentity, error) {
	raw, err := o.Vault.DecryptPrivateKey(stored.EncryptedTaxID)
	if err != nil {
		return nil, err
	}
	id, err := types.ParseTaxID(string(raw))
	if err != nil {
		return nil, err
	}
	return &models.ProjectLegalIdentity{
		LegalName: stored.LegalName, TaxIDType: stored.TaxIDType, TaxID: id, UpdatedAt: stored.UpdatedAt,
	}, nil
}
