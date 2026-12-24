package ports

import (
	"context"
	"payssage/models"
	"time"
	"uuid"
)

type IntentRepo interface {
	Create(ctx context.Context, toCreate models.Intent) (*models.Intent, error)
	Update(ctx context.Context, toUpdate models.Intent) (*models.Intent, error)
	// Lock reads the intent and holds it until the transaction ends.
	Lock(ctx context.Context, id uuid.UUID) (*models.Intent, error)
	// SumRefunds brings the intent's refunded total in step with its refunds.
	SumRefunds(ctx context.Context, id uuid.UUID) (*models.Intent, error)
	// LockExternalID serializes transactions on one order; must be called inside
	// a transaction (uses pg_advisory_xact_lock).
	LockExternalID(ctx context.Context, walletID uuid.UUID, externalID string) error
	// GetByExternalID finds the order's intent: the paid one, else the open
	// one, else the newest. It looks at one side only.
	GetByExternalID(ctx context.Context, walletID uuid.UUID, sandbox bool, externalID string) (*models.Intent, error)
	// FailUncharged marks a pending intent failed, unless a payment was
	// recorded on it in the meantime.
	FailUncharged(ctx context.Context, id uuid.UUID) error
	// SetCheckAt saves when the payment is looked at next, nil for never.
	SetCheckAt(ctx context.Context, id uuid.UUID, at *time.Time) error
	// ListOverdue lists the payments whose check should have run before.
	ListOverdue(ctx context.Context, before time.Time, limit int) ([]uuid.UUID, error)
	// CountOpen counts the wallet's payments that can still go either way.
	CountOpen(ctx context.Context, walletID uuid.UUID) (int64, error)
	// SaveCardAttempt and CountRefusedCards limit card testing, by
	// fingerprints of the order and the buyer.
	SaveCardAttempt(ctx context.Context, id uuid.UUID, fingerprints [][]byte) error
	CountRefusedCards(ctx context.Context, fingerprints [][]byte) (int, error)
	DeleteOldCardAttempts(ctx context.Context) error
	ListOpenBySeller(ctx context.Context, sellerID uuid.UUID, app models.AppKey) ([]models.Intent, error)
	// Unfollow marks a payment nobody can read at the provider any more.
	Unfollow(ctx context.Context, id uuid.UUID) error
	GetByID(ctx context.Context, id uuid.UUID) (*models.Intent, error)
	ListByWallet(ctx context.Context, walletID uuid.UUID) ([]models.Intent, error)
	ListByOwner(ctx context.Context, ownerID uuid.UUID) ([]models.Intent, error)
	ListByOrg(ctx context.Context, orgID uuid.UUID) ([]models.Intent, error)
	GetByProviderTransactionID(ctx context.Context, provider string, sandbox bool, transactionID string) (*models.Intent, error)
}
