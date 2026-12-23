package checkouts

import (
	"context"
	"errors"
	"sort"
	"time"
	"univents/errs"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/fielderr"
)

// reserve is the checkout transaction: locks the item rows in a
// deterministic order (no deadlocks), recomputes prices from the DB,
// enforces availability, and materializes the purchase — the purchase row,
// its purchase_items, the materialized registrations / product_purchases,
// the delayed expiry job (paid orders), and the
// one-time ws token — all in one tx. Free orders branch inside: approved +
// rows confirmed (+ badge emit), no job.
func (o *Operations) reserve(ctx context.Context, editionID, purchaserID uuid.UUID, lines []CheckoutLine, in CheckoutInput) (*reservation, error) {
	expiresAt := time.Now().UTC().Add(reservationDuration)
	var res reservation

	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		priced, err := o.lockAndPrice(ctx, editionID, lines)
		if err != nil {
			return err
		}

		err = checkNoFreeGifts(priced, purchaserID)
		if err != nil {
			return err
		}

		unavailable, err := o.checkAvailability(ctx, editionID, priced)
		if err != nil {
			return err
		}
		if len(unavailable) > 0 {
			return outOfStockError(unavailable)
		}

		// One active ticket per person per edition: reject the cart when any
		// ticket line's attendee already holds a pending/confirmed
		// registration here. The partial unique index
		// (uniq_registrations_active_per_edition_attendee) is the backstop
		// for concurrent checkouts on the same attendee.
		err = o.checkOneTicketPerPerson(ctx, editionID, priced)
		if err != nil {
			return err
		}

		total := int64(0)
		for _, pl := range priced {
			total += int64(pl.Line.Quantity) * pl.UnitPrice
		}
		free := total == 0

		purchase := &models.Purchase{
			EditionID:     editionID,
			PurchaserID:   purchaserID,
			Status:        models.PurchaseStatusPending,
			TotalCents:    total,
			Currency:      currencyBRL,
			PaymentMethod: new(string(in.PaymentMethod)),
			ExpiresAt:     expiresAt,
		}
		// Payer identity for refunds (refund plan B3): who the provider will
		// refund. The front sends payment?.payer_email ?? profile.email.
		if in.Payer.Email != "" {
			purchase.PayerEmail = new(in.Payer.Email)
		}
		if free {
			purchase.Status = models.PurchaseStatusApproved
			purchase.PaymentMethod = nil // no payment happened
		}

		created, err := o.Purchases.CreatePurchase(ctx, purchase)
		if err != nil {
			return err // unique pending-per-purchaser-edition → 409 via the registry message
		}
		res.purchase = created

		items, err := o.materialize(ctx, created, priced, free)
		if err != nil {
			return err
		}
		res.items = items

		if !free {
			err = o.enqueueExpiry(ctx, created.ID, expiresAt)
			if err != nil {
				return err
			}
		}

		raw, tokenExp, err := o.Tokens.IssueToken(ctx, created.ID, purchaserID)
		if err != nil {
			return err
		}
		res.wsToken = raw
		res.wsTokenExp = tokenExp
		res.free = free
		res.priced = priced
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// lockAndPrice loads every requested item row FOR UPDATE in a deterministic
// order (item type, then id — two checkouts locking in different orders
// could deadlock), verifies the item belongs to the edition, and computes
// the server-side unit price. The locks serialize concurrent checkouts on
// the same items before availability is checked — no oversell on the last
// unit.
func (o *Operations) lockAndPrice(ctx context.Context, editionID uuid.UUID, lines []CheckoutLine) ([]pricedLine, error) {
	sorted := append([]CheckoutLine(nil), lines...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].ItemType != sorted[j].ItemType {
			return sorted[i].ItemType < sorted[j].ItemType
		}
		return sorted[i].ItemID.String() < sorted[j].ItemID.String()
	})

	var ticketIDs, variantIDs []uuid.UUID
	seenTicket := make(map[uuid.UUID]bool)
	seenVariant := make(map[uuid.UUID]bool)
	for _, line := range sorted {
		switch line.ItemType {
		case models.PurchaseItemTypeTicket:
			if !seenTicket[line.ItemID] {
				seenTicket[line.ItemID] = true
				ticketIDs = append(ticketIDs, line.ItemID)
			}
		case models.PurchaseItemTypeProduct:
			if !seenVariant[line.ItemID] {
				seenVariant[line.ItemID] = true
				variantIDs = append(variantIDs, line.ItemID)
			}
		default:
			return nil, fielderr.On(errs.ErrInvalidItemType, "items[].item_type", string(line.ItemType))
		}
	}

	ticketsByID := make(map[uuid.UUID]models.TicketType, len(ticketIDs))
	if len(ticketIDs) > 0 {
		locked, err := o.TicketTypes.GetByIDsForUpdate(ctx, ticketIDs)
		if err != nil {
			return nil, err
		}
		for _, tt := range locked {
			ticketsByID[tt.ID] = tt
		}
	}

	variantsByID := make(map[uuid.UUID]models.ProductVariant, len(variantIDs))
	if len(variantIDs) > 0 {
		locked, err := o.Products.GetVariantsByIDsForUpdate(ctx, variantIDs)
		if err != nil {
			return nil, err
		}
		for _, v := range locked {
			variantsByID[v.ID] = v
		}
	}

	out := make([]pricedLine, 0, len(sorted))
	for _, line := range sorted {
		switch line.ItemType {
		case models.PurchaseItemTypeTicket:
			tt, ok := ticketsByID[line.ItemID]
			if !ok {
				return nil, o.mapItemLoadError(database.ErrNotFound, line)
			}
			if tt.EditionID != editionID {
				return nil, itemNotInEditionError(line)
			}
			out = append(out, pricedLine{Line: line, UnitPrice: tt.PriceCents, Base: tt.MaxQuantity, Name: tt.Name})

		case models.PurchaseItemTypeProduct:
			v, ok := variantsByID[line.ItemID]
			if !ok {
				return nil, o.mapItemLoadError(database.ErrNotFound, line)
			}
			if v.EditionID != editionID {
				return nil, itemNotInEditionError(line)
			}
			out = append(out, pricedLine{Line: line, UnitPrice: v.Price, Base: v.Stock, Name: v.Name})
		}
	}
	return out, nil
}

// checkNoFreeGifts refuses a free ticket (price 0) for anyone but the
// purchaser: gifting free tickets would let one person claim free spots
// for others. Runs after pricing (the price is read from the locked row)
// and after resolveAttendees, which ties the purchaser's own lines to
// their id.
func checkNoFreeGifts(priced []pricedLine, purchaserID uuid.UUID) error {
	for _, pl := range priced {
		if pl.Line.ItemType != models.PurchaseItemTypeTicket || pl.UnitPrice != 0 {
			continue
		}
		a := pl.Line.Attendee
		if a == nil || a.UserID == nil || *a.UserID != purchaserID {
			return fielderr.On(errs.ErrFreeTicketGift, "items[].attendee", pl.Line.ItemID.String())
		}
	}
	return nil
}

// checkAvailability reads the edition's stock position inside the tx (the
// availability ledger sums purchase_items of pending/approved purchases;
// the current purchase is not inserted yet, so it never counts itself) and
// reports the items that cannot be fully satisfied.
func (o *Operations) checkAvailability(ctx context.Context, editionID uuid.UUID, priced []pricedLine) ([]uuid.UUID, error) {
	avail, err := o.Purchases.Availability(ctx, editionID)
	if err != nil {
		return nil, err
	}
	stock := make(map[uuid.UUID]models.ItemAvailability, len(avail))
	for _, a := range avail {
		stock[a.ItemID] = a
	}

	// Several ticket lines may share a ticket type (one per attendee), so
	// the cart's demand is summed per item before it is compared to stock.
	requested := make(map[uuid.UUID]int64, len(priced))
	var order []uuid.UUID
	for _, pl := range priced {
		if _, ok := requested[pl.Line.ItemID]; !ok {
			order = append(order, pl.Line.ItemID)
		}
		requested[pl.Line.ItemID] += int64(pl.Line.Quantity)
	}

	var unavailable []uuid.UUID
	for _, id := range order {
		a, ok := stock[id]
		if !ok {
			unavailable = append(unavailable, id)
			continue
		}
		if a.BaseQuantity == nil {
			continue // unlimited — never sold out
		}
		if int64(*a.BaseQuantity)-a.ReservedQuantity < requested[id] {
			unavailable = append(unavailable, id)
		}
	}
	return unavailable, nil
}

// materialize creates the purchase_items rows and the materialized rows
// (D4), inside the checkout tx: ticket units → one registration each;
// product lines → one product_purchase (attached to the first ticket's
// registration when a ticket exists). Tickets are created FIRST regardless of
// the lock order (lockAndPrice sorts for locking; materialization needs the
// ticket registration before products attach to it). Free orders
// create rows directly in their confirmed state (+ badge emit); paid orders
// create them pending — the webhook receiver flips them on approval.
func (o *Operations) materialize(ctx context.Context, purchase *models.Purchase, priced []pricedLine, free bool) ([]models.PurchaseItem, error) {
	var ticketLines, productLines []pricedLine
	for _, pl := range priced {
		switch pl.Line.ItemType {
		case models.PurchaseItemTypeTicket:
			ticketLines = append(ticketLines, pl)
		case models.PurchaseItemTypeProduct:
			productLines = append(productLines, pl)
		}
	}

	pendingItems := make([]models.PurchaseItem, 0, len(priced))

	// Pass 1: tickets (also seeds firstTicketRegID for the product pass below).
	ticketItems, firstTicketRegID, err := o.materializeTickets(ctx, purchase, ticketLines, free)
	if err != nil {
		return nil, err
	}
	pendingItems = append(pendingItems, ticketItems...)

	// Pass 2: products.
	productItems, err := o.materializeProducts(ctx, purchase, productLines, firstTicketRegID, free)
	if err != nil {
		return nil, err
	}
	pendingItems = append(pendingItems, productItems...)

	return o.Purchases.CreatePurchaseItems(ctx, purchase.ID, pendingItems)
}

func (o *Operations) materializeTickets(ctx context.Context, purchase *models.Purchase, ticketLines []pricedLine, free bool) ([]models.PurchaseItem, *uuid.UUID, error) {
	if len(ticketLines) == 0 {
		return nil, nil, nil
	}
	status := models.RegistrationStatusPending
	if free {
		status = models.RegistrationStatusConfirmed
	}
	toCreate := make([]models.Registration, len(ticketLines))
	for i, pl := range ticketLines {
		toCreate[i] = models.Registration{
			TicketTypeID:   pl.Line.ItemID,
			AttendeeUserID: pl.Line.Attendee.UserID,
			AttendeeEmail:  pl.Line.Attendee.Email,
			AttendeeName:   pl.Line.Attendee.Name,
		}
	}
	regs, err := o.Registrations.CreateBatch(ctx, purchase.EditionID, purchase.PurchaserID, status, toCreate)
	if err != nil {
		return nil, nil, err
	}

	items := make([]models.PurchaseItem, 0, len(regs))
	var firstTicketRegID *uuid.UUID
	for i := range regs {
		reg := &regs[i]
		if firstTicketRegID == nil {
			firstTicketRegID = &reg.ID
		}
		if free {
			// A free ticket is confirmed at checkout — emit its badge.
			_, err := o.Badges.EmitForConfirmedRegistration(ctx, reg.ID)
			if err != nil {
				return nil, nil, err
			}
			// Email-only free gift: schedule the gifted-ticket email in the
			// same tx (accountless recipients get the claim instructions;
			// the badge itself is deferred until they claim).
			o.enqueueGiftEmail(ctx, reg)
		}
		items = append(items, models.PurchaseItem{
			PurchaseID:     purchase.ID,
			ItemType:       models.PurchaseItemTypeTicket,
			ItemID:         ticketLines[i].Line.ItemID,
			Quantity:       1,
			UnitPriceCents: ticketLines[i].UnitPrice,
			RegistrationID: &reg.ID,
		})
	}
	return items, firstTicketRegID, nil
}

func (o *Operations) materializeProducts(ctx context.Context, purchase *models.Purchase, productLines []pricedLine, firstTicketRegID *uuid.UUID, free bool) ([]models.PurchaseItem, error) {
	if len(productLines) == 0 {
		return nil, nil
	}
	status := models.ProductPurchaseStatusPending
	if free {
		status = models.ProductPurchaseStatusConfirmed
	}
	toCreate := make([]models.ProductPurchase, len(productLines))
	for i, pl := range productLines {
		toCreate[i] = models.ProductPurchase{
			VariantID: pl.Line.ItemID,
			Quantity:  pl.Line.Quantity,
		}
	}
	pps, err := o.ProductPurchases.CreateProductPurchases(ctx, purchase.EditionID, purchase.PurchaserID, firstTicketRegID, status, toCreate)
	if err != nil {
		return nil, err
	}
	items := make([]models.PurchaseItem, 0, len(pps))
	for i := range pps {
		ppID := new(pps[i].ID)
		items = append(items, models.PurchaseItem{
			PurchaseID:        purchase.ID,
			ItemType:          models.PurchaseItemTypeProduct,
			ItemID:            productLines[i].Line.ItemID,
			Quantity:          productLines[i].Line.Quantity,
			UnitPriceCents:    productLines[i].UnitPrice,
			ProductPurchaseID: ppID,
		})
	}
	return items, nil
}

// activeRegistrationFor returns the attendee's active registration in the
// edition, or nil when they hold none. The repo returns an absent row as
// database.ErrNotFound; here, "no ticket" is a normal state — the one-ticket check
// and the my-ticket read both fall back to it.
func (o *Operations) activeRegistrationFor(ctx context.Context, editionID, attendeeID uuid.UUID) (*models.Registration, error) {
	reg, err := o.Registrations.GetActiveByEditionAndAttendee(ctx, editionID, attendeeID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			//nolint:nilnil // holds no ticket is a normal state, not an error
			return nil, nil
		}
		return nil, err
	}
	return reg, nil
}

// checkOneTicketPerPerson enforces the one-ticket-per-person rule inside
// the checkout tx: every ticket line's attendee must not already hold an
// active (pending or confirmed) registration in the edition — for
// themselves or as a gifted recipient. Attendees with an account are
// checked by user id; accountless (email-only) recipients by email. The
// clean 409 comes from this pre-check; the partial unique indexes
// (uniq_registrations_active_per_edition_attendee / _email_per_edition)
// are the backstop that catch two concurrent checkouts racing on the same
// attendee atomically.
func (o *Operations) checkOneTicketPerPerson(ctx context.Context, editionID uuid.UUID, priced []pricedLine) error {
	var userIDs []uuid.UUID
	var emails []string
	for _, pl := range priced {
		if pl.Line.ItemType != models.PurchaseItemTypeTicket {
			continue
		}
		if pl.Line.Attendee.UserID != nil {
			userIDs = append(userIDs, *pl.Line.Attendee.UserID)
		} else {
			emails = append(emails, pl.Line.Attendee.Email)
		}
	}

	if len(userIDs) > 0 {
		existing, err := o.Registrations.ListActiveByEditionAndAttendees(ctx, editionID, userIDs)
		if err != nil {
			return err
		}
		if len(existing) > 0 && existing[0].AttendeeUserID != nil {
			return oneTicketPerPersonError("items[].ticket.attendee.user_id", existing[0].AttendeeUserID.String())
		}
	}

	if len(emails) > 0 {
		existing, err := o.Registrations.ListActiveByEditionAndAttendeeEmails(ctx, editionID, emails)
		if err != nil {
			return err
		}
		if len(existing) > 0 {
			return oneTicketPerPersonError("items[].ticket.attendee.email", existing[0].AttendeeEmail)
		}
	}
	return nil
}

// oneTicketPerPersonError is the clean 409 for a cart/DB violation of the
// one-ticket-per-person rule.
func oneTicketPerPersonError(field, message string) error {
	return fielderr.On(errs.ErrPersonHasTicket, field, message)
}
