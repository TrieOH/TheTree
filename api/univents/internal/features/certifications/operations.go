package certifications

import (
	"context"
	"encoding/json"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/cachetags"
	"univents/internal/features/certifications/jobs"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/httpcache"
	libjobs "github.com/TrieOH/ts/kit/jobs"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Jobs interface {
	Enqueue(ctx context.Context, job libjobs.Job) error
}

type Deps struct {
	Events   ports.EventRepo
	Editions ports.EditionRepo
	Certs    ports.CertificationRepo
	Programs ports.ProgramRepo
	Email    *email.Client
	Jobs     Jobs
	Authz    *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) CreateTemplate(ctx context.Context, input models.CreateCertificationTemplateInput) (*models.CertificationTemplate, error) {
	edition, err := o.Editions.GetByID(ctx, input.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.Certs.CreateTemplate(ctx, input)
}

func (o *Operations) DeleteCertificationTemplate(ctx context.Context, templateID uuid.UUID) error {
	template, err := o.Certs.GetTemplateByID(ctx, templateID)
	if err != nil {
		return err
	}

	edition, err := o.Editions.GetByID(ctx, template.EditionID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	err = o.Certs.DeleteTemplate(ctx, templateID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.CertTemplate(templateID), cachetags.CertTemplateLinks(templateID), cachetags.EditionCertTemplates(template.EditionID))
	return nil
}

// EmitCertsForProgram enqueues the idempotent cert grant job for a program's
// participants (admin/owner only).
func (o *Operations) EmitCertsForProgram(ctx context.Context, programID uuid.UUID) error {
	program, err := o.Programs.GetByID(ctx, programID)
	if err != nil {
		return err
	}

	edition, err := o.Editions.GetByID(ctx, program.EditionID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	return o.Jobs.Enqueue(ctx, jobs.GrantCertsForOccurrenceArgs{
		EditionID: program.EditionID,
		ProgramID: program.ID,
	})
}

func (o *Operations) GetCertByHash(ctx context.Context, hash string) (*models.Certification, error) {
	return o.Certs.GetByHash(ctx, hash)
}

func (o *Operations) GetCertification(ctx context.Context, certID uuid.UUID) (*models.Certification, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	cert, err := o.Certs.GetByID(ctx, certID)
	if err != nil {
		return nil, err
	}

	if cert.UserID == ident.Sub.ID {
		return cert, nil
	}

	edition, err := o.Editions.GetByID(ctx, cert.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}

	return cert, nil
}

func (o *Operations) GetCertificationTemplate(ctx context.Context, templateID uuid.UUID) (*models.CertificationTemplate, error) {
	tpl, err := o.Certs.GetTemplateByID(ctx, templateID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.CertTemplate(tpl.ID), cachetags.EditionCertTemplates(tpl.EditionID))
	return tpl, nil
}

func (o *Operations) InvalidateCertification(ctx context.Context, certID uuid.UUID, reason *string) error {
	cert, err := o.Certs.GetByID(ctx, certID)
	if err != nil {
		return err
	}

	edition, err := o.Editions.GetByID(ctx, cert.EditionID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	err = o.Certs.Invalidate(ctx, certID, reason)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.Certification(certID))
	return nil
}

func (o *Operations) LinkCertificationTemplate(ctx context.Context, templateID, programID uuid.UUID) error {
	template, err := o.Certs.GetTemplateByID(ctx, templateID)
	if err != nil {
		return err
	}

	edition, err := o.Editions.GetByID(ctx, template.EditionID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	err = o.Certs.LinkCertTemplate(ctx, templateID, programID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.CertTemplateLinks(templateID))
	return nil
}

func (o *Operations) ListCertificationTemplateLinks(ctx context.Context, templateID uuid.UUID) ([]models.CertificationTemplateProgram, error) {
	links, err := o.Certs.ListCertTemplateLinks(ctx, templateID)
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
	edition, err := o.Editions.GetByID(ctx, editionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}

	return o.Certs.ListByEdition(ctx, editionID)
}

func (o *Operations) ListCertsByUser(ctx context.Context, userID uuid.UUID) ([]models.Certification, error) {
	return o.Certs.ListByUser(ctx, userID)
}

func (o *Operations) ListCertificationEmissionErrors(ctx context.Context, editionID uuid.UUID) ([]models.CertEmissionError, error) {
	edition, err := o.Editions.GetByID(ctx, editionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.Certs.ListEmissionErrorsByEdition(ctx, editionID)
}

func (o *Operations) ListCertificationTemplates(ctx context.Context, editionID uuid.UUID) ([]models.CertificationTemplate, error) {
	templates, err := o.Certs.ListTemplates(ctx, editionID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.EditionCertTemplates(editionID))
	return templates, nil
}

func (o *Operations) UnlinkCertificationTemplate(ctx context.Context, templateID, programID uuid.UUID) error {
	template, err := o.Certs.GetTemplateByID(ctx, templateID)
	if err != nil {
		return err
	}

	edition, err := o.Editions.GetByID(ctx, template.EditionID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	err = o.Certs.UnlinkCertTemplate(ctx, templateID, programID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.CertTemplateLinks(templateID))
	return nil
}

func (o *Operations) UpdateTemplate(ctx context.Context, input models.UpdateCertificationTemplateInput) (*models.CertificationTemplate, error) {
	template, err := o.Certs.GetTemplateByID(ctx, input.TemplateID)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, template.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.Certs.UpdateTemplate(ctx, input)
}

func (o *Operations) CreateCertificationTemplate(ctx context.Context, req models.CreateCertificationTemplateRequest) (*models.CertificationTemplate, error) {
	design, err := json.Marshal(req.DesignData)
	if err != nil {
		return nil, errs.ErrInvalidDesignData
	}
	tpl, err := o.CreateTemplate(ctx, models.CreateCertificationTemplateInput{
		EditionID:   req.EditionID,
		Kind:        req.Kind,
		Name:        req.Name,
		Description: req.Description,
		DesignData:  design,
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.EditionCertTemplates(tpl.EditionID))
	return tpl, nil
}

func (o *Operations) UpdateCertificationTemplate(ctx context.Context, req models.UpdateCertificationTemplateRequest) (*models.CertificationTemplate, error) {
	design, err := json.Marshal(req.DesignData)
	if err != nil {
		return nil, errs.ErrInvalidDesignData
	}
	tpl, err := o.UpdateTemplate(ctx, models.UpdateCertificationTemplateInput{
		TemplateID:  req.TemplateID,
		Kind:        req.Kind,
		Name:        req.Name,
		Description: req.Description,
		DesignData:  design,
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.CertTemplate(tpl.ID), cachetags.EditionCertTemplates(tpl.EditionID))
	return tpl, nil
}

func (o *Operations) EmitProgramCertifications(ctx context.Context, programID uuid.UUID) (*models.ProgramCertEmissionResult, error) {
	err := o.EmitCertsForProgram(ctx, programID)
	if err != nil {
		return nil, err
	}
	return &models.ProgramCertEmissionResult{ProgramID: programID, Queued: true}, nil
}

func (o *Operations) ListMyCertifications(ctx context.Context) ([]models.Certification, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return o.ListCertsByUser(ctx, ident.Sub.ID)
}

func (o *Operations) VerifyCertification(ctx context.Context, hash string) (*models.VerifyCertResponse, error) {
	cert, err := o.GetCertByHash(ctx, hash)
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
