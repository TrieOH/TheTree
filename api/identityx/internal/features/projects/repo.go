package projects

import (
	"IdentityX/errs"
	"IdentityX/internal/domains"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/taxid"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/jackc/pgx/v5"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var (
	_ ports.ProjectRepo          = (*Repo)(nil)
	_ ports.ProjectDirectoryRepo = (*Repo)(nil)
	_ ports.ProjectDomainRepo    = (*Repo)(nil)
	_ ports.ProjectContactRepo   = (*Repo)(nil)
)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrProjectNotFound),
	}
}

// db is the queries handle, on the context's transaction when it carries one.
func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func derefUUID(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil()
	}
	return *id
}

func mapProject(src sqlc.Project) models.Project {
	return models.Project{
		ID:             src.ID,
		OrganizationID: src.OrganizationID,
		OwnerID:        derefUUID(src.OwnerID),
		Name:           src.Name,
		Description:    src.Description,
		LogoURL:        src.LogoUrl,
		SupportEmail:   src.SupportEmail,
		ShowOnProfile:  src.ShowOnProfile,

		SupportEmailConfirmedAt: src.SupportEmailConfirmedAt,
		DataProtectionContact:   dataProtectionContact(src.DataProtectionName, src.DataProtectionEmail),

		Domain:              src.Domain,
		BrandSlug:           src.BrandSlug,
		DomainVerifiedAt:    src.DomainVerifiedAt,
		DomainToken:         src.DomainToken,
		DomainCheckedAt:     src.DomainCheckedAt,
		DomainCheckFailedAt: src.DomainCheckFailedAt,
		DomainRecord:        domainRecord(src.Domain, src.DomainToken),
		Metadata:            src.Metadata,
		CreatedAt:           src.CreatedAt,
		DeactivatedAt:       src.DeactivatedAt,
		DeletedAt:           src.DeletedAt,
	}
}

func dataProtectionContact(name, email *string) *models.DataProtectionContact {
	if name == nil || email == nil {
		return nil
	}
	return &models.DataProtectionContact{Name: *name, Email: *email}
}

func domainRecord(domain, token *string) *models.DomainRecord {
	if domain == nil || token == nil {
		return nil
	}
	r := domains.ChallengeRecord(*domain, *token)
	return &r
}

func mapProjectMember(src sqlc.ProjectMember) models.ProjectMember {
	return models.ProjectMember{
		ProjectID: src.ProjectID,
		ActorID:   src.ActorID,
		Role:      models.ProjectRole(src.Role),
		Metadata:  src.Metadata,
		JoinedAt:  src.JoinedAt,
	}
}

func mapEnrichedProjectMember(projectID, actorID uuid.UUID, role string, metadata json.RawMessage, joinedAt time.Time, email, handle, pfpURL *string) models.ProjectMember {
	return models.ProjectMember{
		ProjectID: projectID,
		ActorID:   actorID,
		Role:      models.ProjectRole(role),
		Metadata:  metadata,
		JoinedAt:  joinedAt,
		Email:     email,
		Handle:    handle,
		PfpURL:    pfpURL,
	}
}

func mapListProjectMemberRow(src sqlc.ListProjectMembersRow) models.ProjectMember {
	return mapEnrichedProjectMember(src.ProjectID, src.ActorID, src.Role, src.Metadata, src.JoinedAt, src.Email, src.Handle, src.PfpUrl)
}

func mapUpdateProjectMemberRoleRow(src sqlc.UpdateProjectMemberRoleRow) models.ProjectMember {
	return mapEnrichedProjectMember(src.ProjectID, src.ActorID, src.Role, src.Metadata, src.JoinedAt, src.Email, src.Handle, src.PfpUrl)
}

func (repo *Repo) AddMember(ctx context.Context, toCreate models.ProjectMember) error {
	err := repo.db(ctx).AddProjectMember(ctx, sqlc.AddProjectMemberParams{
		ProjectID: toCreate.ProjectID,
		ActorID:   toCreate.ActorID,
		Role:      string(toCreate.Role),
		Metadata:  toCreate.Metadata,
	})
	return repo.dbe(err)
}

func (repo *Repo) UpsertMemberRole(ctx context.Context, toUpsert models.ProjectMember) error {
	meta := toUpsert.Metadata
	if len(meta) == 0 {
		meta = json.RawMessage("{}")
	}
	err := repo.db(ctx).UpsertProjectMemberRole(ctx, sqlc.UpsertProjectMemberRoleParams{
		ProjectID: toUpsert.ProjectID,
		ActorID:   toUpsert.ActorID,
		Role:      string(toUpsert.Role),
		Metadata:  meta,
	})
	return repo.dbe(err)
}

func (repo *Repo) UpdateMemberRole(ctx context.Context, actorID, projectID uuid.UUID, role models.ProjectRole) (*models.ProjectMember, error) {
	row, err := repo.db(ctx).UpdateProjectMemberRole(ctx, sqlc.UpdateProjectMemberRoleParams{
		Role:      string(role),
		ProjectID: projectID,
		ActorID:   actorID,
	})
	return database.One(row, err, repo.dbe, mapUpdateProjectMemberRoleRow)
}

func (repo *Repo) Create(ctx context.Context, project models.Project) (*models.Project, error) {
	ownerID := project.OwnerID
	row, err := repo.db(ctx).CreateProject(ctx, sqlc.CreateProjectParams{
		OrganizationID: project.OrganizationID,
		OwnerID:        &ownerID,
		Name:           project.Name,
		Description:    project.Description,
		SupportEmail:   project.SupportEmail,
		LogoUrl:        project.LogoURL,
		Domain:         project.Domain,
		DomainToken:    project.DomainToken,
		BrandSlug:      project.BrandSlug,
		Metadata:       project.Metadata,
	})
	return database.One(row, err, repo.dbe, mapProject)
}

func (repo *Repo) GetByID(ctx context.Context, id uuid.UUID) (*models.Project, error) {
	sqlcProject, err := repo.db(ctx).GetProjectByID(ctx, id)
	return database.One(sqlcProject, err, repo.dbe, mapProject)
}

func (repo *Repo) Update(ctx context.Context, in models.UpdateProjectInput) (*models.Project, error) {
	row, err := repo.db(ctx).UpdateProject(ctx, sqlc.UpdateProjectParams{
		ID:            in.ProjectID,
		Name:          in.Name,
		LogoUrl:       in.LogoURL,
		Description:   in.Description,
		SupportEmail:  in.SupportEmail,
		ShowOnProfile: in.ShowOnProfile,
	})
	return database.One(row, err, repo.dbe, mapProject)
}

func (repo *Repo) GetMember(ctx context.Context, actorID, projectID uuid.UUID) (*models.ProjectMember, error) {
	sqlcMember, err := repo.db(ctx).GetProjectMemberByID(ctx, sqlc.GetProjectMemberByIDParams{
		ActorID:   actorID,
		ProjectID: projectID,
	})
	return database.One(sqlcMember, err, repo.dbe, mapProjectMember)
}

func (repo *Repo) GetRole(ctx context.Context, actorID, projectID uuid.UUID) (models.ProjectRole, error) {
	member, err := repo.GetMember(ctx, actorID, projectID)
	if err != nil {
		return "", err
	}
	return member.Role, nil
}

// ListAll returns every project — the Key-lifecycle module crosses it so
// EnsureAll can provision every scope (platform + each project).
func (repo *Repo) ListAll(ctx context.Context) ([]models.Project, error) {
	rows, err := repo.db(ctx).ListProjects(ctx)
	if err != nil {
		return nil, repo.dbe(err)
	}
	out := make([]models.Project, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapProject(row))
	}
	return out, nil
}

func (repo *Repo) ListByOrganization(ctx context.Context, orgID uuid.UUID) ([]models.Project, error) {
	sqlcProjects, err := repo.db(ctx).ListProjectsByOrganizationID(ctx, &orgID)
	return database.Many(sqlcProjects, err, repo.dbe, mapProject)
}

func (repo *Repo) ListJoined(ctx context.Context, userID uuid.UUID) ([]models.Project, error) {
	sqlcProjects, err := repo.db(ctx).ListJoinedProjects(ctx, userID)
	return database.Many(sqlcProjects, err, repo.dbe, mapProject)
}

func (repo *Repo) ListMembers(ctx context.Context, projectID uuid.UUID) ([]models.ProjectMember, error) {
	sqlcMembers, err := repo.db(ctx).ListProjectMembers(ctx, projectID)
	return database.Many(sqlcMembers, err, repo.dbe, mapListProjectMemberRow)
}

func (repo *Repo) ListOwned(ctx context.Context, userID uuid.UUID) ([]models.Project, error) {
	sqlcProjects, err := repo.db(ctx).ListOwnedProjects(ctx, &userID)
	return database.Many(sqlcProjects, err, repo.dbe, mapProject)
}

func (repo *Repo) RemoveMember(ctx context.Context, actorID, projectID uuid.UUID) error {
	err := repo.db(ctx).RemoveProjectMember(ctx, sqlc.RemoveProjectMemberParams{
		ActorID:   actorID,
		ProjectID: projectID,
	})
	return repo.dbe(err)
}

func (repo *Repo) RemoveMembersInOrganization(ctx context.Context, projectID, orgID uuid.UUID) error {
	err := repo.db(ctx).RemoveProjectMembersInOrganization(ctx, sqlc.RemoveProjectMembersInOrganizationParams{
		ProjectID:      projectID,
		OrganizationID: orgID,
	})
	return repo.dbe(err)
}

func (repo *Repo) Transfer(ctx context.Context, projectID uuid.UUID, organizationID *uuid.UUID, ownerID uuid.UUID) (*models.Project, error) {
	row, err := repo.db(ctx).TransferProject(ctx, sqlc.TransferProjectParams{
		OrganizationID: organizationID,
		OwnerID:        &ownerID,
		ID:             projectID,
	})
	return database.One(row, err, repo.dbe, mapProject)
}

func (repo *Repo) SoftDelete(ctx context.Context, projectID uuid.UUID) error {
	q := repo.db(ctx)
	err := q.SoftDeleteProject(ctx, projectID)
	if err != nil {
		return repo.dbe(err)
	}
	err = q.DeleteProjectLegalIdentity(ctx, projectID)
	if err != nil {
		return repo.dbe(err)
	}
	err = q.RevokePendingProjectInvitations(ctx, &projectID)
	return repo.dbe(err)
}

func mapLegalIdentity(src sqlc.ProjectLegalIdentity) models.StoredLegalIdentity {
	return models.StoredLegalIdentity{
		ProjectID: src.ProjectID, LegalName: src.LegalName, TaxIDType: taxid.Type(src.TaxIDType),
		EncryptedTaxID: src.EncryptedTaxID, UpdatedAt: src.UpdatedAt,
	}
}

func (repo *Repo) LegalIdentity(ctx context.Context, projectID uuid.UUID) (*models.StoredLegalIdentity, error) {
	row, err := repo.db(ctx).GetProjectLegalIdentity(ctx, projectID)
	return database.One(row, err, database.NewErrorHandler(errs.ErrLegalIdentityNotFound), mapLegalIdentity)
}

func (repo *Repo) SetLegalIdentity(ctx context.Context, identity models.StoredLegalIdentity) (*models.StoredLegalIdentity, error) {
	row, err := repo.db(ctx).SetProjectLegalIdentity(ctx, sqlc.SetProjectLegalIdentityParams{
		ProjectID: identity.ProjectID, LegalName: identity.LegalName, TaxIDType: string(identity.TaxIDType),
		EncryptedTaxID: identity.EncryptedTaxID,
	})
	return database.One(row, err, repo.dbe, mapLegalIdentity)
}

func (repo *Repo) DeleteLegalIdentity(ctx context.Context, projectID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).DeleteProjectLegalIdentity(ctx, projectID))
}

func mapListed(src sqlc.ListListedProjectsRow) models.ListedProject {
	out := models.ListedProject{ID: src.ID, Name: src.Name, Description: src.Description, LogoURL: src.LogoUrl, Verified: src.Verified}
	if src.Domain != "" {
		out.Domain = &src.Domain
	}
	return out
}

// likeEscaper keeps what a person searches for from being a pattern.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (repo *Repo) ListListed(ctx context.Context, q string, before *uuid.UUID, limit int) ([]models.ListedProject, error) {
	rows, err := repo.db(ctx).ListListedProjects(ctx, sqlc.ListListedProjectsParams{
		Pattern: "%" + likeEscaper.Replace(q) + "%", Before: before, Lim: limit,
	})
	return database.Many(rows, err, repo.dbe, mapListed)
}

func (repo *Repo) GetListed(ctx context.Context, id uuid.UUID) (*models.ListedProjectPage, error) {
	row, err := repo.db(ctx).GetListedProject(ctx, id)
	return database.One(row, err, repo.dbe, func(src sqlc.GetListedProjectRow) models.ListedProjectPage {
		documents := "/projects/" + src.ID.String() + "/legal-documents/"
		page := models.ListedProjectPage{ListedProject: mapListed(sqlc.ListListedProjectsRow{
			ID: src.ID, Name: src.Name, Description: src.Description, LogoUrl: src.LogoUrl, Domain: src.Domain, Verified: src.Verified,
		})}
		if src.HasTerms {
			page.TermsPath = new(documents + string(models.LegalTerms))
		}
		if src.HasPrivacyPolicy {
			page.PrivacyPolicyPath = new(documents + string(models.LegalPrivacyPolicy))
		}
		return page
	})
}

func (repo *Repo) DeactivatePersonalByOwner(ctx context.Context, ownerID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).DeactivatePersonalProjectsByOwner(ctx, &ownerID))
}

func (repo *Repo) ReactivatePersonalByOwner(ctx context.Context, ownerID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).ReactivatePersonalProjectsByOwner(ctx, &ownerID))
}

func (repo *Repo) SetDomain(ctx context.Context, id uuid.UUID, domain, token *string) (*models.Project, error) {
	row, err := repo.db(ctx).SetProjectDomain(ctx, sqlc.SetProjectDomainParams{ID: id, Domain: domain, DomainToken: token})
	return database.One(row, err, repo.dbe, mapProject)
}

func (repo *Repo) GetVerifiedDomainHolder(ctx context.Context, domain string) (*models.Project, error) {
	row, err := repo.db(ctx).GetVerifiedDomainHolder(ctx, &domain)
	return database.One(row, err, repo.dbe, mapProject)
}

func (repo *Repo) MarkDomainVerified(ctx context.Context, id uuid.UUID, domain string, now time.Time) (*models.Project, error) {
	row, err := repo.db(ctx).MarkProjectDomainVerified(ctx, sqlc.MarkProjectDomainVerifiedParams{ID: id, Domain: &domain, Now: &now})
	return database.One(row, err, repo.dbe, mapProject)
}

func (repo *Repo) UnverifyDomain(ctx context.Context, id uuid.UUID) error {
	return repo.dbe(repo.db(ctx).UnverifyProjectDomain(ctx, id))
}

func (repo *Repo) ListVerifiedDomains(ctx context.Context) ([]models.Project, error) {
	rows, err := repo.db(ctx).ListVerifiedProjectDomains(ctx)
	return database.Many(rows, err, repo.dbe, mapProject)
}

func (repo *Repo) RecordDomainCheck(ctx context.Context, id uuid.UUID, checkedAt time.Time, failedAt *time.Time) error {
	return repo.dbe(repo.db(ctx).RecordProjectDomainCheck(ctx, sqlc.RecordProjectDomainCheckParams{
		ID: id, CheckedAt: &checkedAt, CheckFailedAt: failedAt,
	}))
}

func (repo *Repo) ConfirmSupportEmail(ctx context.Context, projectID uuid.UUID, email string) (bool, error) {
	n, err := repo.db(ctx).ConfirmSupportEmail(ctx, sqlc.ConfirmSupportEmailParams{ProjectID: projectID, Email: email})
	return n > 0, repo.dbe(err)
}

func (repo *Repo) SetDataProtectionContact(ctx context.Context, projectID uuid.UUID, contact *models.DataProtectionContact) (*models.Project, error) {
	in := sqlc.SetDataProtectionContactParams{ProjectID: projectID}
	if contact != nil {
		in.Name, in.Email = &contact.Name, &contact.Email
	}
	row, err := repo.db(ctx).SetDataProtectionContact(ctx, in)
	return database.One(row, err, repo.dbe, mapProject)
}

func (repo *Repo) PublicDataProtectionContact(ctx context.Context, projectID uuid.UUID) (*models.DataProtectionContact, error) {
	row, err := repo.db(ctx).GetPublicDataProtectionContact(ctx, projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // no contact is an answer here
	}
	return database.One(row, err, repo.dbe, func(src sqlc.GetPublicDataProtectionContactRow) models.DataProtectionContact {
		return models.DataProtectionContact(src)
	})
}
