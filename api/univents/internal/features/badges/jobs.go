package badges

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"univents/assets"
	"univents/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
	"github.com/skip2/go-qrcode"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.On("badges.send_email", o.SendEmail)}
}

// queueEmail queues a badge's email, in the transaction that emits it.
func (o *Operations) queueEmail(ctx context.Context, emission *models.BadgeEmission, reg *models.Registration) {
	err := o.Queue.BadgesSendEmail(ctx, models.BadgeEmail{EmissionID: emission.ID, RegistrationID: reg.ID})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to enqueue badge email",
			slog.String("registration_id", reg.ID.String()),
			telemetry.Err(err))
	}
}

// SendEmail sends the badge email with an inline cid: QR image and
// profile link. It delivers at least once, guarded by email_sent_at: send
// errors are returned so the job carrier retries. Missing, revoked,
// already-emailed, or unconfirmed records are no-ops.
func (o *Operations) SendEmail(ctx context.Context, args models.BadgeEmail) error {
	emission, err := o.DB.GetBadgeEmission(ctx, args.EmissionID)
	if err != nil {
		return err
	}
	if emission == nil || emission.EmailSentAt != nil || emission.Status == models.BadgeEmissionStatusRevoked {
		return nil
	}

	reg, err := o.DB.GetRegistrationByID(ctx, args.RegistrationID)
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

	names, err := o.DB.GetEditionNames(ctx, reg.EditionID)
	if err != nil {
		return fmt.Errorf("badge email: %w", err)
	}

	actionURL := o.profileURL(*reg.AttendeeUserID)
	qrPNG, err := qrcode.Encode(actionURL, qrcode.Medium, 256)
	if err != nil {
		return fmt.Errorf("badge email: render QR: %w", err)
	}
	body, err := assets.Emails.Render("badge_emitted.html", assets.BadgeEmittedEmailData{
		AttendeeName: reg.AttendeeName,
		EventName:    names.EventName,
		EditionName:  names.EditionName,
		BadgeLink:    actionURL + "/badges/" + emission.ID.String(),
	})
	if err != nil {
		return fmt.Errorf("badge email: render: %w", err)
	}

	err = o.Email.SendWithInlineImage(ctx, email.Message{
		To:      []string{reg.AttendeeEmail},
		Subject: fmt.Sprintf("Your badge for %s — %s", names.EventName, names.EditionName),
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

	return o.DB.MarkBadgeEmissionEmailSent(ctx, emission.ID)
}
