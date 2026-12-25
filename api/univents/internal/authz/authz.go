package authz

import (
	"context"
	"uuid"

	"univents/internal/sqlc"
	"univents/models"

	libauthz "github.com/TrieOH/ts/kit/authz"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Service struct {
	db *sqlc.DB
}

func New(db *sqlc.DB) *Service { return &Service{db: db} }

// Event resolves the caller from the identity the auth middleware wrote and
// checks they hold at least minRole on the event.
func (s *Service) Event(ctx context.Context, eventID uuid.UUID, minRole libauthz.Role) error {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return err
	}
	return s.EventFor(ctx, ident.Sub.ID, eventID, minRole)
}

// Edition is Event for the event an edition belongs to. It gives the edition,
// which whoever changes something in one needs too.
func (s *Service) Edition(ctx context.Context, editionID uuid.UUID, minRole libauthz.Role) (*models.Edition, error) {
	edition, err := s.db.GetEditionByID(ctx, editionID)
	if err != nil {
		return nil, err
	}
	return edition, s.Event(ctx, edition.EventID, minRole)
}

// EventFor checks a given actor instead of the caller: an attendee being
// admitted to a staff-only program.
func (s *Service) EventFor(ctx context.Context, actorID, eventID uuid.UUID, minRole libauthz.Role) error {
	member, err := s.db.GetEventMember(ctx, sqlc.GetEventMemberParams{EventID: eventID, UserID: actorID})
	if err != nil {
		return err
	}
	if member == nil {
		return libauthz.ErrInsufficientRole
	}
	return libauthz.AtLeast(member.Role, minRole)
}
