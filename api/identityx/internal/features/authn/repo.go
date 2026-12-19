package authn

import (
	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.ExternalIdentitiesRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrExternalIdentityNotFound),
	}
}

// db is the queries handle, on the context's transaction when it carries one.
func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapExternalIdentity(src sqlc.ActorExternalIdentity) models.ActorExternalIdentities {
	return models.ActorExternalIdentities{
		ID:                    src.ID,
		ActorID:               src.ActorID,
		Provider:              models.OAuthProvider(src.Provider),
		Subject:               src.Subject,
		Email:                 src.Email,
		EncryptedAccessToken:  src.EncryptedAccessToken,
		EncryptedRefreshToken: src.EncryptedRefreshToken,
		TokenExpiresAt:        src.TokenExpiresAt,
		CreatedAt:             src.CreatedAt,
		UpdatedAt:             src.UpdatedAt,
	}
}

func (repo *Repo) Create(ctx context.Context, identity models.ActorExternalIdentities) (*models.ActorExternalIdentities, error) {
	row, err := repo.db(ctx).CreateExternalIdentity(ctx, sqlc.CreateExternalIdentityParams{
		ActorID:               identity.ActorID,
		Provider:              string(identity.Provider),
		Subject:               identity.Subject,
		Email:                 identity.Email,
		EncryptedAccessToken:  identity.EncryptedAccessToken,
		EncryptedRefreshToken: identity.EncryptedRefreshToken,
		TokenExpiresAt:        identity.TokenExpiresAt,
	})
	return database.One(row, err, repo.dbe, mapExternalIdentity)
}

func (repo *Repo) GetByProviderAndSubject(ctx context.Context, provider, subject string, projectID *uuid.UUID) (*models.ActorExternalIdentities, error) {
	row, err := repo.db(ctx).GetExternalIdentityByProviderAndSubject(ctx, sqlc.GetExternalIdentityByProviderAndSubjectParams{
		Provider:  provider,
		Subject:   subject,
		ProjectID: projectID,
	})
	return database.One(row, err, repo.dbe, mapExternalIdentity)
}

func (repo *Repo) UpdateTokens(ctx context.Context, identity models.ActorExternalIdentities, projectID *uuid.UUID) (*models.ActorExternalIdentities, error) {
	row, err := repo.db(ctx).UpdateExternalIdentityTokens(ctx, sqlc.UpdateExternalIdentityTokensParams{
		Provider:              string(identity.Provider),
		Subject:               identity.Subject,
		EncryptedAccessToken:  identity.EncryptedAccessToken,
		EncryptedRefreshToken: identity.EncryptedRefreshToken,
		TokenExpiresAt:        identity.TokenExpiresAt,
		ProjectID:             projectID,
	})
	return database.One(row, err, repo.dbe, mapExternalIdentity)
}

func (repo *Repo) ListByActor(ctx context.Context, actorID uuid.UUID) ([]models.ActorExternalIdentities, error) {
	rows, err := repo.db(ctx).ListExternalIdentitiesByActor(ctx, actorID)
	return database.Many(rows, err, repo.dbe, mapExternalIdentity)
}

func (repo *Repo) DeleteByActorAndProvider(ctx context.Context, actorID uuid.UUID, provider models.OAuthProvider) (bool, error) {
	n, err := repo.db(ctx).DeleteExternalIdentityByActorAndProvider(ctx, sqlc.DeleteExternalIdentityByActorAndProviderParams{
		ActorID:  actorID,
		Provider: string(provider),
	})
	if err != nil {
		return false, repo.dbe(err)
	}
	return n > 0, nil
}

// EmailChangeRepo persists dual-confirmation email change requests.
type EmailChangeRepo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.EmailChangeRepo = (*EmailChangeRepo)(nil)

func NewEmailChangeRepo(q *sqlc.Queries) *EmailChangeRepo {
	return &EmailChangeRepo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrInvalidEmailChangeToken),
	}
}

func (repo *EmailChangeRepo) db(ctx context.Context) *sqlc.Queries {
	return database.Queries(ctx, repo.q)
}

func mapEmailChangeRequest(src sqlc.EmailChangeRequest) models.EmailChangeRequest {
	return models.EmailChangeRequest{
		ID:             src.ID,
		ActorID:        src.ActorID,
		OldEmail:       src.OldEmail,
		NewEmail:       src.NewEmail,
		OldTokenHash:   src.OldTokenHash,
		NewTokenHash:   src.NewTokenHash,
		OldConfirmedAt: src.OldConfirmedAt,
		NewConfirmedAt: src.NewConfirmedAt,
		ExpiresAt:      src.ExpiresAt,
		CompletedAt:    src.CompletedAt,
		CreatedAt:      src.CreatedAt,
	}
}

func (repo *EmailChangeRepo) DeleteActiveByActor(ctx context.Context, actorID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).DeleteActiveEmailChangeRequestByActor(ctx, actorID))
}

func (repo *EmailChangeRepo) Create(ctx context.Context, req models.EmailChangeRequest) (*models.EmailChangeRequest, error) {
	row, err := repo.db(ctx).CreateEmailChangeRequest(ctx, sqlc.CreateEmailChangeRequestParams{
		ActorID:      req.ActorID,
		OldEmail:     req.OldEmail,
		NewEmail:     req.NewEmail,
		OldTokenHash: req.OldTokenHash,
		NewTokenHash: req.NewTokenHash,
		ExpiresAt:    req.ExpiresAt,
	})
	return database.One(row, err, repo.dbe, mapEmailChangeRequest)
}

func (repo *EmailChangeRepo) GetByTokenHash(ctx context.Context, tokenHash string) (*models.EmailChangeRequest, error) {
	row, err := repo.db(ctx).GetEmailChangeRequestByTokenHash(ctx, tokenHash)
	return database.One(row, err, repo.dbe, mapEmailChangeRequest)
}

func (repo *EmailChangeRepo) ConfirmOld(ctx context.Context, id uuid.UUID) (*models.EmailChangeRequest, error) {
	row, err := repo.db(ctx).ConfirmEmailChangeOld(ctx, id)
	return database.One(row, err, repo.dbe, mapEmailChangeRequest)
}

func (repo *EmailChangeRepo) ConfirmNew(ctx context.Context, id uuid.UUID) (*models.EmailChangeRequest, error) {
	row, err := repo.db(ctx).ConfirmEmailChangeNew(ctx, id)
	return database.One(row, err, repo.dbe, mapEmailChangeRequest)
}

func (repo *EmailChangeRepo) Complete(ctx context.Context, id uuid.UUID) (*models.EmailChangeRequest, error) {
	row, err := repo.db(ctx).CompleteEmailChangeRequest(ctx, id)
	return database.One(row, err, repo.dbe, mapEmailChangeRequest)
}

func (repo *EmailChangeRepo) DeleteExpired(ctx context.Context) error {
	return repo.dbe(repo.db(ctx).DeleteExpiredEmailChangeRequests(ctx))
}
