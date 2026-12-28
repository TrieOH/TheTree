// Package authz answers if a caller may do something somewhere.
package authz

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	libauthz "github.com/TrieOH/ts/kit/authz"
)

type Service struct {
	db *db.DB
}

func New(queries *db.DB) *Service {
	return &Service{db: queries}
}

func (s *Service) Organization(ctx context.Context, id uuid.UUID, minRole models.Role) (*idx.Identity, error) {
	return s.At(ctx, models.AtOrganization(id), minRole)
}

func (s *Service) Namespace(ctx context.Context, id uuid.UUID, minRole models.Role) (*idx.Identity, error) {
	return s.At(ctx, models.AtNamespace(id), minRole)
}

func (s *Service) Group(ctx context.Context, id uuid.UUID, minRole models.Role) (*idx.Identity, error) {
	return s.At(ctx, models.AtGroup(id), minRole)
}

func (s *Service) Form(ctx context.Context, id uuid.UUID, minRole models.Role) (*idx.Identity, error) {
	return s.At(ctx, models.AtForm(id), minRole)
}

// At verifies the caller holds at least minRole in a place, there or in
// anything around it. For who has no role at all, the place doesn't exist.
func (s *Service) At(ctx context.Context, place models.Place, minRole models.Role) (*idx.Identity, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	roles, err := s.db.ListRolesAt(ctx, db.ListRolesAtParams{
		OrganizationID: place.OrganizationID, NamespaceID: place.NamespaceID, GroupID: place.GroupID, FormID: place.FormID, UserID: ident.Sub.ID,
	})
	if err != nil {
		return nil, err
	}
	var best models.Role
	for _, role := range roles {
		if role.Rank() > best.Rank() {
			best = role
		}
	}
	if best == "" {
		return nil, notFound(place)
	}
	return ident, libauthz.AtLeast(best, minRole)
}

func notFound(place models.Place) error {
	switch {
	case place.OrganizationID != nil:
		return errs.ErrOrganizationNotFound
	case place.NamespaceID != nil:
		return errs.ErrNamespaceNotFound
	case place.GroupID != nil:
		return errs.ErrGroupNotFound
	default:
		return errs.ErrFormNotFound
	}
}
