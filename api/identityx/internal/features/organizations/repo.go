package organizations

import (
	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"encoding/json"
	"errors"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.OrganizationRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrOrganizationNotFound),
	}
}

// db is the queries handle, on the context's transaction when it carries one.
func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func buildOrganization(id, ownerID uuid.UUID, name string, slug, pfpURL *string, visibility string, metadata *json.RawMessage, createdAt time.Time, deletedAt *time.Time) models.Organization {
	var slugVal string
	if slug != nil {
		slugVal = *slug
	}
	return models.Organization{
		ID:         id,
		OwnerID:    ownerID,
		Name:       name,
		Slug:       slugVal,
		PfpURL:     pfpURL,
		Visibility: models.ProfileVisibility(visibility),
		Metadata:   metadata,
		CreatedAt:  createdAt,
		DeletedAt:  deletedAt,
	}
}

func mapGetOrganizationByIDRow(src sqlc.GetOrganizationByIDRow) models.Organization {
	return buildOrganization(src.ID, src.OwnerID, src.Name, src.Slug, src.PfpUrl, src.Visibility, src.Metadata, src.CreatedAt, src.DeletedAt)
}

func mapMyOrganizationRow(src sqlc.ListMyOrganizationsRow) models.MyOrganization {
	var slugVal string
	if src.Slug != nil {
		slugVal = *src.Slug
	}
	return models.MyOrganization{
		ID:         src.ID,
		Name:       src.Name,
		Slug:       slugVal,
		PfpURL:     src.PfpUrl,
		Visibility: models.ProfileVisibility(src.Visibility),
		Role:       models.OrganizationRole(src.Role),
	}
}

func mapOrganizationMember(src sqlc.OrgMember) models.OrganizationMember {
	return models.OrganizationMember{
		OrganizationID: src.OrganizationID,
		ActorID:        src.ActorID,
		Role:           models.OrganizationRole(src.Role),
		Metadata:       src.Metadata,
		JoinedAt:       src.JoinedAt,
	}
}

func mapHandleConflict(err error) error {
	if errors.Is(err, errs.ErrHandleTaken) {
		return errs.ErrOrgSlugTaken
	}
	var ce *database.ConstraintError
	if errors.As(err, &ce) && ce.Constraint == "uniq_profiles_handle" {
		return errs.ErrOrgSlugTaken
	}
	return err
}

func (repo *Repo) AddMember(ctx context.Context, toCreate models.OrganizationMember) error {
	err := repo.db(ctx).AddOrganizationMember(ctx, sqlc.AddOrganizationMemberParams{
		ActorID:        toCreate.ActorID,
		OrganizationID: toCreate.OrganizationID,
		Role:           string(toCreate.Role),
	})
	return repo.dbe(err)
}

func (repo *Repo) Create(ctx context.Context, toCreate models.Organization) (*models.Organization, error) {
	q := repo.db(ctx)
	sqlcOrg, err := q.CreateOrganization(ctx, sqlc.CreateOrganizationParams{
		OwnerID:  toCreate.OwnerID,
		Name:     toCreate.Name,
		Metadata: toCreate.Metadata,
	})
	if err != nil {
		return nil, repo.dbe(err)
	}

	vis := toCreate.Visibility
	if vis == "" {
		vis = models.ProfileVisibilityPrivate
	}
	profile, err := q.CreateOrganizationProfile(ctx, sqlc.CreateOrganizationProfileParams{
		OrganizationID: &sqlcOrg.ID,
		Handle:         &toCreate.Slug,
		PfpUrl:         toCreate.PfpURL,
		Visibility:     string(vis),
	})
	if err != nil {
		return nil, mapHandleConflict(repo.dbe(err))
	}

	org := buildOrganization(sqlcOrg.ID, sqlcOrg.OwnerID, sqlcOrg.Name, profile.Handle, profile.PfpUrl, profile.Visibility, sqlcOrg.Metadata, sqlcOrg.CreatedAt, sqlcOrg.DeletedAt)
	return &org, nil
}

func (repo *Repo) GetByID(ctx context.Context, id uuid.UUID) (*models.Organization, error) {
	sqlcOrg, err := repo.db(ctx).GetOrganizationByID(ctx, id)
	return database.One(sqlcOrg, err, repo.dbe, mapGetOrganizationByIDRow)
}

func (repo *Repo) Update(ctx context.Context, in models.UpdateOrganizationInput) (*models.Organization, error) {
	q := repo.db(ctx)
	if in.Name != nil {
		err := q.UpdateOrganizationName(ctx, sqlc.UpdateOrganizationNameParams{
			ID:   in.OrganizationID,
			Name: in.Name,
		})
		if err != nil {
			return nil, repo.dbe(err)
		}
	}

	if in.Slug != nil || in.Visibility != nil || in.PfpURL != nil {
		var vis *string
		if in.Visibility != nil {
			s := string(*in.Visibility)
			vis = &s
		}
		err := q.UpdateOrganizationProfileMeta(ctx, sqlc.UpdateOrganizationProfileMetaParams{
			OrganizationID: &in.OrganizationID,
			Handle:         in.Slug,
			Visibility:     vis,
			PfpUrl:         in.PfpURL,
		})
		if err != nil {
			return nil, mapHandleConflict(repo.dbe(err))
		}
	}

	return repo.GetByID(ctx, in.OrganizationID)
}

func (repo *Repo) ListMine(ctx context.Context, actorID uuid.UUID) ([]models.MyOrganization, error) {
	rows, err := repo.db(ctx).ListMyOrganizations(ctx, actorID)
	return database.Many(rows, err, repo.dbe, mapMyOrganizationRow)
}

func (repo *Repo) GetMember(ctx context.Context, actorID, orgID uuid.UUID) (*models.OrganizationMember, error) {
	sqlcMember, err := repo.db(ctx).GetOrganizationMember(ctx, sqlc.GetOrganizationMemberParams{
		ActorID:        actorID,
		OrganizationID: orgID,
	})
	return database.One(sqlcMember, err, repo.dbe, mapOrganizationMember)
}

func (repo *Repo) GetRole(ctx context.Context, actorID, orgID uuid.UUID) (models.OrganizationRole, error) {
	member, err := repo.GetMember(ctx, actorID, orgID)
	if err != nil {
		return "", err
	}
	return member.Role, nil
}

func (repo *Repo) ListMembers(ctx context.Context, orgID uuid.UUID) ([]models.OrganizationMember, error) {
	sqlcMembers, err := repo.db(ctx).ListOrganizationMembers(ctx, orgID)
	return database.Many(sqlcMembers, err, repo.dbe, mapOrganizationMember)
}

func (repo *Repo) RemoveMember(ctx context.Context, actorID, orgID uuid.UUID) error {
	err := repo.db(ctx).RemoveOrganizationMember(ctx, sqlc.RemoveOrganizationMemberParams{
		ActorID:        actorID,
		OrganizationID: orgID,
	})
	return repo.dbe(err)
}
