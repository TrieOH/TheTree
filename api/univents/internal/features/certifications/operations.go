package certifications

import (
	"context"
	"encoding/json"
	"uuid"

	"univents/gen/cachetags"
	"univents/gen/db"
	"univents/gen/errs"
	"univents/gen/jobs"
	"univents/internal/rules/authz"
	"univents/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/httpcache"
)

type Deps struct {
	DB     *db.DB
	Queue  *jobs.Queue
	Email  email.Sender
	AppURL string
	// HmacSecret signs the code that verifies a certificate.
	HmacSecret string
	Authz      *authz.Service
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
	return o.DB.CreateCertificationTemplate(ctx, db.CreateCertificationTemplateParams{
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
	return o.DB.UpdateCertificationTemplate(ctx, db.UpdateCertificationTemplateParams{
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

	err = o.Queue.CertGrantOccurrence(ctx, models.ProgramCertificates{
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

	return o.DB.InvalidateCertification(ctx, db.InvalidateCertificationParams{ID: certID, InvalidReason: reason})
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

	return o.DB.CreateCertificationTemplateProgram(ctx, db.CreateCertificationTemplateProgramParams{TemplateID: templateID, ProgramID: programID})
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

	return o.DB.DeleteCertificationTemplatePrograms(ctx, db.DeleteCertificationTemplateProgramsParams{TemplateID: templateID, ProgramID: programID})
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
