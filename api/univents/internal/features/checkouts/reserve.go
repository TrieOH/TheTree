package checkouts

import (
	"context"
	"time"
	"univents/errs"
	"univents/internal/jobs"
	"univents/internal/purchasing"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/fielderr"
)

// reserve locks items in deterministic order, prices and validates stock,
// creates the purchase and materialized rows, schedules expiry (paid orders),
// and issues the WS token in a single transaction.
func (o *Operations) reserve(ctx context.Context, editionID, purchaserID uuid.UUID, body models.CreateCheckoutRequest) (*reservation, error) {
	res := &reservation{}
	err := o.DB.WithTx(ctx, func(ctx context.Context) error {
		var err error
		res.lines, err = o.lockAndPrice(ctx, editionID, body.Items)
		if err != nil {
			return err
		}
		err = checkNoFreeGifts(res.lines, purchaserID)
		if err != nil {
			return err
		}
		// The current purchase isn't inserted yet, so it never counts itself.
		short, err := purchasing.Short(ctx, o.DB, editionID, askedFor(body.Items))
		if err != nil {
			return err
		}
		if len(short) > 0 {
			return outOfStockError(short)
		}
		err = o.checkOneTicketPerPerson(ctx, editionID, res.lines)
		if err != nil {
			return err
		}

		purchase := sqlc.CreatePurchaseParams{
			EditionID:     editionID,
			PurchaserID:   purchaserID,
			Status:        models.PurchaseStatusPending,
			Currency:      currencyBRL,
			PaymentMethod: (*string)(body.PaymentMethod),
			ExpiresAt:     time.Now().UTC().Add(reservationDuration),
		}
		if body.Payer != nil && body.Payer.Email != "" {
			purchase.PayerEmail = (*string)(&body.Payer.Email)
		}
		for _, line := range res.lines {
			purchase.TotalCents += int64(line.Quantity) * line.UnitPrice
		}
		if purchase.TotalCents == 0 {
			purchase.Status = models.PurchaseStatusApproved
			purchase.PaymentMethod = nil
		}
		res.purchase, err = o.DB.CreatePurchase(ctx, purchase)
		if err != nil {
			return err
		}
		res.items, err = o.materialize(ctx, res)
		if err != nil {
			return err
		}
		if !res.free() {
			err = o.enqueueExpiry(ctx, res.purchase)
			if err != nil {
				return err
			}
		}
		res.wsToken, res.wsTokenExp, err = o.Sockets.IssueToken(ctx, res.purchase.ID, purchaserID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func askedFor(items []models.CheckoutItem) []purchasing.Line {
	out := make([]purchasing.Line, len(items))
	for i, item := range items {
		out[i] = purchasing.Line{ItemType: item.ItemType, ItemID: item.ItemID, Quantity: item.Quantity}
	}
	return out
}

// lockAndPrice locks every requested item's row, verifies the item belongs to
// the edition, and computes the server-side unit price. The locks serialize
// concurrent checkouts on the same items before availability is checked — no
// oversell on the last unit.
func (o *Operations) lockAndPrice(ctx context.Context, editionID uuid.UUID, items []models.CheckoutItem) ([]pricedLine, error) {
	tickets, variants, err := purchasing.Lock(ctx, o.DB, askedFor(items))
	if err != nil {
		return nil, err
	}

	out := make([]pricedLine, 0, len(items))
	for _, item := range items {
		line := pricedLine{CheckoutItem: item}
		var itemEdition uuid.UUID
		var ok bool
		if item.ItemType == models.PurchaseItemTypeTicket {
			var t models.TicketType
			t, ok = tickets[item.ItemID]
			itemEdition, line.UnitPrice, line.Name = t.EditionID, t.PriceCents, t.Name
		} else {
			var v models.ProductVariant
			v, ok = variants[item.ItemID]
			itemEdition, line.UnitPrice, line.Name = v.EditionID, v.Price, v.Name
		}
		if !ok {
			return nil, itemError(errs.ErrUnknownItem, item)
		}
		if itemEdition != editionID {
			return nil, itemError(errs.ErrItemNotInEdition, item)
		}
		out = append(out, line)
	}
	return out, nil
}

// checkNoFreeGifts refuses a free ticket (price 0) for anyone but the
// purchaser: gifting free tickets would let one person claim free spots
// for others. Runs after pricing (the price is read from the locked row)
// and after resolveAttendees, which ties the purchaser's own lines to
// their id.
func checkNoFreeGifts(lines []pricedLine, purchaserID uuid.UUID) error {
	for _, pl := range lines {
		if pl.ItemType != models.PurchaseItemTypeTicket || pl.UnitPrice != 0 {
			continue
		}
		a := pl.Attendee
		if a == nil || a.UserID == nil || *a.UserID != purchaserID {
			return fielderr.On(errs.ErrFreeTicketGift, "items[].attendee", pl.ItemID.String())
		}
	}
	return nil
}

// materialize creates registrations, product purchases, and purchase_items
// inside the checkout transaction. Tickets are created first so products can
// link to the first ticket's registration.
func (o *Operations) materialize(ctx context.Context, res *reservation) ([]models.PurchaseItem, error) {
	items := sqlc.CreatePurchaseItemsParams{PurchaseID: res.purchase.ID}
	add := func(line pricedLine, registrationID, productPurchaseID uuid.UUID) {
		items.ItemTypes = append(items.ItemTypes, string(line.ItemType))
		items.ItemIds = append(items.ItemIds, line.ItemID)
		items.Quantities = append(items.Quantities, line.Quantity)
		items.UnitPriceCents = append(items.UnitPriceCents, line.UnitPrice)
		items.RegistrationIds = append(items.RegistrationIds, registrationID)
		items.ProductPurchaseIds = append(items.ProductPurchaseIds, productPurchaseID)
	}

	registrations, tickets, err := o.register(ctx, res)
	if err != nil {
		return nil, err
	}
	for i := range registrations {
		add(tickets[i], registrations[i].ID, uuid.UUID{})
	}

	var registrationID *uuid.UUID
	if len(registrations) > 0 {
		registrationID = &registrations[0].ID
	}
	products, variants, err := o.buyProducts(ctx, res, registrationID)
	if err != nil {
		return nil, err
	}
	for i := range products {
		add(variants[i], uuid.UUID{}, products[i].ID)
	}
	return o.DB.CreatePurchaseItems(ctx, items)
}

// register creates the registration of each ticket line. A free order's are
// confirmed at once, with their badges and gift emails.
func (o *Operations) register(ctx context.Context, res *reservation) ([]models.Registration, []pricedLine, error) {
	params := sqlc.CreateRegistrationsParams{EditionID: res.purchase.EditionID, PurchaserID: res.purchase.PurchaserID, Status: models.RegistrationStatusPending}
	if res.free() {
		params.Status = models.RegistrationStatusConfirmed
	}
	var lines []pricedLine
	for _, line := range res.lines {
		if line.ItemType != models.PurchaseItemTypeTicket {
			continue
		}
		lines = append(lines, line)
		var userID uuid.UUID // the query stores the zero ID as null
		if line.Attendee.UserID != nil {
			userID = *line.Attendee.UserID
		}
		params.TicketTypeIds = append(params.TicketTypeIds, line.ItemID)
		params.AttendeeUserIds = append(params.AttendeeUserIds, userID)
		params.AttendeeEmails = append(params.AttendeeEmails, string(line.Attendee.Email))
		params.AttendeeNames = append(params.AttendeeNames, line.Attendee.Name)
	}
	if len(lines) == 0 {
		return nil, nil, nil
	}
	registrations, err := o.DB.CreateRegistrations(ctx, params)
	if err != nil {
		return nil, nil, err
	}
	if res.free() {
		for i := range registrations {
			_, err = o.Badges.EmitForConfirmedRegistration(ctx, registrations[i].ID)
			if err != nil {
				return nil, nil, err
			}
			jobs.EnqueueGiftEmail(ctx, o.Jobs, &registrations[i])
		}
	}
	return registrations, lines, nil
}

// buyProducts creates the product purchase of each product line.
func (o *Operations) buyProducts(ctx context.Context, res *reservation, registrationID *uuid.UUID) ([]models.ProductPurchase, []pricedLine, error) {
	params := sqlc.CreateProductPurchasesParams{
		EditionID: res.purchase.EditionID, PurchaserID: res.purchase.PurchaserID, RegistrationID: registrationID,
		Status: models.ProductPurchaseStatusPending,
	}
	if res.free() {
		params.Status = models.ProductPurchaseStatusConfirmed
	}
	var lines []pricedLine
	for _, line := range res.lines {
		if line.ItemType != models.PurchaseItemTypeProduct {
			continue
		}
		lines = append(lines, line)
		params.VariantIds = append(params.VariantIds, line.ItemID)
		params.Quantities = append(params.Quantities, line.Quantity)
	}
	if len(lines) == 0 {
		return nil, nil, nil
	}
	products, err := o.DB.CreateProductPurchases(ctx, params)
	return products, lines, err
}

// checkOneTicketPerPerson rejects ticket lines whose attendee already holds an
// active registration in the edition (by user ID or email). Partial unique
// indexes enforce the same invariant under concurrency.
func (o *Operations) checkOneTicketPerPerson(ctx context.Context, editionID uuid.UUID, lines []pricedLine) error {
	var userIDs []uuid.UUID
	var emails []string
	for _, pl := range lines {
		if pl.ItemType != models.PurchaseItemTypeTicket {
			continue
		}
		if pl.Attendee.UserID != nil {
			userIDs = append(userIDs, *pl.Attendee.UserID)
		} else {
			emails = append(emails, string(pl.Attendee.Email))
		}
	}

	if len(userIDs) > 0 {
		existing, err := o.DB.ListActiveByEditionAndAttendees(ctx, sqlc.ListActiveByEditionAndAttendeesParams{EditionID: editionID, AttendeeUserIds: userIDs})
		if err != nil {
			return err
		}
		if len(existing) > 0 && existing[0].AttendeeUserID != nil {
			return oneTicketPerPersonError("items[].ticket.attendee.user_id", existing[0].AttendeeUserID.String())
		}
	}

	if len(emails) > 0 {
		existing, err := o.DB.ListActiveByEditionAndAttendeeEmails(ctx, sqlc.ListActiveByEditionAndAttendeeEmailsParams{EditionID: editionID, AttendeeEmails: emails})
		if err != nil {
			return err
		}
		if len(existing) > 0 {
			return oneTicketPerPersonError("items[].ticket.attendee.email", existing[0].AttendeeEmail)
		}
	}
	return nil
}

func oneTicketPerPersonError(field, message string) error {
	return fielderr.On(errs.ErrPersonHasTicket, field, message)
}
