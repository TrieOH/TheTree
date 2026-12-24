package reports

import (
	"bytes"
	"context"
	"encoding/csv"
	"payssage/internal/authz"
	"payssage/internal/sqlc"
	"payssage/models"
	"strconv"
	"strings"
	"time"
	"uuid"
)

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

const exportPage = 1000

// ReportSellers is what each seller was paid.
func (o *Operations) ReportSellers(ctx context.Context, walletID uuid.UUID, filter models.ReportFilter) ([]models.SellerReport, error) {
	_, _, err := o.Authz.AnyWallet(ctx, walletID, models.OrganizationRoleFinance)
	if err != nil {
		return nil, err
	}
	return o.DB.ReportSellers(ctx, sqlc.ReportSellersParams{
		WalletID: walletID, Sandbox: filter.OnSandbox(), GroupID: filter.GroupID, Since: filter.Since, Until: filter.Until,
	})
}

// ExportSellers is ReportSellers as CSV.
func (o *Operations) ExportSellers(ctx context.Context, walletID uuid.UUID, filter models.ReportFilter) (*bytes.Buffer, error) {
	report, err := o.ReportSellers(ctx, walletID, filter)
	if err != nil {
		return nil, err
	}
	table := newTable("seller_id", "currency", "sales", "sales_cents", "donations", "donations_cents", "refunded_cents", "charged_back_cents",
		"provider_fee_cents", "fee_cents", "net_cents", "net_unknown", "to_release_cents", "refund_rate", "dispute_rate")
	for _, s := range report {
		table.row(s.SellerID.String(), s.Currency, number(&s.Sales), number(&s.SalesCents), number(&s.Donations), number(&s.DonationsCents),
			number(&s.RefundedCents), number(&s.ChargedBackCents), number(&s.ProviderFeeCents), number(&s.FeeCents), number(&s.NetCents),
			number(&s.NetUnknown), number(&s.ToReleaseCents), rate(s.RefundRate), rate(s.DisputeRate))
	}
	return table.done(), nil
}

// ExportPayments is a wallet's payments as CSV. It works on a deleted wallet
// too, so nothing is lost by mistake.
func (o *Operations) ExportPayments(ctx context.Context, walletID uuid.UUID, filter models.ReportFilter) (*bytes.Buffer, error) {
	_, _, err := o.Authz.AnyWallet(ctx, walletID, models.OrganizationRoleFinance)
	if err != nil {
		return nil, err
	}
	table := newTable("id", "order_id", "group_id", "seller_id", "provider", "provider_payment_id", "method", "status", "donation", "currency",
		"amount_cents", "refunded_cents", "fee_cents", "fee_received_cents", "fee_refunded_cents",
		"net_received_cents", "created_at", "paid_at", "released_at")
	after := uuid.UUID{}
	for {
		page, err := o.DB.ExportPayments(ctx, sqlc.ExportPaymentsParams{
			WalletID: walletID, Sandbox: filter.OnSandbox(), GroupID: filter.GroupID, Since: filter.Since, Until: filter.Until,
			After: after, MaxRows: exportPage,
		})
		if err != nil {
			return nil, err
		}
		for i := range page {
			p := &page[i]
			net, releasedAt := p.Money()
			table.row(p.ID.String(), text(p.ExternalID), text(p.GroupID), p.SellerID.String(), p.Provider, p.TransactionID(),
				text((*string)(p.Method)), string(p.Status), strconv.FormatBool(p.Donation), p.Currency,
				number(&p.AmountCents), number(&p.RefundedCents), number(&p.FeeCents), number(p.FeeReceivedCents), number(&p.FeeRefundedCents),
				number(net), date(&p.CreatedAt), date(p.PaidAt), text(releasedAt))
			after = p.ID
		}
		if len(page) < exportPage {
			return table.done(), nil
		}
	}
}

type table struct {
	out bytes.Buffer
	csv *csv.Writer
}

func newTable(columns ...string) *table {
	t := &table{}
	t.csv = csv.NewWriter(&t.out)
	t.row(columns...)
	return t
}

func (t *table) row(values ...string) {
	for i, value := range values {
		// A spreadsheet runs a cell that starts like a formula, and some of
		// these come from the client's own buyers and apps.
		if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
			values[i] = "'" + value
		}
	}
	_ = t.csv.Write(values) // a buffer never fails
}

func (t *table) done() *bytes.Buffer {
	t.csv.Flush()
	return &t.out
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func number(n *int64) string {
	if n == nil {
		return ""
	}
	return strconv.FormatInt(*n, 10)
}

func rate(r float64) string { return strconv.FormatFloat(r, 'f', 4, 64) }

func date(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
