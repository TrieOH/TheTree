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

type EmailSender interface {
	Send(ctx context.Context, msg email.Message) error
}

// SendGiftEmailArgs emails the accountless recipient of a confirmed gifted
// ticket with claim instructions.
type SendGiftEmailArgs struct {
	RegistrationID uuid.UUID `json:"registration_id"`
}

func (SendGiftEmailArgs) Kind() string { return "gifts.send_email" }

// SendGiftEmailWorker sends the gifted-ticket email, skipping registrations
// that are already claimed or no longer confirmed.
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

func (w *SendGiftEmailWorker) Work(ctx context.Context, args SendGiftEmailArgs) error {
	reg, err := w.registrations.GetByID(ctx, args.RegistrationID)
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
		ClaimLink:      strings.TrimRight(w.appURL, "/") + "/events/" + event.Slug,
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
