package jobs

import (
	"context"
	"fmt"
	"lib/crypto"
	"log/slog"
	"univents/assets"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/telemetry"
)

type GrantCertsForEditionArgs struct {
	EditionID uuid.UUID `json:"edition_id"`
}

func (GrantCertsForEditionArgs) Kind() string { return "cert.grant_edition" }

type GrantCertsForOccurrenceArgs struct {
	EditionID uuid.UUID `json:"edition_id"`
	ProgramID uuid.UUID `json:"program_id"`
}

func (GrantCertsForOccurrenceArgs) Kind() string { return "cert.grant_occurrence" }

func (d Deps) grantEditionCerts(ctx context.Context, args GrantCertsForEditionArgs) error {
	return granted(ctx, "edition "+args.EditionID.String(), d.emitEditionCerts(ctx, args.EditionID))
}

func (d Deps) grantProgramCerts(ctx context.Context, args GrantCertsForOccurrenceArgs) error {
	return granted(ctx, "program "+args.ProgramID.String(), d.emitProgramCerts(ctx, args.EditionID, args.ProgramID))
}

// granted is the job's error: what failed is logged one by one, and the job
// fails so its carrier retries.
func granted(ctx context.Context, what string, errs []grantCertsError) error {
	for _, e := range errs {
		telemetry.Log().WarnContext(ctx, "cert emission had errors",
			slog.String("user_id", e.UserID.String()),
			slog.String("error", e.Error),
		)
	}
	if len(errs) > 0 {
		return fmt.Errorf("cert emission for %s had %d errors", what, len(errs))
	}
	return nil
}

type grantCertsError struct {
	UserID uuid.UUID `json:"user_id"`
	Error  string    `json:"error"`
}

func (d Deps) emitEditionCerts(ctx context.Context, editionID uuid.UUID) []grantCertsError {
	template := d.findTemplate(ctx, editionID, nil)

	attendees, err := d.DB.ListDistinctRegistrationsByEdition(ctx, editionID)
	if err != nil {
		return []grantCertsError{{UserID: uuid.Nil(), Error: fmt.Sprintf("failed to list attendees: %v", err)}}
	}

	var templateID *uuid.UUID
	if template != nil {
		templateID = &template.ID
	}

	eligible := make([]models.CertEligibleAttendee, 0, len(attendees))
	for _, a := range attendees {
		if a.UserID == uuid.Nil() {
			continue
		}
		hasCert, err := d.DB.HasCertForRegistration(ctx, sqlc.HasCertForRegistrationParams{RegistrationID: a.RegistrationID, TemplateID: templateID})
		if err != nil {
			d.recordEmissionError(ctx, editionID, a.UserID, templateID, nil, fmt.Sprintf("failed to check existing cert: %v", err))
			continue
		}
		if hasCert {
			continue
		}
		eligible = append(eligible, a)
	}

	// TODO: in the future, require check-in for edition attendance certs (not just confirmed registration)
	return d.emitCerts(ctx, editionID, template, eligible, nil)
}

func (d Deps) emitProgramCerts(ctx context.Context, editionID, programID uuid.UUID) []grantCertsError {
	template := d.findTemplate(ctx, editionID, &programID)

	participants, err := d.DB.ListDistinctParticipantsByProgram(ctx, programID)
	if err != nil {
		return []grantCertsError{{UserID: uuid.Nil(), Error: fmt.Sprintf("failed to list participants: %v", err)}}
	}

	eligible := make([]models.CertEligibleAttendee, 0, len(participants))
	for _, p := range participants {
		if p.UserID == uuid.Nil() {
			continue
		}
		hasCert, err := d.DB.HasCertForProgram(ctx, sqlc.HasCertForProgramParams{UserID: p.UserID, ProgramID: &programID})
		if err != nil {
			d.recordEmissionError(ctx, editionID, p.UserID, nil, &programID, fmt.Sprintf("failed to check existing cert: %v", err))
			continue
		}
		if hasCert {
			continue
		}
		eligible = append(eligible, p)
	}

	return d.emitCerts(ctx, editionID, template, eligible, &programID)
}

func (d Deps) findTemplate(ctx context.Context, editionID uuid.UUID, programID *uuid.UUID) *models.CertificationTemplate {
	templates, err := d.DB.ListCertificationTemplatesByEditionForEmission(ctx, editionID)
	if err != nil || len(templates) == 0 {
		return nil
	}
	if programID == nil {
		for _, t := range templates {
			if t.Kind == models.CertificationTemplateKindEditionAttendance {
				return &t
			}
		}
		return nil
	}

	var candidateIDs []uuid.UUID
	byID := make(map[uuid.UUID]models.CertificationTemplate)
	for _, t := range templates {
		if t.Kind == models.CertificationTemplateKindProgramAttendance {
			candidateIDs = append(candidateIDs, t.ID)
			byID[t.ID] = t
		}
	}
	links, err := d.DB.ListCertificationTemplateProgramsByTemplates(ctx, candidateIDs)
	if err != nil {
		return nil
	}
	for _, link := range links {
		if link.ProgramID == *programID {
			return new(byID[link.TemplateID])
		}
	}
	return nil
}

func (d Deps) emitCerts(ctx context.Context, editionID uuid.UUID, template *models.CertificationTemplate, attendees []models.CertEligibleAttendee, programID *uuid.UUID) []grantCertsError {
	var errors []grantCertsError
	var templateID *uuid.UUID
	templateName := "Certificate"
	if template != nil {
		templateID = &template.ID
		templateName = template.Name
	}

	for _, a := range attendees {
		cert, err := d.DB.CreateCertification(ctx, sqlc.CreateCertificationParams{
			EditionID:        editionID,
			TemplateID:       templateID,
			RegistrationID:   a.RegistrationID,
			UserID:           a.UserID,
			ProgramID:        programID,
			VerificationHash: crypto.HashHMACSHA256(uuid.New().String(), []byte(d.HmacSecret)),
		})
		if err != nil {
			errors = append(errors, grantCertsError{UserID: a.UserID, Error: fmt.Sprintf("failed to emit cert: %v", err)})
			d.recordEmissionError(ctx, editionID, a.UserID, templateID, programID, fmt.Sprintf("failed to emit cert: %v", err))
			continue
		}

		//nolint:gosec // Detach cancellation AND the caller's transaction before
		// going async: the email goroutine's reads must fall back to the pool,
		// never share the caller's tx connection (pgx "conn busy" race).
		go d.sendCertEmail(database.WithoutTx(context.WithoutCancel(ctx)), cert, templateName, a.AttendeeEmail, a.AttendeeName)
	}

	return errors
}

func (d Deps) sendCertEmail(ctx context.Context, cert *models.Certification, certName, toEmail, toName string) {
	edition, event, err := d.eventOf(ctx, cert.EditionID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to get event for cert email", telemetry.Err(err))
		return
	}

	body, err := assets.Emails.Render("cert_granted.html", assets.CertGrantedEmailData{
		AttendeeName: toName,
		EventName:    event.FullName,
		EditionName:  edition.Name,
		CertName:     certName,
		CertLink:     fmt.Sprintf("%s/certifications/%s", d.AppURL, cert.ID),
		VerifyLink:   fmt.Sprintf("%s/verify/%s", d.AppURL, cert.VerificationHash),
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to render cert email", telemetry.Err(err))
		return
	}

	err = d.Email.Send(ctx, email.Message{
		To:      []string{toEmail},
		Subject: fmt.Sprintf("Your certificate for %s — %s", event.FullName, edition.Name),
		Body:    body,
		HTML:    true,
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to send cert email", telemetry.Err(err))
		return
	}

	_ = d.DB.MarkCertificationEmailSent(context.Background(), cert.ID)
}

func (d Deps) recordEmissionError(ctx context.Context, editionID, userID uuid.UUID, templateID *uuid.UUID, programID *uuid.UUID, errMsg string) {
	_ = d.DB.RecordCertEmissionError(ctx, sqlc.RecordCertEmissionErrorParams{
		EditionID:    editionID,
		UserID:       userID,
		TemplateID:   templateID,
		ProgramID:    programID,
		ErrorMessage: errMsg,
	})
}
