package projects

import (
	"context"

	"wspr/gen/db"
	"wspr/internal/authz"
	"wspr/internal/names"
	"wspr/models"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Authz
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListProjects(ctx context.Context, caller authz.Caller) ([]models.Project, error) {
	return o.DB.ListProjects(ctx, caller.OwnerID)
}

func (o *Operations) CreateProject(ctx context.Context, caller authz.Caller, body models.CreateProjectInput) (*models.Project, error) {
	err := names.CheckSlug(string(body.Slug))
	if err != nil {
		return nil, err
	}
	project, err := o.DB.CreateProject(ctx, db.CreateProjectParams{OwnerID: caller.OwnerID, Slug: string(body.Slug)})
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
	return o.DB.ListEnvironments(ctx, db.ListEnvironmentsParams{ProjectID: p.ID, CallerID: caller.OwnerID})
}

func (o *Operations) CreateEnvironment(ctx context.Context, caller authz.Caller, owner, project string, body models.CreateEnvironmentInput) (*models.Environment, error) {
	p, err := o.Authz.OwnProject(ctx, caller, owner, project)
	if err != nil {
		return nil, err
	}
	err = names.CheckSlug(string(body.Slug))
	if err != nil {
		return nil, err
	}
	return o.DB.CreateEnvironment(ctx, db.CreateEnvironmentParams{ProjectID: p.ID, Slug: string(body.Slug)})
}
