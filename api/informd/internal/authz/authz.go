package authz

import (
	"context"
	"uuid"

	"Informd/internal/sqlc"

	libauthz "github.com/TrieOH/ts/kit/authz"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Service struct {
	db *sqlc.DB
}

func New(db *sqlc.DB) *Service {
	return &Service{db: db}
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

func (s *Service) checkForm(ctx context.Context, actorID, formID uuid.UUID, minRole libauthz.Role) error {
	form, err := s.db.GetFormByID(ctx, formID)
	if err != nil {
		return err
	}

	member, err := s.db.GetFormMember(ctx, sqlc.GetFormMemberParams{UserID: actorID, FormID: formID})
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

func (s *Service) checkNamespace(ctx context.Context, actorID, namespaceID uuid.UUID, minRole libauthz.Role) error {
	member, err := s.db.GetNamespaceMember(ctx, sqlc.GetNamespaceMemberParams{UserID: actorID, NamespaceID: namespaceID})
	if err != nil {
		return err
	}
	if member == nil {
		return libauthz.ErrInsufficientRole
	}
	return libauthz.AtLeast(member.Role, minRole)
}
