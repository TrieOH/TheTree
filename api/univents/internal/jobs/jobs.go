// Package jobs is Univents' background work: the handlers, and the one
// declaration of which jobs exist. Univents has no periodic jobs; delayed
// jobs are enqueued with EnqueueAfter.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"univents/assets"
	"univents/internal/notify"
	"univents/internal/purchasing"
	"univents/internal/sqlc"
	"univents/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"

	"github.com/skip2/go-qrcode"
)

// EmailSender delivers Univents' emails.
type EmailSender interface {
	Send(ctx context.Context, msg email.Message) error
	SendWithInlineImage(ctx context.Context, msg email.Message, images ...email.InlineImage) error
}

type Deps struct {
	DB         *sqlc.DB
	Tx         database.TxRunner
	Email      EmailSender
	Changes    notify.Publisher
	AppURL     string
	HmacSecret string
}

func Registry(d Deps) *libjobs.Registry {
	reg := libjobs.NewRegistry()
	libjobs.Register(reg, d.expirePurchase)
	libjobs.Register(reg, d.sendBadgeEmail)
	libjobs.Register(reg, d.sendGiftEmail)
	libjobs.Register(reg, d.grantEditionCerts)
	libjobs.Register(reg, d.grantProgramCerts)
	// TODO: schedule GrantCertsForEdition on edition end and GrantCertsForOccurrence on occurrence end
	return reg
}

// profileURL is an attendee's public profile on the Univents front.
func (d Deps) profileURL(userID uuid.UUID) string {
	return strings.TrimRight(d.AppURL, "/") + "/profile/" + userID.String()
}

// ExpirePurchaseArgs expires a pending purchase at its deadline without
// cancelling the Payssage intent (PIX self-expires; late card approval is
// handled by webhook).
type ExpirePurchaseArgs struct {
	PurchaseID uuid.UUID `json:"purchase_id"`
}

func (ExpirePurchaseArgs) Kind() string { return "purchases.expire" }

// expirePurchase idempotently expires a pending purchase, freeing its stock
// and publishing notifications.
func (d Deps) expirePurchase(ctx context.Context, args ExpirePurchaseArgs) error {
	purchase, err := d.DB.GetPurchaseByID(ctx, args.PurchaseID)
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

	items, err := d.DB.ListPurchaseItemsByPurchase(ctx, purchase.ID)
	if err != nil {
		return err
	}
	var expired *models.Purchase
	err = d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		expired, err = d.DB.UpdatePurchaseStatusIf(ctx, sqlc.UpdatePurchaseStatusIfParams{
			ID: purchase.ID, FromStatus: models.PurchaseStatusPending, ToStatus: models.PurchaseStatusExpired,
		})
		if err != nil || expired == nil {
			return err
		}
		_, err = purchasing.Move(ctx, d.DB, items, models.RegistrationStatusExpired, models.ProductPurchaseStatusExpired)
		return err
	})
	// The webhook may have settled the purchase meanwhile: then nothing
	// expired, and nobody is told so.
	if err != nil || expired == nil {
		return err
	}

	d.Changes.Stock(ctx, purchase.EditionID, purchasing.ItemIDs(items)...)
	d.Changes.Purchase(ctx, expired)
	return nil
}

// txCommitDelay holds an email enqueued inside a transaction back long enough
// for that to commit. On rollback the job finds no confirmed registration and
// does nothing.
const txCommitDelay = 30 * time.Second

// SendBadgeEmailArgs emails an attendee the badge of a confirmed ticket.
type SendBadgeEmailArgs struct {
	EmissionID     uuid.UUID `json:"emission_id"`
	RegistrationID uuid.UUID `json:"registration_id"`
}

func (SendBadgeEmailArgs) Kind() string { return "badges.send_email" }

// EnqueueBadgeEmail schedules a badge's email, from inside the transaction
// that emits it.
func EnqueueBadgeEmail(ctx context.Context, q libjobs.DelayedEnqueuer, emission *models.BadgeEmission, reg *models.Registration) {
	err := q.EnqueueAfter(ctx, SendBadgeEmailArgs{EmissionID: emission.ID, RegistrationID: reg.ID}, txCommitDelay)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to enqueue badge email",
			slog.String("registration_id", reg.ID.String()),
			telemetry.Err(err))
	}
}

// sendBadgeEmail sends the badge email with an inline cid: QR image and
// profile link. It delivers at least once, guarded by email_sent_at: send
// errors are returned so the job carrier retries. Missing, revoked,
// already-emailed, or unconfirmed records are no-ops.
func (d Deps) sendBadgeEmail(ctx context.Context, args SendBadgeEmailArgs) error {
	emission, err := d.DB.GetBadgeEmission(ctx, args.EmissionID)
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if emission.EmailSentAt != nil || emission.Status == models.BadgeEmissionStatusRevoked {
		return nil
	}

	reg, err := d.DB.GetRegistrationByID(ctx, args.RegistrationID)
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if reg.Status != models.RegistrationStatusConfirmed || reg.AttendeeUserID == nil {
		telemetry.Log().InfoContext(ctx, "badge email skipped: registration not confirmed or attendee has no account",
			slog.String("registration_id", reg.ID.String()))
		return nil
	}

	edition, event, err := d.eventOf(ctx, reg.EditionID)
	if err != nil {
		return fmt.Errorf("badge email: %w", err)
	}

	actionURL := d.profileURL(*reg.AttendeeUserID)
	qrPNG, err := qrcode.Encode(actionURL, qrcode.Medium, 256)
	if err != nil {
		return fmt.Errorf("badge email: render QR: %w", err)
	}
	body, err := assets.Emails.Render("badge_emitted.html", assets.BadgeEmittedEmailData{
		AttendeeName: reg.AttendeeName,
		EventName:    event.FullName,
		EditionName:  edition.Name,
		BadgeLink:    actionURL + "/badges/" + emission.ID.String(),
	})
	if err != nil {
		return fmt.Errorf("badge email: render: %w", err)
	}

	err = d.Email.SendWithInlineImage(ctx, email.Message{
		To:      []string{reg.AttendeeEmail},
		Subject: fmt.Sprintf("Your badge for %s — %s", event.FullName, edition.Name),
		Body:    body,
		HTML:    true,
	}, email.InlineImage{
		ContentID: "badge-qr",
		MIMEType:  "image/png",
		Data:      qrPNG,
	})
	if err != nil {
		return fmt.Errorf("badge email: send: %w", err)
	}

	return d.DB.MarkBadgeEmissionEmailSent(ctx, emission.ID)
}

// SendGiftEmailArgs emails the accountless recipient of a confirmed gifted
// ticket with claim instructions.
type SendGiftEmailArgs struct {
	RegistrationID uuid.UUID `json:"registration_id"`
}

func (SendGiftEmailArgs) Kind() string { return "gifts.send_email" }

// EnqueueGiftEmail schedules the gifted-ticket email of an accountless
// recipient, from inside the transaction that confirms the ticket. Account
// holders are skipped.
func EnqueueGiftEmail(ctx context.Context, q libjobs.DelayedEnqueuer, reg *models.Registration) {
	if reg.AttendeeUserID != nil {
		return
	}
	err := q.EnqueueAfter(ctx, SendGiftEmailArgs{RegistrationID: reg.ID}, txCommitDelay)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to enqueue gift email",
			slog.String("registration_id", reg.ID.String()),
			telemetry.Err(err))
	}
}

// sendGiftEmail sends the gifted-ticket email, skipping registrations that
// are already claimed or no longer confirmed.
func (d Deps) sendGiftEmail(ctx context.Context, args SendGiftEmailArgs) error {
	reg, err := d.DB.GetRegistrationByID(ctx, args.RegistrationID)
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

	edition, event, err := d.eventOf(ctx, reg.EditionID)
	if err != nil {
		return err
	}
	ticketType, err := d.DB.GetTicketTypeByID(ctx, reg.TicketTypeID)
	if err != nil {
		return err
	}

	body, err := assets.Emails.Render("ticket_gifted.html", assets.TicketGiftedEmailData{
		RecipientName:  reg.AttendeeName,
		RecipientEmail: reg.AttendeeEmail,
		EventName:      event.FullName,
		EditionName:    edition.Name,
		TicketTypeName: ticketType.Name,
		ClaimLink:      strings.TrimRight(d.AppURL, "/") + "/events/" + event.Slug,
	})
	if err != nil {
		return err
	}

	err = d.Email.Send(ctx, email.Message{
		To:      []string{reg.AttendeeEmail},
		Subject: fmt.Sprintf("You received a gifted ticket for %s — %s", event.FullName, edition.Name),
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

// eventOf is an edition and the event it belongs to.
func (d Deps) eventOf(ctx context.Context, editionID uuid.UUID) (*models.Edition, *models.Event, error) {
	edition, err := d.DB.GetEditionByID(ctx, editionID)
	if err != nil {
		return nil, nil, err
	}
	event, err := d.DB.GetEventByID(ctx, edition.EventID)
	return edition, event, err
}
