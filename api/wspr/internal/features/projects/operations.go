// Package projects is the projects feature: its operations and repo.
package projects

import (
	"context"
	"errors"
	"wspr/errs"
	"wspr/internal/authz"
	"wspr/internal/sqlc"
	"wspr/models"
	"wspr/ports"

	"github.com/TrieOH/ts/kit/database"
	"github.com/jackc/pgx/v5"
)

type Deps struct {
	Projects ports.ProjectRepo
	Q        *sqlc.Queries
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListProjects(ctx context.Context) ([]models.Project, error) {
	return o.Projects.ListProjects(ctx)
}

func (o *Operations) CreateProject(ctx context.Context, body models.CreateProjectInput) (*models.Project, error) {
	if _, err := authz.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	row, err := o.Q.CreateProject(ctx, sqlc.CreateProjectParams{
		Slug: body.Slug,
		Name: body.Name,
	})
	if err != nil {
		return nil, database.NewErrorHandler(errs.ErrProjectNotFound)(err)
	}
	p := mapProject(row)
	return &p, nil
}

func (o *Operations) ListEnvironments(ctx context.Context, projectSlug string) ([]models.Environment, error) {
	p, err := o.Q.GetProjectBySlug(ctx, projectSlug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.ErrProjectNotFound
		}
		return nil, err
	}
	rows, err := o.Q.ListEnvironments(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	out := make([]models.Environment, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapEnvironment(r))
	}
	return out, nil
}

func (o *Operations) CreateEnvironment(ctx context.Context, projectSlug string, body models.CreateEnvironmentInput) (*models.Environment, error) {
	if _, err := authz.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	p, err := o.Q.GetProjectBySlug(ctx, projectSlug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.ErrProjectNotFound
		}
		return nil, err
	}
	row, err := o.Q.CreateEnvironment(ctx, sqlc.CreateEnvironmentParams{
		ProjectID: p.ID,
		Slug:      body.Slug,
		Name:      body.Name,
	})
	if err != nil {
		return nil, database.NewErrorHandler(errs.ErrEnvironmentNotFound)(err)
	}
	e := mapEnvironment(row)
	return &e, nil
}

func (o *Operations) ListInvites(ctx context.Context, projectSlug string, envSlug string) ([]models.Invite, error) {
	env, err := o.Q.GetEnvironmentBySlugs(ctx, sqlc.GetEnvironmentBySlugsParams{
		ProjectSlug: projectSlug,
		EnvSlug:     envSlug,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.ErrEnvironmentNotFound
		}
		return nil, err
	}
	if _, _, err := authz.RequireEnvRole(ctx, o.Q, env.ID, "manage"); err != nil {
		return nil, err
	}
	rows, err := o.Q.ListInvites(ctx, env.ID)
	if err != nil {
		return nil, err
	}
	out := make([]models.Invite, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapInvite(r))
	}
	return out, nil
}

func (o *Operations) CreateInvite(ctx context.Context, projectSlug string, envSlug string, body models.CreateInviteInput) (*models.Invite, error) {
	env, err := o.Q.GetEnvironmentBySlugs(ctx, sqlc.GetEnvironmentBySlugsParams{
		ProjectSlug: projectSlug,
		EnvSlug:     envSlug,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.ErrEnvironmentNotFound
		}
		return nil, err
	}
	caller, effRole, err := authz.RequireEnvRole(ctx, o.Q, env.ID, "manage")
	if err != nil {
		return nil, err
	}
	if !authz.CanGrant(effRole, body.Role) {
		return nil, errs.ErrRoleEscalation
	}
	row, err := o.Q.CreateInvite(ctx, sqlc.CreateInviteParams{
		EnvironmentID: env.ID,
		Email:         body.Email,
		Role:          body.Role,
		InvitedBy:     caller.Email,
	})
	if err != nil {
		return nil, err
	}
	inv := mapInvite(row)
	return &inv, nil
}

func mapEnvironment(r sqlc.Environment) models.Environment {
	return models.Environment{
		ID:        r.ID,
		ProjectID: r.ProjectID,
		Slug:      r.Slug,
		Name:      r.Name,
		Version:   r.Version,
		CreatedAt: r.CreatedAt,
	}
}

func mapInvite(r sqlc.EnvInvite) models.Invite {
	return models.Invite{
		ID:            r.ID,
		EnvironmentID: r.EnvironmentID,
		Email:         r.Email,
		Role:          r.Role,
		InvitedBy:     r.InvitedBy,
		AppliedAt:     r.AppliedAt,
		CreatedAt:     r.CreatedAt,
	}
}
