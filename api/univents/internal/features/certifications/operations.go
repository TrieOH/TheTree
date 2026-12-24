package certifications

import (
	"context"
	"encoding/json"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/cachetags"
	"univents/internal/jobs"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/httpcache"
	libjobs "github.com/TrieOH/ts/kit/jobs"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	DB    *sqlc.DB
	Jobs  libjobs.Enqueuer
	Authz *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) CreateCertificationTemplate(ctx context.Context, payload models.CreateCertificationTemplateInput) (*models.CertificationTemplate, error) {
	design, err := json.Marshal(payload.DesignData)
	if err != nil {
		return nil, errs.ErrInvalidDesignData
	}
	_, err = o.Authz.Edition(ctx, payload.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.CreateCertificationTemplate(ctx, sqlc.CreateCertificationTemplateParams{
		EditionID:   payload.EditionID,
		Kind:        payload.Kind,
		Name:        payload.Name,
		Description: payload.Description,
		DesignData:  design,
	})
}

func (o *Operations) UpdateCertificationTemplate(ctx context.Context, payload models.UpdateCertificationTemplateInput) (*models.CertificationTemplate, error) {
	design, err := json.Marshal(payload.DesignData)
	if err != nil {
		return nil, errs.ErrInvalidDesignData
	}
	template, err := o.DB.GetCertificationTemplateByID(ctx, payload.TemplateID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Edition(ctx, template.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.UpdateCertificationTemplate(ctx, sqlc.UpdateCertificationTemplateParams{
		ID:          payload.TemplateID,
		Kind:        payload.Kind,
		Name:        payload.Name,
		Description: payload.Description,
		DesignData:  design,
	})
}

func (o *Operations) DeleteCertificationTemplate(ctx context.Context, templateID uuid.UUID) error {
	template, err := o.DB.GetCertificationTemplateByID(ctx, templateID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Edition(ctx, template.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	err = o.DB.DeleteCertificationTemplate(ctx, templateID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.CertTemplate(templateID), cachetags.CertTemplateLinks(templateID), cachetags.EditionCertTemplates(template.EditionID))
	return nil
}

// EmitProgramCertifications enqueues the idempotent cert grant job for a program's
// participants (admin/owner only).
func (o *Operations) EmitProgramCertifications(ctx context.Context, programID uuid.UUID) (*models.ProgramCertEmissionResult, error) {
	program, err := o.DB.GetProgramByID(ctx, programID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Edition(ctx, program.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	err = o.Jobs.Enqueue(ctx, jobs.GrantCertsForOccurrenceArgs{
		EditionID: program.EditionID,
		ProgramID: program.ID,
	})
	if err != nil {
		return nil, err
	}
	return &models.ProgramCertEmissionResult{ProgramID: programID, Queued: true}, nil
}

func (o *Operations) GetCertification(ctx context.Context, caller *idx.Identity, certID uuid.UUID) (*models.Certification, error) {
	cert, err := o.DB.GetCertificationByID(ctx, certID)
	if err != nil {
		return nil, err
	}

	if cert.UserID == caller.Sub.ID {
		return cert, nil
	}

	_, err = o.Authz.Edition(ctx, cert.EditionID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}

	return cert, nil
}

func (o *Operations) GetCertificationTemplate(ctx context.Context, templateID uuid.UUID) (*models.CertificationTemplate, error) {
	return o.DB.GetCertificationTemplateByID(ctx, templateID)
}

func (o *Operations) InvalidateCertification(ctx context.Context, certID uuid.UUID, reason *string) error {
	cert, err := o.DB.GetCertificationByID(ctx, certID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Edition(ctx, cert.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	return o.DB.InvalidateCertification(ctx, sqlc.InvalidateCertificationParams{ID: certID, InvalidReason: reason})
}

func (o *Operations) LinkCertificationTemplate(ctx context.Context, templateID, programID uuid.UUID) error {
	template, err := o.DB.GetCertificationTemplateByID(ctx, templateID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Edition(ctx, template.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	return o.DB.CreateCertificationTemplateProgram(ctx, sqlc.CreateCertificationTemplateProgramParams{TemplateID: templateID, ProgramID: programID})
}

func (o *Operations) ListCertificationTemplateLinks(ctx context.Context, templateID uuid.UUID) ([]models.CertificationTemplateProgram, error) {
	links, err := o.DB.ListCertificationTemplateProgramsByTemplate(ctx, templateID)
	if err != nil {
		return nil, err
	}
	tags := make([]string, 0, 2+len(links))
	tags = append(tags, cachetags.CertTemplateLinks(templateID), cachetags.CertTemplate(templateID))
	for _, link := range links {
		tags = append(tags, cachetags.Program(link.ProgramID))
	}
	httpcache.Tag(ctx, tags...)
	return links, nil
}

func (o *Operations) ListEditionCertifications(ctx context.Context, editionID uuid.UUID) ([]models.Certification, error) {
	_, err := o.Authz.Edition(ctx, editionID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}

	return o.DB.ListCertificationsByEdition(ctx, editionID)
}

func (o *Operations) ListCertificationEmissionErrors(ctx context.Context, editionID uuid.UUID) ([]models.CertEmissionError, error) {
	_, err := o.Authz.Edition(ctx, editionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.DB.ListCertEmissionErrorsByEdition(ctx, editionID)
}

func (o *Operations) ListCertificationTemplates(ctx context.Context, editionID uuid.UUID) ([]models.CertificationTemplate, error) {
	return o.DB.ListCertificationTemplatesByEdition(ctx, editionID)
}

func (o *Operations) UnlinkCertificationTemplate(ctx context.Context, templateID, programID uuid.UUID) error {
	template, err := o.DB.GetCertificationTemplateByID(ctx, templateID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Edition(ctx, template.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	return o.DB.DeleteCertificationTemplatePrograms(ctx, sqlc.DeleteCertificationTemplateProgramsParams{TemplateID: templateID, ProgramID: programID})
}

func (o *Operations) ListMyCertifications(ctx context.Context, caller *idx.Identity) ([]models.Certification, error) {
	return o.DB.ListCertificationsByUser(ctx, caller.Sub.ID)
}

func (o *Operations) VerifyCertification(ctx context.Context, hash string) (*models.VerifyCertResponse, error) {
	cert, err := o.DB.GetCertificationByHash(ctx, hash)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.Certification(cert.ID))
	return &models.VerifyCertResponse{
		Valid:      cert.Valid,
		TemplateID: cert.TemplateID,
		Cert:       cert,
	}, nil
}
