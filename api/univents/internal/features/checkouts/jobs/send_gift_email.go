package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/telemetry"

	"univents/assets"
	"univents/models"
	"univents/ports"
)

// EmailSender is the SMTP send seam. Satisfied by *email.Client; mocked in
// tests.
type EmailSender interface {
	Send(ctx context.Context, msg email.Message) error
}

// SendGiftEmailArgs is the `gifts.send_email` job: email the accountless
// recipient of a paid gift, telling them they were gifted a ticket and to
// create an account under the gifted email to claim it (the claim ties the
// ticket to their account and emits the deferred badge). Enqueued in the
// same tx that confirms the registration (webhook approval / free order),
// so the email never goes out for an abandoned reservation.
type SendGiftEmailArgs struct {
	RegistrationID uuid.UUID `json:"registration_id"`
}

func (SendGiftEmailArgs) Kind() string { return "gifts.send_email" }

// SendGiftEmailWorker sends the gifted-ticket email. Skips registrations
// whose attendee already has an account (claim beat the job — they'll get
// the badge email instead) or that are no longer confirmed. Send errors are
// returned so the job carrier retries with backoff.
type SendGiftEmailWorker struct {
	registrations ports.RegistrationRepo
	editions      ports.EditionRepo
	events        ports.EventRepo
	ticketTypes   ports.TicketTypeRepo
	email         EmailSender
	appURL        string
}

func NewSendGiftEmailWorker(
	registrations ports.RegistrationRepo,
	editions ports.EditionRepo,
	events ports.EventRepo,
	ticketTypes ports.TicketTypeRepo,
	email EmailSender,
	appURL string,
) *SendGiftEmailWorker {
	return &SendGiftEmailWorker{
		registrations: registrations,
		editions:      editions,
		events:        events,
		ticketTypes:   ticketTypes,
		email:         email,
		appURL:        appURL,
	}
}

// Work sends the email. Idempotent in effect: once the recipient claims
// (attendee_user_id set), the registration no longer matches and a retry is
// a no-op.
func (w *SendGiftEmailWorker) Work(ctx context.Context, args SendGiftEmailArgs) error {
	reg, err := w.registrations.GetByID(ctx, args.RegistrationID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			// Enqueued inside the confirming tx, before commit: a rolled-back
			// tx leaves a job for a registration that never existed.
			return nil
		}
		return err // the database is unreachable — retry
	}
	if reg.AttendeeUserID != nil {
		// Claimed before the job ran — they have an account now; the badge
		// email covers the confirmation. No gift email needed.
		telemetry.Log().InfoContext(ctx, "gift email skipped: recipient already has an account",
			slog.String("registration_id", reg.ID.String()))
		return nil
	}
	if reg.Status != models.RegistrationStatusConfirmed {
		// Not confirmed (shouldn't happen — enqueued on confirm), nothing to
		// announce; a refund/expiry would make this a stale announce.
		return nil
	}

	edition, err := w.editions.GetByID(ctx, reg.EditionID)
	if err != nil {
		return err
	}
	event, err := w.events.GetByID(ctx, edition.EventID)
	if err != nil {
		return err
	}
	ticketType, err := w.ticketTypes.GetByID(ctx, reg.TicketTypeID)
	if err != nil {
		return err
	}

	body, err := assets.RenderTicketGiftedEmail(assets.TicketGiftedEmailData{
		RecipientName:  reg.AttendeeName,
		RecipientEmail: reg.AttendeeEmail,
		EventName:      event.FullName,
		EditionName:    edition.Name,
		TicketTypeName: ticketType.Name,
		// The claim is lazy: the event page's my-ticket read ties the
		// ticket to the logged-in account and emits the deferred badge.
		ClaimLink: strings.TrimRight(w.appURL, "/") + "/events/" + event.Slug,
	})
	if err != nil {
		return err
	}

	err = w.email.Send(ctx, email.Message{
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
		return err
	}
	return nil
}
