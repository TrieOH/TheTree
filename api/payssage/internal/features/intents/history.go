package intents

import (
	"context"
	"payssage/internal/sqlc"
	"payssage/models"
	"slices"
	"uuid"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// ListIntentsByProfile lists the payments of an organization's wallets when
// OrganizationID is set, and otherwise of the caller's own.
func (o *Operations) ListIntentsByProfile(ctx context.Context, caller *idx.Identity, organizationID *uuid.UUID, filter models.IntentFilter) (*models.IntentPage, error) {
	var wallets []models.Wallet
	if organizationID != nil {
		_, err := o.Authz.Org(ctx, *organizationID, models.OrganizationRoleMember)
		if err != nil {
			return nil, err
		}
		wallets, err = o.DB.ListOrgWallets(ctx, sqlc.ListOrgWalletsParams{OrganizationID: organizationID})
		if err != nil {
			return nil, err
		}
	} else {
		var err error
		wallets, err = o.DB.ListWallets(ctx, sqlc.ListWalletsParams{OwnerID: caller.Sub.ID})
		if err != nil {
			return nil, err
		}
	}
	ids := make([]uuid.UUID, 0, len(wallets))
	for _, wallet := range wallets {
		ids = append(ids, wallet.ID)
	}
	return o.page(ctx, ids, filter)
}

func (o *Operations) ListWalletIntents(ctx context.Context, walletID uuid.UUID, filter models.IntentFilter) (*models.IntentPage, error) {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	return o.page(ctx, []uuid.UUID{walletID}, filter)
}

func (o *Operations) page(ctx context.Context, wallets []uuid.UUID, filter models.IntentFilter) (*models.IntentPage, error) {
	return models.NewPage(filter.Limit, func(i *models.Intent) uuid.UUID { return i.ID }, func(limit int) ([]models.Intent, error) {
		return o.DB.ListIntents(ctx, sqlc.ListIntentsParams{
			WalletIds: wallets, Status: (*string)(filter.Status), GroupID: filter.GroupID, SellerID: filter.SellerID, Method: (*string)(filter.Method),
			Sandbox: filter.Sandbox, Donation: filter.Donation, Since: filter.Since, Until: filter.Until, Cursor: filter.Cursor, MaxRows: limit,
		})
	})
}

func (o *Operations) ListWalletRefunds(ctx context.Context, walletID uuid.UUID, filter models.MoneyBackFilter) (*models.RefundPage, error) {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	return models.NewPage(filter.Limit, func(r *models.Refund) uuid.UUID { return r.ID }, func(limit int) ([]models.Refund, error) {
		return o.DB.ListWalletRefunds(ctx, sqlc.ListWalletRefundsParams{
			WalletID: walletID, Status: filter.Status, GroupID: filter.GroupID, SellerID: filter.SellerID, Sandbox: filter.Sandbox, Cursor: filter.Cursor, MaxRows: limit,
		})
	})
}

func (o *Operations) ListWalletDisputes(ctx context.Context, walletID uuid.UUID, filter models.MoneyBackFilter) (*models.DisputePage, error) {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	return models.NewPage(filter.Limit, func(d *models.Dispute) uuid.UUID { return d.ID }, func(limit int) ([]models.Dispute, error) {
		return o.DB.ListWalletDisputes(ctx, sqlc.ListWalletDisputesParams{
			WalletID: walletID, Status: filter.Status, GroupID: filter.GroupID, SellerID: filter.SellerID, Sandbox: filter.Sandbox, Cursor: filter.Cursor, MaxRows: limit,
		})
	})
}

// GetTimeline is what happened to a payment, the oldest first: that it was
// made, every event its app could hear about, and who asked for refunds.
func (o *Operations) GetTimeline(ctx context.Context, intentID uuid.UUID) ([]models.TimelineEntry, error) {
	intent, err := o.GetIntent(ctx, intentID)
	if err != nil {
		return nil, err
	}
	happened, err := o.DB.ListWebhookEventsByIntent(ctx, intentID)
	if err != nil {
		return nil, err
	}
	refunds, err := o.refunds(ctx, intentID)
	if err != nil {
		return nil, err
	}
	timeline := []models.TimelineEntry{{At: intent.CreatedAt, What: "created"}}
	amounts := map[string]*models.Refund{}
	for i, r := range refunds {
		amounts[r.ID.String()] = &refunds[i]
		timeline = append(timeline, models.TimelineEntry{
			At: r.CreatedAt, What: "refund.requested", AmountCents: &refunds[i].AmountCents, RefundID: &refunds[i].ID,
			RequestedByKind: r.RequestedByKind, RequestedByID: r.RequestedByID,
		})
	}
	for _, event := range happened {
		entry := models.TimelineEntry{At: event.ReceivedAt, What: event.EventType, StatusDetail: event.StatusDetail}
		if refund := amounts[event.ExternalID]; refund != nil {
			entry.AmountCents, entry.RefundID = &refund.AmountCents, &refund.ID
		}
		timeline = append(timeline, entry)
	}
	slices.SortStableFunc(timeline, func(a, b models.TimelineEntry) int { return a.At.Compare(b.At) })
	return timeline, nil
}
