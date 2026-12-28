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

// Form verifies the caller holds at least minRole on formID, directly or via
// its namespace.
func (s *Service) Form(ctx context.Context, formID uuid.UUID, minRole libauthz.Role) (*idx.Identity, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return ident, s.checkForm(ctx, ident.Sub.ID, formID, minRole)
}

func (s *Service) Namespace(ctx context.Context, namespaceID uuid.UUID, minRole libauthz.Role) (*idx.Identity, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return ident, s.checkNamespace(ctx, ident.Sub.ID, namespaceID, minRole)
}

// Organization verifies the caller holds at least minRole on an organization.
// For who isn't in it, it doesn't exist.
func (s *Service) Organization(ctx context.Context, organizationID uuid.UUID, minRole libauthz.Role) (*idx.Identity, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	member, err := s.db.GetOrganizationMember(ctx, db.GetOrganizationMemberParams{OrganizationID: organizationID, UserID: ident.Sub.ID})
	if err != nil {
		return nil, err
	}
	if member == nil {
		return nil, errs.ErrOrganizationNotFound
	}
	return ident, libauthz.AtLeast(member.Role, minRole)
}

func (s *Service) checkForm(ctx context.Context, actorID, formID uuid.UUID, minRole libauthz.Role) error {
	form, err := s.db.GetFormByID(ctx, formID)
	if err != nil {
		return err
	}

	member, err := s.db.GetFormMember(ctx, db.GetFormMemberParams{UserID: actorID, FormID: formID})
	if err != nil {
		return err
	}
	if member != nil && libauthz.AtLeast(member.Role, minRole) == nil {
		return nil
	}
	if form.NamespaceID == nil {
		return libauthz.ErrInsufficientRole
	}
	return s.checkNamespace(ctx, actorID, *form.NamespaceID, minRole)
}

// checkNamespace also lets the organization's admins and owner in, with the
// same role.
func (s *Service) checkNamespace(ctx context.Context, actorID, namespaceID uuid.UUID, minRole libauthz.Role) error {
	namespace, err := s.db.GetNamespaceByID(ctx, namespaceID)
	if err != nil {
		return err
	}
	if namespace.OrganizationID != nil {
		member, err := s.db.GetOrganizationMember(ctx, db.GetOrganizationMemberParams{OrganizationID: *namespace.OrganizationID, UserID: actorID})
		if err != nil {
			return err
		}
		if member != nil && member.Role != models.OrganizationRoleMember && libauthz.AtLeast(member.Role, minRole) == nil {
			return nil
		}
	}
	member, err := s.db.GetNamespaceMember(ctx, db.GetNamespaceMemberParams{UserID: actorID, NamespaceID: namespaceID})
	if err != nil {
		return err
	}
	if member == nil {
		return libauthz.ErrInsufficientRole
	}
	return libauthz.AtLeast(member.Role, minRole)
}
