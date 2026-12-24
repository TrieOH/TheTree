package reports

import (
	"context"
	"encoding/json"
	"payssage/internal/features/intents"
	"payssage/internal/sqlc"
	"payssage/models"
	"payssage/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.ReportRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(database.ErrNotFound)}
}

func (repo *Repo) Payments(ctx context.Context, walletID uuid.UUID, f models.ReportFilter, after uuid.UUID, limit int) ([]models.ExportedPayment, error) {
	rows, err := repo.q.ExportPayments(ctx, sqlc.ExportPaymentsParams{
		WalletID: walletID, Sandbox: f.Sandbox != nil && *f.Sandbox, GroupID: f.GroupID, Since: f.Since, Until: f.Until, After: after, MaxRows: limit,
	})
	return database.Many(rows, err, repo.dbe, func(src sqlc.Intent) models.ExportedPayment {
		payment := models.ExportedPayment{Intent: intents.FromRow(src)}
		_ = json.Unmarshal(src.ProviderData, &payment.Money) // not told yet
		return payment
	})
}

func (repo *Repo) Sellers(ctx context.Context, walletID uuid.UUID, f models.ReportFilter) ([]models.SellerReport, error) {
	rows, err := repo.q.ReportSellers(ctx, sqlc.ReportSellersParams{
		WalletID: walletID, Sandbox: f.Sandbox != nil && *f.Sandbox, GroupID: f.GroupID, Since: f.Since, Until: f.Until,
	})
	return database.Many(rows, err, repo.dbe, func(src sqlc.ReportSellersRow) models.SellerReport {
		paid := float64(src.Sales + src.Donations) // never 0: the row exists
		return models.SellerReport{
			SellerID: src.SellerID,
			Currency: src.Currency, Sales: src.Sales, SalesCents: src.SalesCents, Donations: src.Donations, DonationsCents: src.DonationsCents,
			RefundedCents: src.RefundedCents, ChargedBackCents: src.ChargedBackCents, FeeCents: src.FeeCents,
			ProviderFeeCents: src.ProviderFeeCents, NetCents: src.NetCents, NetUnknown: src.NetUnknown, ToReleaseCents: src.ToReleaseCents,
			RefundedPayments: src.RefundedPayments, DisputedPayments: src.DisputedPayments,
			RefundRate: float64(src.RefundedPayments) / paid, DisputeRate: float64(src.DisputedPayments) / paid,
		}
	})
}
