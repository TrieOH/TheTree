package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"uuid"

	"github.com/skip2/go-qrcode"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/telemetry"

	"univents/assets"
	"univents/models"
	"univents/ports"
)

type EmailSender interface {
	SendWithInlineImage(ctx context.Context, msg email.Message, images ...email.InlineImage) error
}

type SendBadgeEmailArgs struct {
	EmissionID     uuid.UUID `json:"emission_id"`
	RegistrationID uuid.UUID `json:"registration_id"`
}

func (SendBadgeEmailArgs) Kind() string { return "badges.send_email" }

// SendBadgeEmailWorker delivers the badge email at-least-once, guarded by
// email_sent_at. Send errors are returned so the job carrier retries.
type SendBadgeEmailWorker struct {
	registrations ports.RegistrationRepo
	emissions     ports.BadgeEmissionRepo
	editions      ports.EditionRepo
	events        ports.EventRepo
	email         EmailSender
	appURL        string
}

func NewSendBadgeEmailWorker(
	registrations ports.RegistrationRepo,
	emissions ports.BadgeEmissionRepo,
	editions ports.EditionRepo,
	events ports.EventRepo,
	email EmailSender,
	appURL string,
) *SendBadgeEmailWorker {
	return &SendBadgeEmailWorker{
		registrations: registrations,
		emissions:     emissions,
		editions:      editions,
		events:        events,
		email:         email,
		appURL:        appURL,
	}
}

// Work sends the badge email with an inline cid: QR image and profile link.
// Missing, revoked, already-emailed, or unconfirmed records are no-ops.
func (w *SendBadgeEmailWorker) Work(ctx context.Context, args SendBadgeEmailArgs) error {
	emission, err := w.emissions.GetEmission(ctx, args.EmissionID)
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if emission.EmailSentAt != nil || emission.Status == models.BadgeEmissionStatusRevoked {
		return nil
	}

	reg, err := w.registrations.GetByID(ctx, args.RegistrationID)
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

	edition, err := w.editions.GetByID(ctx, reg.EditionID)
	if err != nil {
		return fmt.Errorf("badge email: get edition: %w", err)
	}
	event, err := w.events.GetByID(ctx, edition.EventID)
	if err != nil {
		return fmt.Errorf("badge email: get event: %w", err)
	}

	actionURL := strings.TrimRight(w.appURL, "/") + "/profile/" + reg.AttendeeUserID.String()
	qrPNG, err := qrcode.Encode(actionURL, qrcode.Medium, 256)
	if err != nil {
		return fmt.Errorf("badge email: render QR: %w", err)
	}

	body, err := assets.RenderBadgeEmittedEmail(assets.BadgeEmittedEmailData{
		AttendeeName: reg.AttendeeName,
		EventName:    event.FullName,
		EditionName:  edition.Name,
		BadgeLink:    actionURL + "/badges/" + emission.ID.String(),
	})
	if err != nil {
		return fmt.Errorf("badge email: render: %w", err)
	}

	err = w.email.SendWithInlineImage(ctx, email.Message{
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

	return w.emissions.MarkEmailSent(ctx, emission.ID)
}
