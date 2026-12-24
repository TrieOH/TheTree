package intents

import (
	"context"
	"encoding/json"
	"payssage/errs"
	"payssage/internal/sqlc"
	"payssage/models"
	"payssage/ports"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.IntentRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrIntentNotFound),
	}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

// FromRow reads a payment. Its items aren't in the row.
func FromRow(src sqlc.Intent) models.Intent {
	var statusDetail *models.IntentStatusDetail
	if src.StatusDetail != nil {
		statusDetail = new(models.IntentStatusDetail(*src.StatusDetail))
	}

	intent := models.Intent{
		RefundedCents:    src.RefundedCents,
		Donation:         src.Donation,
		Unfollowed:       src.Unfollowed,
		Method:           (*models.PaymentMethod)(src.Method),
		SandboxURL:       sandboxURL(src),
		ExpiresAt:        src.ExpiresAt,
		PaidAt:           src.PaidAt,
		Late:             src.PaidAt != nil && src.ExpiresAt != nil && src.PaidAt.After(*src.ExpiresAt),
		ID:               src.ID,
		WalletID:         src.WalletID,
		SellerID:         src.SellerID,
		CollectorID:      src.CollectorID,
		AmountCents:      src.AmountCents,
		Currency:         src.Currency,
		Sandbox:          src.Sandbox,
		Provider:         src.Provider,
		Status:           models.IntentStatus(src.Status),
		StatusDetail:     statusDetail,
		ProviderData:     src.ProviderData,
		Metadata:         src.Metadata,
		ExternalID:       src.ExternalID,
		ExternalGroup:    src.GroupID,
		GroupID:          src.GroupID,
		FeeBps:           src.FeeBps,
		FeeCents:         src.FeeCents,
		FeeReceivedCents: src.FeeReceivedCents,
		FeeRefundedCents: src.FeeRefundedCents,
		CreatedAt:        src.CreatedAt,
		UpdatedAt:        src.UpdatedAt,
	}
	if src.Checkout != nil {
		var shown checkoutColumn
		_ = json.Unmarshal(*src.Checkout, &shown)
		intent.Pix, intent.NextAction = shown.Pix, shown.NextAction
	}
	intent.SetNextSteps()
	return intent
}

// checkoutColumn is what the buyer still needs to see.
type checkoutColumn struct {
	Pix        *models.Pix        `json:"pix,omitempty"`
	NextAction *models.NextAction `json:"next_action,omitempty"`
}

// sandboxURL is the fake provider's page for the payment.
func sandboxURL(src sqlc.Intent) string {
	var data struct {
		SandboxURL string `json:"sandbox_url"`
	}
	if src.Sandbox {
		_ = json.Unmarshal(src.ProviderData, &data)
	}
	return data.SandboxURL
}

func (repo *Repo) Create(ctx context.Context, toCreate models.Intent) (*models.Intent, error) {
	var statusDetail *string
	if toCreate.StatusDetail != nil {
		statusDetail = new(string(*toCreate.StatusDetail))
	}

	sqlcIntent, err := repo.db(ctx).CreateIntent(ctx, sqlc.CreateIntentParams{
		ID:           toCreate.ID,
		WalletID:     toCreate.WalletID,
		SellerID:     toCreate.SellerID,
		CollectorID:  toCreate.CollectorID,
		AmountCents:  toCreate.AmountCents,
		Currency:     toCreate.Currency,
		Sandbox:      toCreate.Sandbox,
		Provider:     toCreate.Provider,
		Status:       string(toCreate.Status),
		StatusDetail: statusDetail,
		ProviderData: toCreate.ProviderData,
		Metadata:     toCreate.Metadata,
		ExternalID:   toCreate.ExternalID,
		GroupID:      toCreate.GroupID,
		FeeBps:       toCreate.FeeBps,
		FeeCents:     toCreate.FeeCents,
		ExpiresAt:    toCreate.ExpiresAt,
		Method:       (*string)(toCreate.Method),
		Donation:     toCreate.Donation,
	})
	return database.One(sqlcIntent, err, repo.dbe, FromRow)
}

func (repo *Repo) GetByID(ctx context.Context, id uuid.UUID) (*models.Intent, error) {
	sqlcIntent, err := repo.db(ctx).GetIntentByID(ctx, id)
	return database.One(sqlcIntent, err, repo.dbe, FromRow)
}

func (repo *Repo) GetByProviderTransactionID(ctx context.Context, provider string, sandbox bool, transactionID string) (*models.Intent, error) {
	sqlcIntent, err := repo.db(ctx).GetIntentByProviderTransactionID(ctx, sqlc.GetIntentByProviderTransactionIDParams{
		Provider:      provider,
		Sandbox:       sandbox,
		TransactionID: transactionID,
	})
	return database.One(sqlcIntent, err, repo.dbe, FromRow)
}

func (repo *Repo) LockExternalID(ctx context.Context, walletID uuid.UUID, externalID string) error {
	return repo.dbe(repo.db(ctx).LockIntentExternalID(ctx, walletID.String()+":"+externalID))
}

func (repo *Repo) GetByExternalID(ctx context.Context, walletID uuid.UUID, sandbox bool, externalID string) (*models.Intent, error) {
	sqlcIntent, err := repo.db(ctx).GetIntentByExternalID(ctx, sqlc.GetIntentByExternalIDParams{WalletID: walletID, Sandbox: sandbox, ExternalID: externalID})
	return database.One(sqlcIntent, err, repo.dbe, FromRow)
}

func (repo *Repo) CountOpen(ctx context.Context, walletID uuid.UUID) (int64, error) {
	n, err := repo.db(ctx).CountOpenIntents(ctx, walletID)
	return n, repo.dbe(err)
}

func (repo *Repo) FailUncharged(ctx context.Context, id uuid.UUID) error {
	return repo.dbe(repo.db(ctx).FailUnchargedIntent(ctx, id))
}

func (repo *Repo) ListByOrg(ctx context.Context, orgID uuid.UUID) ([]models.Intent, error) {
	sqlcIntents, err := repo.db(ctx).ListIntentsByOrg(ctx, &orgID)
	return database.Many(sqlcIntents, err, repo.dbe, FromRow)
}

func (repo *Repo) ListByOwner(ctx context.Context, ownerID uuid.UUID) ([]models.Intent, error) {
	sqlcIntents, err := repo.db(ctx).ListIntentsByOwner(ctx, ownerID)
	return database.Many(sqlcIntents, err, repo.dbe, FromRow)
}

func (repo *Repo) ListByWallet(ctx context.Context, walletID uuid.UUID) ([]models.Intent, error) {
	sqlcIntents, err := repo.db(ctx).ListIntentsByWallet(ctx, walletID)
	return database.Many(sqlcIntents, err, repo.dbe, FromRow)
}

func (repo *Repo) ListOverdue(ctx context.Context, before time.Time, limit int) ([]uuid.UUID, error) {
	ids, err := repo.db(ctx).ListOverdueIntents(ctx, sqlc.ListOverdueIntentsParams{Before: before, MaxRows: limit})
	return ids, repo.dbe(err)
}

func (repo *Repo) SetCheckAt(ctx context.Context, id uuid.UUID, at *time.Time) error {
	return repo.dbe(repo.db(ctx).SetIntentCheckAt(ctx, sqlc.SetIntentCheckAtParams{ID: id, CheckAt: at}))
}

func (repo *Repo) Lock(ctx context.Context, id uuid.UUID) (*models.Intent, error) {
	sqlcIntent, err := repo.db(ctx).LockIntent(ctx, id)
	return database.One(sqlcIntent, err, repo.dbe, FromRow)
}

func (repo *Repo) SumRefunds(ctx context.Context, id uuid.UUID) (*models.Intent, error) {
	sqlcIntent, err := repo.db(ctx).SumIntentRefunds(ctx, id)
	return database.One(sqlcIntent, err, repo.dbe, FromRow)
}

func (repo *Repo) Update(ctx context.Context, toUpdate models.Intent) (*models.Intent, error) {
	var statusDetail *string
	if toUpdate.StatusDetail != nil {
		statusDetail = new(string(*toUpdate.StatusDetail))
	}

	shown, err := json.Marshal(checkoutColumn{Pix: toUpdate.Pix, NextAction: toUpdate.NextAction})
	if err != nil {
		return nil, err
	}
	sqlcIntent, err := repo.db(ctx).UpdateIntent(ctx, sqlc.UpdateIntentParams{
		ID:               toUpdate.ID,
		Status:           string(toUpdate.Status),
		StatusDetail:     statusDetail,
		ProviderData:     toUpdate.ProviderData,
		FeeReceivedCents: toUpdate.FeeReceivedCents,
		FeeRefundedCents: toUpdate.FeeRefundedCents,
		PaidAt:           toUpdate.PaidAt,
		Checkout:         new(json.RawMessage(shown)),
	})
	return database.One(sqlcIntent, err, repo.dbe, FromRow)
}

func (repo *Repo) CountRefusedCards(ctx context.Context, fingerprints [][]byte) (int, error) {
	n, err := repo.db(ctx).CountRefusedCards(ctx, fingerprints)
	return n, repo.dbe(err)
}

func (repo *Repo) DeleteOldCardAttempts(ctx context.Context) error {
	return repo.dbe(repo.db(ctx).DeleteOldCardAttempts(ctx))
}

func (repo *Repo) SaveCardAttempt(ctx context.Context, id uuid.UUID, fingerprints [][]byte) error {
	return repo.dbe(repo.db(ctx).SaveCardAttempt(ctx, sqlc.SaveCardAttemptParams{IntentID: id, Fingerprints: fingerprints}))
}

func (repo *Repo) ListOpenBySeller(ctx context.Context, sellerID uuid.UUID, app models.AppKey) ([]models.Intent, error) {
	rows, err := repo.db(ctx).ListOpenIntentsBySeller(ctx, sqlc.ListOpenIntentsBySellerParams{SellerID: sellerID, Sandbox: app.Sandbox, CollectorID: app.CollectorID})
	return database.Many(rows, err, repo.dbe, FromRow)
}

func (repo *Repo) Unfollow(ctx context.Context, id uuid.UUID) error {
	return repo.dbe(repo.db(ctx).UnfollowIntent(ctx, id))
}
