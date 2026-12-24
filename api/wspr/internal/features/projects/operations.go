package projects

import (
	"context"

	"wspr/internal/authz"
	"wspr/internal/names"
	"wspr/internal/sqlc"
	"wspr/models"

	"github.com/TrieOH/ts/kit/xslices"
)

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Authz
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListProjects(ctx context.Context, caller authz.Caller) ([]models.Project, error) {
	return o.DB.ListProjects(ctx, caller.OwnerID)
}

func (o *Operations) CreateProject(ctx context.Context, caller authz.Caller, body models.CreateProjectInput) (*models.Project, error) {
	err := names.CheckSlug(body.Slug)
	if err != nil {
		return nil, err
	}
	project, err := o.DB.CreateProject(ctx, sqlc.CreateProjectParams{OwnerID: caller.OwnerID, Slug: body.Slug})
	if err != nil {
		return nil, err
	}
	project.Owner = caller.Handle
	return project, nil
}

func (o *Operations) ListEnvironments(ctx context.Context, caller authz.Caller, owner, project string) ([]models.Environment, error) {
	p, err := o.Authz.OwnProject(ctx, caller, owner, project)
	if err != nil {
		return nil, err
	}
	envs, err := o.DB.ListEnvironments(ctx, sqlc.ListEnvironmentsParams{ProjectID: p.ID, CallerID: caller.OwnerID})
	if err != nil {
		return nil, err
	}
	return xslices.MapSlice(envs, models.Environment.Managed), nil
}

func (o *Operations) CreateEnvironment(ctx context.Context, caller authz.Caller, owner, project string, body models.CreateEnvironmentInput) (*models.Environment, error) {
	p, err := o.Authz.OwnProject(ctx, caller, owner, project)
	if err != nil {
		return nil, err
	}
	err = names.CheckSlug(body.Slug)
	if err != nil {
		return nil, err
	}
	env, err := o.DB.CreateEnvironment(ctx, sqlc.CreateEnvironmentParams{ProjectID: p.ID, Slug: body.Slug})
	if err != nil {
		return nil, err
	}
	return new(env.Managed()), nil
}
