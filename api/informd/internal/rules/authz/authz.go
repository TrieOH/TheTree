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

// Caller is who is asking: a person, or an app with its key.
type Caller struct {
	// ID is the person's, or the key's.
	ID  uuid.UUID
	Key *models.AppKey
}

// Caller is who is asking, and an error when nobody signed in.
func (*Service) Caller(ctx context.Context) (*Caller, error) {
	if key := Key(ctx); key != nil {
		return &Caller{ID: key.ID, Key: key}, nil
	}
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return &Caller{ID: ident.Sub.ID}, nil
}

func (s *Service) Organization(ctx context.Context, id uuid.UUID, minRole models.Role) (*Caller, error) {
	return s.At(ctx, models.AtOrganization(id), minRole)
}

func (s *Service) Namespace(ctx context.Context, id uuid.UUID, minRole models.Role) (*Caller, error) {
	return s.At(ctx, models.AtNamespace(id), minRole)
}

func (s *Service) Group(ctx context.Context, id uuid.UUID, minRole models.Role) (*Caller, error) {
	return s.At(ctx, models.AtGroup(id), minRole)
}

func (s *Service) Form(ctx context.Context, id uuid.UUID, minRole models.Role) (*Caller, error) {
	return s.At(ctx, models.AtForm(id), minRole)
}

// At verifies the caller holds at least minRole in a place, there or in
// anything around it. For who has no role at all, the place doesn't exist.
func (s *Service) At(ctx context.Context, place models.Place, minRole models.Role) (*Caller, error) {
	caller, err := s.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if caller.Key != nil {
		return caller, s.keyAt(ctx, caller.Key, place, minRole)
	}
	best, deleted, err := s.roleIn(ctx, place, caller.ID)
	if err != nil {
		return nil, err
	}
	switch {
	case best == "":
		return nil, notFound(place)
	case deleted:
		return nil, errs.ErrDeleted
	}
	return caller, libauthz.AtLeast(best, minRole)
}

// AtDeleted is At for a person and a place that may be deleted, for the little
// that still works there.
func (s *Service) AtDeleted(ctx context.Context, place models.Place, minRole models.Role) error {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return err
	}
	best, _, err := s.roleIn(ctx, place, ident.Sub.ID)
	if err != nil {
		return err
	}
	if best == "" {
		return notFound(place)
	}
	return libauthz.AtLeast(best, minRole)
}

// RoleOf is the highest role someone has in a place, there or in anything
// around it. It's empty when they have none, or when it was deleted.
func (s *Service) RoleOf(ctx context.Context, place models.Place, userID uuid.UUID) (models.Role, error) {
	best, deleted, err := s.roleIn(ctx, place, userID)
	if deleted {
		return "", err
	}
	return best, err
}

func (s *Service) roleIn(ctx context.Context, place models.Place, userID uuid.UUID) (best models.Role, deleted bool, err error) {
	roles, err := s.db.ListRolesAt(ctx, db.ListRolesAtParams{
		OrganizationID: place.OrganizationID, NamespaceID: place.NamespaceID, GroupID: place.GroupID, FormID: place.FormID, UserID: userID,
	})
	for _, in := range roles {
		deleted = in.Deleted
		if in.Role.Rank() > best.Rank() {
			best = in.Role
		}
	}
	return best, deleted, err
}

// keyAt lets a key do what an admin does, in its own place and in what is
// inside of it. Which operations take a key at all is in the spec.
func (s *Service) keyAt(ctx context.Context, key *models.AppKey, place models.Place, minRole models.Role) error {
	reaches, err := s.db.KeyReaches(ctx, db.KeyReachesParams{
		KeyID: key.ID, OrganizationID: place.OrganizationID, NamespaceID: place.NamespaceID, GroupID: place.GroupID, FormID: place.FormID,
	})
	if err != nil {
		return err
	}
	if !reaches {
		return notFound(place)
	}
	return libauthz.AtLeast(models.RoleAdmin, minRole)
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
