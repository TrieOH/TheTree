package intents

import (
	"context"
	"payssage/errs"
	"payssage/internal/sqlc"
	"payssage/models"
	"payssage/ports"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type RefundRepo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.RefundRepo = (*RefundRepo)(nil)

func NewRefundRepo(q *sqlc.Queries) *RefundRepo {
	return &RefundRepo{q: q, dbe: database.NewErrorHandler(errs.ErrRefundNotFound)}
}

func (repo *RefundRepo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapRefund(src sqlc.Refund) models.Refund {
	return models.Refund{
		ID: src.ID, IntentID: src.IntentID, AmountCents: src.AmountCents, FeeCents: src.FeeCents,
		Status: models.RefundStatus(src.Status), Reason: src.Reason, Failure: src.Failure,
		RequestedByKind: src.RequestedByKind, RequestedByID: src.RequestedByID, IdempotencyKey: src.IdempotencyKey,
		ProviderRefundID: src.ProviderRefundID, Items: []models.RefundItem{}, CreatedAt: src.CreatedAt, UpdatedAt: src.UpdatedAt,
	}
}

func (repo *RefundRepo) Create(ctx context.Context, refund models.Refund) (*models.Refund, error) {
	row, err := repo.db(ctx).CreateRefund(ctx, sqlc.CreateRefundParams{
		IntentID: refund.IntentID, AmountCents: refund.AmountCents, FeeCents: refund.FeeCents, Status: string(refund.Status),
		Reason: refund.Reason, RequestedByKind: refund.RequestedByKind, RequestedByID: refund.RequestedByID,
		IdempotencyKey: refund.IdempotencyKey, ProviderRefundID: refund.ProviderRefundID,
	})
	if err != nil {
		return nil, repo.dbe(err)
	}
	for _, item := range refund.Items {
		err = repo.db(ctx).CreateRefundItem(ctx, sqlc.CreateRefundItemParams{RefundID: row.ID, ItemID: item.ItemID, Quantity: item.Quantity})
		if err != nil {
			return nil, repo.dbe(err)
		}
	}
	created := mapRefund(row)
	created.Items = append(created.Items, refund.Items...)
	return &created, nil
}

func (repo *RefundRepo) CreateItems(ctx context.Context, intentID uuid.UUID, items []models.Item) error {
	for _, item := range items {
		err := repo.db(ctx).CreateIntentItem(ctx, sqlc.CreateIntentItemParams{
			IntentID: intentID, ItemID: item.ItemID, Name: item.Name, Quantity: item.Quantity, UnitPriceCents: item.UnitPriceCents,
		})
		if err != nil {
			return repo.dbe(err)
		}
	}
	return nil
}

func (repo *RefundRepo) Fail(ctx context.Context, id uuid.UUID, failure string) (*models.Refund, error) {
	row, err := repo.db(ctx).FailRefund(ctx, sqlc.FailRefundParams{ID: id, Failure: failure})
	return database.One(row, err, repo.dbe, mapRefund)
}

func (repo *RefundRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.Refund, error) {
	row, err := repo.db(ctx).GetRefund(ctx, id)
	return database.One(row, err, repo.dbe, mapRefund)
}

func (repo *RefundRepo) ListByIntent(ctx context.Context, intentID uuid.UUID) ([]models.Refund, error) {
	rows, err := repo.db(ctx).ListRefunds(ctx, intentID)
	refunds, err := database.Many(rows, err, repo.dbe, mapRefund)
	if err != nil {
		return nil, err
	}
	items, err := repo.db(ctx).ListRefundItems(ctx, intentID)
	if err != nil {
		return nil, repo.dbe(err)
	}
	for i := range refunds {
		for _, item := range items {
			if item.RefundID == refunds[i].ID {
				refunds[i].Items = append(refunds[i].Items, models.RefundItem{ItemID: item.ItemID, Quantity: item.Quantity})
			}
		}
	}
	return refunds, nil
}

func (repo *RefundRepo) ListItems(ctx context.Context, intentID uuid.UUID) ([]models.Item, error) {
	rows, err := repo.db(ctx).ListIntentItems(ctx, intentID)
	return database.Many(rows, err, repo.dbe, func(src sqlc.ListIntentItemsRow) models.Item {
		return models.Item{
			ID: src.IntentItem.ID, ItemID: src.IntentItem.ItemID, Name: src.IntentItem.Name, Quantity: src.IntentItem.Quantity,
			UnitPriceCents: src.IntentItem.UnitPriceCents, RefundedQuantity: src.Refunded,
		}
	})
}

func (repo *RefundRepo) ListStale(ctx context.Context, before time.Time, limit int) ([]uuid.UUID, error) {
	ids, err := repo.db(ctx).ListStalePendingRefunds(ctx, sqlc.ListStalePendingRefundsParams{Before: before, MaxRows: limit})
	return ids, repo.dbe(err)
}

func (repo *RefundRepo) Succeed(ctx context.Context, id uuid.UUID, confirmed models.ProviderRefund) (*models.Refund, error) {
	row, err := repo.db(ctx).SucceedRefund(ctx, sqlc.SucceedRefundParams{ID: id, ProviderRefundID: &confirmed.ID, FeeCents: confirmed.FeeCents})
	return database.One(row, err, repo.dbe, mapRefund)
}

func mapDispute(src sqlc.Dispute) models.Dispute {
	return models.Dispute{
		ID: src.ID, IntentID: src.IntentID, ProviderDisputeID: src.ProviderDisputeID, AmountCents: src.AmountCents,
		Status: models.DisputeStatus(src.Status), Reason: src.Reason, RespondBy: src.RespondBy, CreatedAt: src.CreatedAt, UpdatedAt: src.UpdatedAt,
	}
}

func (repo *RefundRepo) SaveDispute(ctx context.Context, dispute models.Dispute) (*models.Dispute, error) {
	row, err := repo.db(ctx).SaveDispute(ctx, sqlc.SaveDisputeParams{
		IntentID: dispute.IntentID, ProviderDisputeID: dispute.ProviderDisputeID, AmountCents: dispute.AmountCents,
		Status: string(dispute.Status), Reason: dispute.Reason, RespondBy: dispute.RespondBy,
	})
	return database.One(row, err, repo.dbe, mapDispute)
}

func (repo *RefundRepo) ListDisputes(ctx context.Context, intentID uuid.UUID) ([]models.Dispute, error) {
	rows, err := repo.db(ctx).ListDisputes(ctx, intentID)
	return database.Many(rows, err, repo.dbe, mapDispute)
}

// ListByWallet leaves the items out.
func (repo *RefundRepo) ListByWallet(ctx context.Context, walletID uuid.UUID, f models.MoneyBackFilter, limit int) ([]models.Refund, error) {
	rows, err := repo.db(ctx).ListWalletRefunds(ctx, sqlc.ListWalletRefundsParams{
		WalletID: walletID, Status: f.Status, GroupID: f.GroupID, SellerID: f.SellerID, Sandbox: f.Sandbox, Cursor: f.Cursor, MaxRows: limit,
	})
	return database.Many(rows, err, repo.dbe, mapRefund)
}

func (repo *RefundRepo) ListDisputesByWallet(ctx context.Context, walletID uuid.UUID, f models.MoneyBackFilter, limit int) ([]models.Dispute, error) {
	rows, err := repo.db(ctx).ListWalletDisputes(ctx, sqlc.ListWalletDisputesParams{
		WalletID: walletID, Status: f.Status, GroupID: f.GroupID, SellerID: f.SellerID, Sandbox: f.Sandbox, Cursor: f.Cursor, MaxRows: limit,
	})
	return database.Many(rows, err, repo.dbe, mapDispute)
}
