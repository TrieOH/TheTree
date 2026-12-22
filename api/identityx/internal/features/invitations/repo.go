package invitations

import (
	"context"
	"errors"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.InvitationRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrInvitationNotFound),
	}
}

func (r *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, r.q) }

func mapInvitation(src sqlc.Invitation) models.Invitation {
	return models.Invitation{
		ID:             src.ID,
		TargetKind:     models.InvitationTargetKind(src.TargetKind),
		OrganizationID: src.OrganizationID,
		ProjectID:      src.ProjectID,
		Email:          src.Email,
		Role:           models.InvitationRole(src.Role),
		InvitedBy:      src.InvitedBy,
		Status:         models.InvitationStatus(src.Status),
		TokenHash:      src.TokenHash,
		ExpiresAt:      src.ExpiresAt,
		CreatedAt:      src.CreatedAt,
		RespondedAt:    src.RespondedAt,
		AcceptedBy:     src.AcceptedBy,
	}
}

func mapListOrgInvitationRow(src sqlc.ListOrganizationInvitationsRow) models.Invitation {
	return models.Invitation{
		ID:             src.ID,
		TargetKind:     models.InvitationTargetKind(src.TargetKind),
		OrganizationID: src.OrganizationID,
		ProjectID:      src.ProjectID,
		Email:          src.Email,
		Role:           models.InvitationRole(src.Role),
		InvitedBy:      src.InvitedBy,
		Status:         models.InvitationStatus(src.Status),
		TokenHash:      src.TokenHash,
		ExpiresAt:      src.ExpiresAt,
		CreatedAt:      src.CreatedAt,
		RespondedAt:    src.RespondedAt,
		AcceptedBy:     src.AcceptedBy,
	}
}

func mapListProjectInvitationRow(src sqlc.ListProjectInvitationsRow) models.Invitation {
	return models.Invitation{
		ID:             src.ID,
		TargetKind:     models.InvitationTargetKind(src.TargetKind),
		OrganizationID: src.OrganizationID,
		ProjectID:      src.ProjectID,
		Email:          src.Email,
		Role:           models.InvitationRole(src.Role),
		InvitedBy:      src.InvitedBy,
		Status:         models.InvitationStatus(src.Status),
		TokenHash:      src.TokenHash,
		ExpiresAt:      src.ExpiresAt,
		CreatedAt:      src.CreatedAt,
		RespondedAt:    src.RespondedAt,
		AcceptedBy:     src.AcceptedBy,
	}
}

func mapPreview(src sqlc.GetInvitationPreviewByTokenHashRow) models.InvitationPreview {
	return models.InvitationPreview{
		ID:            src.ID,
		TargetKind:    models.InvitationTargetKind(src.TargetKind),
		TargetName:    src.TargetName,
		TargetPfpURL:  src.TargetPfpUrl,
		Role:          models.InvitationRole(src.Role),
		InviterHandle: src.InviterHandle,
		InviterPfpURL: src.InviterPfpUrl,
		ExpiresAt:     src.ExpiresAt,
	}
}

func mapPendingTarget(src sqlc.ListPendingInvitationsForEmailRow) models.PendingInvitationTarget {
	return models.PendingInvitationTarget{
		ID:             src.ID,
		TargetKind:     models.InvitationTargetKind(src.TargetKind),
		OrganizationID: src.OrganizationID,
		ProjectID:      src.ProjectID,
		Email:          src.Email,
		Role:           models.InvitationRole(src.Role),
		InvitedBy:      src.InvitedBy,
		ExpiresAt:      src.ExpiresAt,
		TargetName:     src.TargetName,
		TargetPfpURL:   src.TargetPfpUrl,
	}
}

func mapTokenHashConflict(err error) error {
	ce, ok := errors.AsType[*database.ConstraintError](err)
	if ok && ce.Constraint == "uniq_invitations_token_hash" {
		return errs.ErrInvitationTokenConflict
	}
	return err
}

func mapInvitationConflict(err error) error {
	if ce, ok := errors.AsType[*database.ConstraintError](err); ok {
		switch ce.Constraint {
		case "uniq_invitations_pending_org_email", "uniq_invitations_pending_project_email":
			return errs.ErrInvitationAlreadyPending
		case "uniq_invitations_token_hash":
			return errs.ErrInvitationTokenConflict
		}
	}
	return err
}

func (r *Repo) Create(ctx context.Context, inv models.Invitation) (*models.Invitation, error) {
	row, err := r.db(ctx).CreateInvitation(ctx, sqlc.CreateInvitationParams{
		TargetKind:     string(inv.TargetKind),
		OrganizationID: inv.OrganizationID,
		ProjectID:      inv.ProjectID,
		Email:          inv.Email,
		Role:           string(inv.Role),
		InvitedBy:      inv.InvitedBy,
		TokenHash:      inv.TokenHash,
		ExpiresAt:      inv.ExpiresAt,
	})
	created, err := database.One(row, err, r.dbe, mapInvitation)
	return created, mapInvitationConflict(err)
}

func (r *Repo) GetByID(ctx context.Context, id uuid.UUID) (*models.Invitation, error) {
	row, err := r.db(ctx).GetInvitationByID(ctx, id)
	return database.One(row, err, r.dbe, mapInvitation)
}

func (r *Repo) GetByTokenHash(ctx context.Context, tokenHash string) (*models.Invitation, error) {
	row, err := r.db(ctx).GetInvitationByTokenHash(ctx, tokenHash)
	return database.One(row, err, r.dbe, mapInvitation)
}

func (r *Repo) GetPreviewByTokenHash(ctx context.Context, tokenHash string) (*models.InvitationPreview, error) {
	row, err := r.db(ctx).GetInvitationPreviewByTokenHash(ctx, tokenHash)
	return database.One(row, err, r.dbe, mapPreview)
}

func (r *Repo) ListByOrganization(ctx context.Context, organizationID uuid.UUID, status *models.InvitationStatus) ([]models.Invitation, error) {
	var st *string
	if status != nil {
		s := string(*status)
		st = &s
	}
	rows, err := r.db(ctx).ListOrganizationInvitations(ctx, sqlc.ListOrganizationInvitationsParams{
		OrganizationID: &organizationID,
		Status:         st,
	})
	return database.Many(rows, err, r.dbe, mapListOrgInvitationRow)
}

func (r *Repo) CountActivePendingByOrganization(ctx context.Context, organizationID uuid.UUID) (int, error) {
	count, err := r.db(ctx).CountActivePendingOrganizationInvitations(ctx, &organizationID)
	if err != nil {
		return 0, r.dbe(err)
	}
	return count, nil
}

func (r *Repo) ExpireStaleForOrgEmail(ctx context.Context, organizationID uuid.UUID, email string) ([]uuid.UUID, error) {
	ids, err := r.db(ctx).ExpireStaleOrgEmailInvitations(ctx, sqlc.ExpireStaleOrgEmailInvitationsParams{
		OrganizationID: &organizationID,
		Email:          email,
	})
	if err != nil {
		return nil, r.dbe(err)
	}
	return ids, nil
}

func (r *Repo) RevokeForOrganization(ctx context.Context, id, organizationID uuid.UUID) (*models.Invitation, error) {
	row, err := r.db(ctx).RevokeOrganizationInvitation(ctx, sqlc.RevokeOrganizationInvitationParams{
		ID:             id,
		OrganizationID: &organizationID,
	})
	return database.One(row, err, r.dbe, mapInvitation)
}

func (r *Repo) ResendForOrganization(ctx context.Context, id, organizationID uuid.UUID, tokenHash string, expiresAt time.Time) (*models.Invitation, error) {
	row, err := r.db(ctx).ResendOrganizationInvitation(ctx, sqlc.ResendOrganizationInvitationParams{
		TokenHash:      tokenHash,
		ExpiresAt:      expiresAt,
		ID:             id,
		OrganizationID: &organizationID,
	})
	updated, err := database.One(row, err, r.dbe, mapInvitation)
	return updated, mapTokenHashConflict(err)
}

func (r *Repo) ListByProject(ctx context.Context, projectID uuid.UUID, status *models.InvitationStatus) ([]models.Invitation, error) {
	var st *string
	if status != nil {
		s := string(*status)
		st = &s
	}
	rows, err := r.db(ctx).ListProjectInvitations(ctx, sqlc.ListProjectInvitationsParams{
		ProjectID: &projectID,
		Status:    st,
	})
	return database.Many(rows, err, r.dbe, mapListProjectInvitationRow)
}

func (r *Repo) CountActivePendingByProject(ctx context.Context, projectID uuid.UUID) (int, error) {
	count, err := r.db(ctx).CountActivePendingProjectInvitations(ctx, &projectID)
	if err != nil {
		return 0, r.dbe(err)
	}
	return count, nil
}

func (r *Repo) ExpireStaleForProjectEmail(ctx context.Context, projectID uuid.UUID, email string) ([]uuid.UUID, error) {
	ids, err := r.db(ctx).ExpireStaleProjectEmailInvitations(ctx, sqlc.ExpireStaleProjectEmailInvitationsParams{
		ProjectID: &projectID,
		Email:     email,
	})
	if err != nil {
		return nil, r.dbe(err)
	}
	return ids, nil
}

func (r *Repo) RevokeForProject(ctx context.Context, id, projectID uuid.UUID) (*models.Invitation, error) {
	row, err := r.db(ctx).RevokeProjectInvitation(ctx, sqlc.RevokeProjectInvitationParams{
		ID:        id,
		ProjectID: &projectID,
	})
	return database.One(row, err, r.dbe, mapInvitation)
}

func (r *Repo) ResendForProject(ctx context.Context, id, projectID uuid.UUID, tokenHash string, expiresAt time.Time) (*models.Invitation, error) {
	row, err := r.db(ctx).ResendProjectInvitation(ctx, sqlc.ResendProjectInvitationParams{
		TokenHash: tokenHash,
		ExpiresAt: expiresAt,
		ID:        id,
		ProjectID: &projectID,
	})
	updated, err := database.One(row, err, r.dbe, mapInvitation)
	return updated, mapTokenHashConflict(err)
}

func (r *Repo) Accept(ctx context.Context, id, acceptedBy uuid.UUID) (*models.Invitation, error) {
	row, err := r.db(ctx).AcceptInvitation(ctx, sqlc.AcceptInvitationParams{
		AcceptedBy: &acceptedBy,
		ID:         id,
	})
	return database.One(row, err, r.dbe, mapInvitation)
}

func (r *Repo) Decline(ctx context.Context, id uuid.UUID) (*models.Invitation, error) {
	row, err := r.db(ctx).DeclineInvitation(ctx, id)
	return database.One(row, err, r.dbe, mapInvitation)
}

func (r *Repo) ListPendingForEmail(ctx context.Context, email string) ([]models.PendingInvitationTarget, error) {
	rows, err := r.db(ctx).ListPendingInvitationsForEmail(ctx, email)
	return database.Many(rows, err, r.dbe, mapPendingTarget)
}

func (r *Repo) ExpirePending(ctx context.Context) ([]models.ExpiredInvitation, error) {
	rows, err := r.db(ctx).ExpirePendingInvitations(ctx)
	if err != nil {
		return nil, r.dbe(err)
	}
	out := make([]models.ExpiredInvitation, 0, len(rows))
	for _, row := range rows {
		out = append(out, models.ExpiredInvitation{
			ID:         row.ID,
			TargetKind: models.InvitationTargetKind(row.TargetKind),
		})
	}
	return out, nil
}

func (r *Repo) DeleteEnded(ctx context.Context, before time.Time) (int64, error) {
	n, err := r.db(ctx).DeleteEndedInvitations(ctx, before)
	return n, r.dbe(err)
}

func (r *Repo) RevokeSentBy(ctx context.Context, actorID uuid.UUID) ([]models.ExpiredInvitation, error) {
	rows, err := r.db(ctx).RevokeInvitationsSentBy(ctx, actorID)
	return database.Many(rows, err, r.dbe, func(src sqlc.RevokeInvitationsSentByRow) models.ExpiredInvitation {
		return models.ExpiredInvitation{ID: src.ID, TargetKind: models.InvitationTargetKind(src.TargetKind)}
	})
}
