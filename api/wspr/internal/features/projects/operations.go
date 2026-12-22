// Package projects is the projects feature: projects and their environments.
package projects

import (
	"context"

	"wspr/internal/authz"
	"wspr/internal/names"
	"wspr/models"
	"wspr/ports"
)

type Deps struct {
	Projects ports.ProjectRepo
	Authz    *authz.Authz
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListProjects(ctx context.Context) ([]models.Project, error) {
	c, err := authz.CallerFrom(ctx)
	if err != nil {
		return nil, err
	}
	return o.Projects.List(ctx, c.OwnerID)
}

func (o *Operations) CreateProject(ctx context.Context, body models.CreateProjectInput) (*models.Project, error) {
	c, err := authz.CallerFrom(ctx)
	if err != nil {
		return nil, err
	}
	err = names.CheckSlug(body.Slug)
	if err != nil {
		return nil, err
	}
	project, err := o.Projects.Create(ctx, c.OwnerID, body.Slug)
	if err != nil {
		return nil, err
	}
	project.Owner = c.Handle
	return project, nil
}

func (o *Operations) ListEnvironments(ctx context.Context, owner, project string) ([]models.Environment, error) {
	c, err := authz.CallerFrom(ctx)
	if err != nil {
		return nil, err
	}
	p, err := o.Authz.OwnProject(ctx, owner, project)
	if err != nil {
		return nil, err
	}
	return o.Projects.ListEnvironments(ctx, c.OwnerID, p.ID)
}

func (o *Operations) CreateEnvironment(ctx context.Context, owner, project string, body models.CreateEnvironmentInput) (*models.Environment, error) {
	p, err := o.Authz.OwnProject(ctx, owner, project)
	if err != nil {
		return nil, err
	}
	err = names.CheckSlug(body.Slug)
	if err != nil {
		return nil, err
	}
	return o.Projects.CreateEnvironment(ctx, p.ID, body.Slug)
}
