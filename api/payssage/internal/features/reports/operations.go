package reports

import (
	"bytes"
	"context"
	"encoding/csv"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"strconv"
	"strings"
	"time"
	"uuid"
)

type Deps struct {
	Reports ports.ReportRepo
	Authz   *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

const exportPage = 1000

// ExportPayments is every real payment of a wallet as CSV. It works on a
// deleted wallet too, so nothing is lost by mistake.
func (o *Operations) ExportPayments(ctx context.Context, walletID uuid.UUID) (*bytes.Buffer, error) {
	_, _, err := o.Authz.AnyWallet(ctx, walletID, models.OrganizationRoleFinance)
	if err != nil {
		return nil, err
	}
	table := newTable("id", "order_id", "group_id", "seller_id", "provider", "provider_payment_id", "method", "status", "donation", "currency",
		"amount_cents", "refunded_cents", "fee_cents", "fee_received_cents", "fee_refunded_cents", "created_at", "paid_at")
	after := uuid.UUID{}
	for {
		page, err := o.Reports.Payments(ctx, walletID, after, exportPage)
		if err != nil {
			return nil, err
		}
		for _, p := range page {
			table.row(p.ID.String(), text(p.ExternalID), text(p.GroupID), p.SellerID.String(), p.Provider, p.TransactionID(),
				text((*string)(p.Method)), string(p.Status), strconv.FormatBool(p.Donation), p.Currency,
				number(&p.AmountCents), number(&p.RefundedCents), number(&p.FeeCents), number(p.FeeReceivedCents), number(&p.FeeRefundedCents),
				p.CreatedAt.UTC().Format(time.RFC3339), date(p.PaidAt))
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

func date(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
