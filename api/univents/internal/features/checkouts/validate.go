package checkouts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"univents/errs"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/fielderr"
)

func (o *Operations) validatePayment(in CheckoutInput) error {
	switch in.PaymentMethod {
	case models.CheckoutPaymentMethodPix:
		return nil
	case models.CheckoutPaymentMethodCreditCard, models.CheckoutPaymentMethodDebitCard:
		if in.CardToken == nil || *in.CardToken == "" {
			return fielderr.On(errs.ErrCardTokenRequired, "card_token", "required")
		}
		if in.PaymentMethodID == nil || *in.PaymentMethodID == "" {
			return fielderr.On(errs.ErrPaymentMethodIDRequired, "payment_method_id", "required")
		}
		if in.Installments != nil && *in.Installments < 1 {
			return fielderr.On(errs.ErrInstallmentsBelowOne, "installments", "min=1")
		}
		return nil
	default:
		return fielderr.On(errs.ErrInvalidPaymentMethod, "payment_method", "one of pix, credit_card, debit_card")
	}
}

// validateLines enforces the cart shape: quantity > 0; ticket lines are
// one-per-person (quantity 1 + an attendee — gifting sends one line per
// person, so the same ticket type may repeat); product lines are unique
// per item. Programs aren't sold: a program_occurrence line is an invalid
// item type (people join programs through the free sign-up).
func (o *Operations) validateLines(items []CheckoutLine) ([]CheckoutLine, error) {
	if len(items) == 0 {
		return nil, fielderr.On(errs.ErrNoItems, "items", "min=1")
	}

	seenProduct := make(map[uuid.UUID]bool, len(items))
	seenAttendee := make(map[string]bool, len(items))

	for i, line := range items {
		field := fmt.Sprintf("items[%d]", i)
		if line.Quantity < 1 {
			return nil, fielderr.On(errs.ErrQuantityBelowOne, field+".quantity", "min=1")
		}
		switch line.ItemType {
		case models.PurchaseItemTypeTicket:
			if line.Quantity != 1 {
				return nil, fielderr.On(errs.ErrTicketQuantity, field+".quantity", "tickets are one per person — send one line per attendee")
			}
			if line.Attendee == nil {
				return nil, fielderr.On(errs.ErrTicketNeedsAttendee, field+".attendee", "required")
			}
			attendeeKey := "e:" + strings.ToLower(strings.TrimSpace(line.Attendee.Email))
			if line.Attendee.UserID != nil {
				attendeeKey = "u:" + line.Attendee.UserID.String()
			}
			if seenAttendee[attendeeKey] {
				return nil, fielderr.On(errs.ErrOneTicketPerPerson, field+".attendee", "this person already has a ticket in the cart")
			}
			seenAttendee[attendeeKey] = true
		case models.PurchaseItemTypeProduct:
			if seenProduct[line.ItemID] {
				return nil, fielderr.On(errs.ErrDuplicateProductLine, field, "this product is already in the cart")
			}
			seenProduct[line.ItemID] = true
		default:
			return nil, fielderr.On(errs.ErrInvalidItemType, field+".item_type", "one of ticket, product")
		}
	}

	return items, nil
}

// resolveAttendees resolves ticket attendees against IdentityX (outside the
// checkout tx) and deduplicates the cart:
//   - Purchaser's own email binds to purchaserID (mismatched UserID -> 400).
//   - Verified account email binds to its actor ID; unverified or unknown
//     emails stay email-only (nil UserID).
//   - Explicit UserID must match the email's actor (unknown/mismatch -> 400).
//   - Duplicate resolved attendees in the cart -> 400.
//   - IdentityX errors fail closed.
func (o *Operations) resolveAttendees(ctx context.Context, purchaserID uuid.UUID, lines []CheckoutLine) ([]CheckoutLine, error) {
	out := append([]CheckoutLine(nil), lines...)
	seen := make(map[string]bool, len(out))
	var purchaserEmail *string
	var err error
	for i := range out {
		line := &out[i]
		if line.ItemType != models.PurchaseItemTypeTicket || line.Attendee == nil {
			continue
		}

		email := strings.TrimSpace(strings.ToLower(line.Attendee.Email))
		if email == "" {
			return nil, fielderr.On(errs.ErrTicketNeedsAttendeeEmail, fmt.Sprintf("items[%d].attendee.email", i), "required")
		}
		line.Attendee.Email = email

		if purchaserEmail == nil {
			purchaserEmail, err = o.purchaserEmail(ctx, purchaserID)
			if err != nil {
				return nil, err
			}
		}
		if *purchaserEmail != "" && email == *purchaserEmail {
			if line.Attendee.UserID != nil && *line.Attendee.UserID != purchaserID {
				return nil, fielderr.On(errs.ErrAttendeeUserMismatch, fmt.Sprintf("items[%d].attendee.user_id", i), line.Attendee.UserID.String())
			}
			line.Attendee.UserID = &purchaserID
		} else {
			err = o.resolveByEmail(ctx, purchaserID, i, line.Attendee)
			if err != nil {
				return nil, err
			}
		}

		key := "e:" + line.Attendee.Email
		if line.Attendee.UserID != nil {
			key = "u:" + line.Attendee.UserID.String()
		}
		if seen[key] {
			return nil, fielderr.On(errs.ErrOneTicketPerPerson, fmt.Sprintf("items[%d].attendee", i), "this person already has a ticket in the cart")
		}
		seen[key] = true
	}
	return out, nil
}

func (o *Operations) resolveByEmail(ctx context.Context, purchaserID uuid.UUID, i int, att *Attendee) error {
	actor, err := o.Actors.GetByEmail(ctx, att.Email)
	switch {
	case err != nil && !errors.Is(err, ports.ErrActorNotFound):
		return err
	case errors.Is(err, ports.ErrActorNotFound) && att.UserID != nil:
		return fielderr.On(errs.ErrAttendeeEmailUnknown, fmt.Sprintf("items[%d].attendee.email", i), att.Email)
	case errors.Is(err, ports.ErrActorNotFound):
	case actor.VerifiedAt == nil && actor.ID != purchaserID:
		if att.UserID != nil && *att.UserID != actor.ID {
			return fielderr.On(errs.ErrAttendeeUserMismatch, fmt.Sprintf("items[%d].attendee.user_id", i), att.UserID.String())
		}
		att.UserID = nil
	case att.UserID == nil:
		att.UserID = &actor.ID
	case actor.ID != *att.UserID:
		return fielderr.On(errs.ErrAttendeeUserMismatch, fmt.Sprintf("items[%d].attendee.user_id", i), att.UserID.String())
	}
	return nil
}

func (o *Operations) purchaserEmail(ctx context.Context, purchaserID uuid.UUID) (*string, error) {
	actor, err := o.Actors.GetByID(ctx, purchaserID)
	switch {
	case errors.Is(err, ports.ErrActorNotFound):
		return new(""), nil
	case err != nil:
		return nil, err
	case actor.Email == nil:
		return new(""), nil
	}
	return new(strings.TrimSpace(strings.ToLower(*actor.Email))), nil
}
