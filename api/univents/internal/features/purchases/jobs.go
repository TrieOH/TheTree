package purchases

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"univents/assets"
	"univents/gen/db"
	"univents/gen/jobs"
	"univents/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	kitjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

func (o *Operations) Jobs() kitjobs.List {
	return kitjobs.List{
		kitjobs.On("purchases.expire", o.Expire),
		kitjobs.On("gifts.send_email", o.SendGiftEmail),
	}
}

// Expire idempotently expires a pending purchase at its deadline, freeing its
// stock and publishing what changed. It doesn't cancel the Payssage intent: a
// PIX expires by itself, and the webhook handles a late card approval.
func (o *Operations) Expire(ctx context.Context, args models.PurchaseExpiry) error {
	purchase, err := o.DB.GetPurchaseByID(ctx, args.PurchaseID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil
		}
		return err
	}
	if purchase.Status != models.PurchaseStatusPending {
		telemetry.Log().InfoContext(ctx, "expiry: purchase not pending — no-op",
			slog.String("purchase_id", purchase.ID.String()),
			slog.String("status", string(purchase.Status)))
		return nil
	}

	items, err := o.DB.ListPurchaseItemsByPurchase(ctx, purchase.ID)
	if err != nil {
		return err
	}
	expired, err := o.DB.InTx(ctx, func(ctx context.Context) (*models.Purchase, error) {
		expired, err := o.DB.UpdatePurchaseStatusIf(ctx, db.UpdatePurchaseStatusIfParams{
			ID: purchase.ID, FromStatus: models.PurchaseStatusPending, ToStatus: models.PurchaseStatusExpired,
		})
		if err != nil || expired == nil {
			return expired, err
		}
		_, err = Move(ctx, o.DB, items, models.RegistrationStatusExpired, models.ProductPurchaseStatusExpired)
		return expired, err
	})
	// The webhook may have settled the purchase meanwhile: then nothing
	// expired, and nobody is told so.
	if err != nil || expired == nil {
		return err
	}

	o.Changes.Publish(ctx, models.StockChanged(purchase.EditionID, ItemIDs(items)...))
	o.Changes.Publish(ctx, models.PurchaseChanged(expired))
	return nil
}

// QueueGiftEmail queues the gifted-ticket email of an accountless recipient, in
// the transaction that confirms the ticket. Account holders are skipped.
func QueueGiftEmail(ctx context.Context, queue *jobs.Queue, reg *models.Registration) {
	if reg.AttendeeUserID != nil {
		return
	}
	err := queue.GiftsSendEmail(ctx, models.GiftEmail{RegistrationID: reg.ID})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to enqueue gift email",
			slog.String("registration_id", reg.ID.String()),
			telemetry.Err(err))
	}
}

// SendGiftEmail sends the gifted-ticket email, skipping registrations that
// are already claimed or no longer confirmed.
func (o *Operations) SendGiftEmail(ctx context.Context, args models.GiftEmail) error {
	reg, err := o.DB.GetRegistrationByID(ctx, args.RegistrationID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil
		}
		return err
	}
	if reg.AttendeeUserID != nil {
		telemetry.Log().InfoContext(ctx, "gift email skipped: recipient already has an account",
			slog.String("registration_id", reg.ID.String()))
		return nil
	}
	if reg.Status != models.RegistrationStatusConfirmed {
		return nil
	}

	names, err := o.DB.GetEditionNames(ctx, reg.EditionID)
	if err != nil {
		return err
	}
	ticketType, err := o.DB.GetTicketTypeByID(ctx, reg.TicketTypeID)
	if err != nil {
		return err
	}

	body, err := assets.Emails.Render("ticket_gifted.html", assets.TicketGiftedEmailData{
		RecipientName:  reg.AttendeeName,
		RecipientEmail: reg.AttendeeEmail,
		EventName:      names.EventName,
		EditionName:    names.EditionName,
		TicketTypeName: ticketType.Name,
		ClaimLink:      strings.TrimRight(o.AppURL, "/") + "/events/" + names.EventSlug,
	})
	if err != nil {
		return err
	}

	err = o.Email.Send(ctx, email.Message{
		To:      []string{reg.AttendeeEmail},
		Subject: fmt.Sprintf("You received a gifted ticket for %s — %s", names.EventName, names.EditionName),
		Body:    body,
		HTML:    true,
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to send gifted-ticket email",
			slog.String("registration_id", reg.ID.String()),
			slog.String("to", reg.AttendeeEmail),
			telemetry.Err(err))
	}
	return err
}
