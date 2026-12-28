package checkouts

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"univents/gen/errs"
	"univents/models"

	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/types"
)

func validatePayment(in models.CreateCheckoutRequest) error {
	var method models.CheckoutPaymentMethod
	if in.PaymentMethod != nil {
		method = *in.PaymentMethod
	}
	switch method {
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
func validateLines(items []models.CheckoutItem) error {
	if len(items) == 0 {
		return fielderr.On(errs.ErrNoItems, "items", "min=1")
	}

	seenProduct := make(map[uuid.UUID]bool, len(items))
	seenAttendee := make(map[string]bool, len(items))

	for i, line := range items {
		field := fmt.Sprintf("items[%d]", i)
		if line.Quantity < 1 {
			return fielderr.On(errs.ErrQuantityBelowOne, field+".quantity", "min=1")
		}
		switch line.ItemType {
		case models.PurchaseItemTypeTicket:
			if line.Quantity != 1 {
				return fielderr.On(errs.ErrTicketQuantity, field+".quantity", "tickets are one per person — send one line per attendee")
			}
			if line.Attendee == nil {
				return fielderr.On(errs.ErrTicketNeedsAttendee, field+".attendee", "required")
			}
			attendeeKey := "e:" + string(line.Attendee.Email.Normalize())
			if line.Attendee.UserID != nil {
				attendeeKey = "u:" + line.Attendee.UserID.String()
			}
			if seenAttendee[attendeeKey] {
				return fielderr.On(errs.ErrOneTicketPerPerson, field+".attendee", "this person already has a ticket in the cart")
			}
			seenAttendee[attendeeKey] = true
		case models.PurchaseItemTypeProduct:
			if seenProduct[line.ItemID] {
				return fielderr.On(errs.ErrDuplicateProductLine, field, "this product is already in the cart")
			}
			seenProduct[line.ItemID] = true
		default:
			return fielderr.On(errs.ErrInvalidItemType, field+".item_type", "one of ticket, product")
		}
	}

	return nil
}

// resolveAttendees resolves ticket attendees against IdentityX (outside the
// checkout tx) and deduplicates the cart:
//   - Purchaser's own email binds to purchaserID (mismatched UserID -> 400).
//   - Verified account email binds to its actor ID; unverified or unknown
//     emails stay email-only (nil UserID).
//   - Explicit UserID must match the email's actor (unknown/mismatch -> 400).
//   - Duplicate resolved attendees in the cart -> 400.
//   - IdentityX errors fail closed.
func (o *Operations) resolveAttendees(ctx context.Context, purchaserID uuid.UUID, lines []models.CheckoutItem) error {
	seen := make(map[string]bool, len(lines))
	var purchaserEmail *string
	var err error
	for i := range lines {
		line := &lines[i]
		if line.ItemType != models.PurchaseItemTypeTicket || line.Attendee == nil {
			continue
		}

		email := string(line.Attendee.Email.Normalize())
		if email == "" {
			return fielderr.On(errs.ErrTicketNeedsAttendeeEmail, fmt.Sprintf("items[%d].attendee.email", i), "required")
		}
		line.Attendee.Email = types.Email(email)

		if purchaserEmail == nil {
			purchaserEmail, err = o.purchaserEmail(ctx, purchaserID)
			if err != nil {
				return err
			}
		}
		if *purchaserEmail != "" && email == *purchaserEmail {
			if line.Attendee.UserID != nil && *line.Attendee.UserID != purchaserID {
				return fielderr.On(errs.ErrAttendeeUserMismatch, fmt.Sprintf("items[%d].attendee.user_id", i), line.Attendee.UserID.String())
			}
			line.Attendee.UserID = &purchaserID
		} else {
			err = o.resolveByEmail(ctx, purchaserID, i, line.Attendee)
			if err != nil {
				return err
			}
		}

		key := "e:" + string(line.Attendee.Email)
		if line.Attendee.UserID != nil {
			key = "u:" + line.Attendee.UserID.String()
		}
		if seen[key] {
			return fielderr.On(errs.ErrOneTicketPerPerson, fmt.Sprintf("items[%d].attendee", i), "this person already has a ticket in the cart")
		}
		seen[key] = true
	}
	return nil
}

func (o *Operations) resolveByEmail(ctx context.Context, purchaserID uuid.UUID, i int, att *models.CheckoutAttendee) error {
	actor, err := o.Accounts.GetByEmail(ctx, string(att.Email))
	switch {
	case err != nil && !errors.Is(err, identityx.ErrNoAccount):
		return err
	case errors.Is(err, identityx.ErrNoAccount) && att.UserID != nil:
		return fielderr.On(errs.ErrAttendeeEmailUnknown, fmt.Sprintf("items[%d].attendee.email", i), string(att.Email))
	case errors.Is(err, identityx.ErrNoAccount):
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
	actor, err := o.Accounts.GetByID(ctx, purchaserID)
	switch {
	case errors.Is(err, identityx.ErrNoAccount):
		return new(""), nil
	case err != nil:
		return nil, err
	case actor.Email == nil:
		return new(""), nil
	}
	return new(string(types.Email(*actor.Email).Normalize())), nil
}
