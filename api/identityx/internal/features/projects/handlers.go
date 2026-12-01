package projects

import (
	"context"

	"IdentityX/internal/openapi"
	"IdentityX/models"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) AddProjectMember(ctx context.Context, req openapi.AddProjectMemberRequestObject) (openapi.AddProjectMemberResponseObject, error) {
	err := h.ops.AddMember(ctx, models.AddProjectMemberInput{
		ActorEmail: req.Body.ActorEmail,
		Role:       req.Body.Role,
		ProjectID:  req.ProjectId,
	})
	if err != nil {
		return nil, err
	}
	return openapi.AddProjectMember201Response{}, nil
}

func (h *Handlers) CreateProject(ctx context.Context, req openapi.CreateProjectRequestObject) (openapi.CreateProjectResponseObject, error) {
	project, err := h.ops.Create(ctx, models.CreateProjectInput{
		Name:      req.Body.Name,
		Domain:    req.Body.Domain,
		BrandSlug: req.Body.BrandSlug,
	})
	if err != nil {
		return nil, err
	}
	return openapi.CreateProject201JSONResponse(*project), nil
}

func (h *Handlers) ListProjectMembers(ctx context.Context, req openapi.ListProjectMembersRequestObject) (openapi.ListProjectMembersResponseObject, error) {
	members, err := h.ops.ListMembers(ctx, req.ProjectId)
	if err != nil {
		return nil, err
	}
	return openapi.ListProjectMembers200JSONResponse{Items: members}, nil
}

func (h *Handlers) ListProjects(ctx context.Context, _ openapi.ListProjectsRequestObject) (openapi.ListProjectsResponseObject, error) {
	projects, err := h.ops.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	return openapi.ListProjects200JSONResponse{Items: projects}, nil
}

func (h *Handlers) RemoveProjectMember(ctx context.Context, req openapi.RemoveProjectMemberRequestObject) (openapi.RemoveProjectMemberResponseObject, error) {
	err := h.ops.RemoveMember(ctx, models.RemoveProjectMemberInput{
		ActorEmail: req.Body.ActorEmail,
		ProjectID:  req.ProjectId,
	})
	if err != nil {
		return nil, err
	}
	return openapi.RemoveProjectMember204Response{}, nil
}

func (h *Handlers) SetProjectDomain(ctx context.Context, req openapi.SetProjectDomainRequestObject) (openapi.SetProjectDomainResponseObject, error) {
	project, err := h.ops.SetDomain(ctx, req.ProjectId, req.Body.Domain)
	if err != nil {
		return nil, err
	}
	return openapi.SetProjectDomain200JSONResponse(*project), nil
}

func (h *Handlers) RemoveProjectDomain(ctx context.Context, req openapi.RemoveProjectDomainRequestObject) (openapi.RemoveProjectDomainResponseObject, error) {
	err := h.ops.RemoveDomain(ctx, req.ProjectId)
	if err != nil {
		return nil, err
	}
	return openapi.RemoveProjectDomain204Response{}, nil
}

func (h *Handlers) VerifyProjectDomain(ctx context.Context, req openapi.VerifyProjectDomainRequestObject) (openapi.VerifyProjectDomainResponseObject, error) {
	project, err := h.ops.VerifyDomain(ctx, req.ProjectId)
	if err != nil {
		return nil, err
	}
	return openapi.VerifyProjectDomain200JSONResponse(*project), nil
}
