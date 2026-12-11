package events

import (
	"context"

	"lib/httpcache"
	"univents/internal/cachetags"
	"univents/internal/openapi"
	"univents/models"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) DiscontinueEvent(ctx context.Context, req openapi.DiscontinueEventRequestObject) (openapi.DiscontinueEventResponseObject, error) {
	err := h.ops.Discontinue(ctx, req.EventId)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Event(req.EventId), cachetags.Events)
	return openapi.DiscontinueEvent204Response{}, nil
}

func (h *Handlers) GetEventBySlug(ctx context.Context, req openapi.GetEventBySlugRequestObject) (openapi.GetEventBySlugResponseObject, error) {
	event, err := h.ops.GetBySlug(ctx, req.EventSlug)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.Event(event.ID))
	return openapi.GetEventBySlug200JSONResponse(*event), nil
}

func (h *Handlers) ListPublicEvents(ctx context.Context, _ openapi.ListPublicEventsRequestObject) (openapi.ListPublicEventsResponseObject, error) {
	events, err := h.ops.ListPublic(ctx)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.Events)
	return openapi.ListPublicEvents200JSONResponse{Items: events}, nil
}

func (h *Handlers) PatchEvent(ctx context.Context, req openapi.PatchEventRequestObject) (openapi.PatchEventResponseObject, error) {
	event, err := h.ops.Patch(ctx, models.PatchEventInput{
		EventID:      req.EventId,
		FullName:     req.Body.FullName,
		Acronym:      req.Body.Acronym,
		Slug:         req.Body.Slug,
		Description:  req.Body.Description,
		LogoURL:      req.Body.LogoUrl,
		BannerURL:    req.Body.BannerUrl,
		ContactEmail: req.Body.ContactEmail,
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Event(event.ID), cachetags.Events)
	return openapi.PatchEvent200JSONResponse(*event), nil
}

func (h *Handlers) PublishEvent(ctx context.Context, req openapi.PublishEventRequestObject) (openapi.PublishEventResponseObject, error) {
	err := h.ops.Publish(ctx, req.EventId)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Event(req.EventId), cachetags.Events)
	return openapi.PublishEvent204Response{}, nil
}

func (h *Handlers) RemoveEventMember(ctx context.Context, req openapi.RemoveEventMemberRequestObject) (openapi.RemoveEventMemberResponseObject, error) {
	err := h.ops.RemoveMember(ctx, req.EventId, models.RemoveMemberInput{
		Email: req.Body.Email,
	})
	if err != nil {
		return nil, err
	}
	return openapi.RemoveEventMember204Response{}, nil
}
