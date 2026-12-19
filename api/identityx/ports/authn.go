package ports

import (
	"IdentityX/models"
	"context"
	"uuid"
)

type ExternalIdentitiesRepo interface {
	// GetByProviderAndSubject finds the identity for the provider account
	// within the given scope (nil = platform). Identities are scoped by
	// their actor's project, so a project login never sees a platform
	// identity and vice versa.
	GetByProviderAndSubject(ctx context.Context, provider, subject string, projectID *uuid.UUID) (*models.ActorExternalIdentities, error)
	Create(ctx context.Context, identity models.ActorExternalIdentities) (*models.ActorExternalIdentities, error)
	UpdateTokens(ctx context.Context, identity models.ActorExternalIdentities, projectID *uuid.UUID) (*models.ActorExternalIdentities, error)
	// ListByActor lists the actor's linked identities, oldest first.
	ListByActor(ctx context.Context, actorID uuid.UUID) ([]models.ActorExternalIdentities, error)
	// DeleteByActorAndProvider unlinks the actor's identity for the
	// provider; false when none was linked.
	DeleteByActorAndProvider(ctx context.Context, actorID uuid.UUID, provider models.OAuthProvider) (bool, error)
}

// EmailChangeRepo persists dual-confirmation email change requests.
type EmailChangeRepo interface {
	DeleteActiveByActor(ctx context.Context, actorID uuid.UUID) error
	Create(ctx context.Context, req models.EmailChangeRequest) (*models.EmailChangeRequest, error)
	GetByTokenHash(ctx context.Context, tokenHash string) (*models.EmailChangeRequest, error)
	ConfirmOld(ctx context.Context, id uuid.UUID) (*models.EmailChangeRequest, error)
	ConfirmNew(ctx context.Context, id uuid.UUID) (*models.EmailChangeRequest, error)
	Complete(ctx context.Context, id uuid.UUID) (*models.EmailChangeRequest, error)
	DeleteExpired(ctx context.Context) error
}
