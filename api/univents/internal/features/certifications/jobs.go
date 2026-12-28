package certifications

import (
	"context"
	"fmt"
	"log/slog"
	"uuid"

	"lib/crypto"
	"univents/assets"
	"univents/gen/db"
	"univents/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{
		// TODO: queue this one when an edition ends, and the other when an occurrence does.
		jobs.On("cert.grant_edition", o.GrantEdition),
		jobs.On("cert.grant_occurrence", o.GrantProgram),
	}
}

// GrantEdition gives a certificate to everybody who had a ticket.
func (o *Operations) GrantEdition(ctx context.Context, args models.EditionCertificates) error {
	return granted(ctx, "edition "+args.EditionID.String(), o.emitEditionCerts(ctx, args.EditionID))
}

// GrantProgram gives a certificate to every participant of a program.
func (o *Operations) GrantProgram(ctx context.Context, args models.ProgramCertificates) error {
	return granted(ctx, "program "+args.ProgramID.String(), o.emitProgramCerts(ctx, args.EditionID, args.ProgramID))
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

func (o *Operations) emitEditionCerts(ctx context.Context, editionID uuid.UUID) []grantCertsError {
	template := o.findTemplate(ctx, editionID, nil)

	attendees, err := o.DB.ListDistinctRegistrationsByEdition(ctx, editionID)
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
		hasCert, err := o.DB.HasCertForRegistration(ctx, db.HasCertForRegistrationParams{RegistrationID: a.RegistrationID, TemplateID: templateID})
		if err != nil {
			o.recordEmissionError(ctx, editionID, a.UserID, templateID, nil, fmt.Sprintf("failed to check existing cert: %v", err))
			continue
		}
		if hasCert {
			continue
		}
		eligible = append(eligible, a)
	}

	// TODO: in the future, require check-in for edition attendance certs (not just confirmed registration)
	return o.emitCerts(ctx, editionID, template, eligible, nil)
}

func (o *Operations) emitProgramCerts(ctx context.Context, editionID, programID uuid.UUID) []grantCertsError {
	template := o.findTemplate(ctx, editionID, &programID)

	participants, err := o.DB.ListDistinctParticipantsByProgram(ctx, programID)
	if err != nil {
		return []grantCertsError{{UserID: uuid.Nil(), Error: fmt.Sprintf("failed to list participants: %v", err)}}
	}

	eligible := make([]models.CertEligibleAttendee, 0, len(participants))
	for _, p := range participants {
		if p.UserID == uuid.Nil() {
			continue
		}
		hasCert, err := o.DB.HasCertForProgram(ctx, db.HasCertForProgramParams{UserID: p.UserID, ProgramID: &programID})
		if err != nil {
			o.recordEmissionError(ctx, editionID, p.UserID, nil, &programID, fmt.Sprintf("failed to check existing cert: %v", err))
			continue
		}
		if hasCert {
			continue
		}
		eligible = append(eligible, p)
	}

	return o.emitCerts(ctx, editionID, template, eligible, &programID)
}

func (o *Operations) findTemplate(ctx context.Context, editionID uuid.UUID, programID *uuid.UUID) *models.CertificationTemplate {
	templates, err := o.DB.ListCertificationTemplatesByEditionForEmission(ctx, editionID)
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
	links, err := o.DB.ListCertificationTemplateProgramsByTemplates(ctx, candidateIDs)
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

func (o *Operations) emitCerts(ctx context.Context, editionID uuid.UUID, template *models.CertificationTemplate, attendees []models.CertEligibleAttendee, programID *uuid.UUID) []grantCertsError {
	var errors []grantCertsError
	var templateID *uuid.UUID
	templateName := "Certificate"
	if template != nil {
		templateID = &template.ID
		templateName = template.Name
	}

	for _, a := range attendees {
		cert, err := o.DB.CreateCertification(ctx, db.CreateCertificationParams{
			EditionID:        editionID,
			TemplateID:       templateID,
			RegistrationID:   a.RegistrationID,
			UserID:           a.UserID,
			ProgramID:        programID,
			VerificationHash: crypto.HashHMACSHA256(uuid.New().String(), []byte(o.HmacSecret)),
		})
		if err != nil {
			errors = append(errors, grantCertsError{UserID: a.UserID, Error: fmt.Sprintf("failed to emit cert: %v", err)})
			o.recordEmissionError(ctx, editionID, a.UserID, templateID, programID, fmt.Sprintf("failed to emit cert: %v", err))
			continue
		}

		//nolint:gosec // Detach cancellation AND the caller's transaction before
		// going async: the email goroutine's reads must fall back to the pool,
		// never share the caller's tx connection (pgx "conn busy" race).
		go o.sendCertEmail(database.WithoutTx(context.WithoutCancel(ctx)), cert, templateName, a.AttendeeEmail, a.AttendeeName)
	}

	return errors
}

func (o *Operations) sendCertEmail(ctx context.Context, cert *models.Certification, certName, toEmail, toName string) {
	names, err := o.DB.GetEditionNames(ctx, cert.EditionID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to get event for cert email", telemetry.Err(err))
		return
	}

	body, err := assets.Emails.Render("cert_granted.html", assets.CertGrantedEmailData{
		AttendeeName: toName,
		EventName:    names.EventName,
		EditionName:  names.EditionName,
		CertName:     certName,
		CertLink:     fmt.Sprintf("%s/certifications/%s", o.AppURL, cert.ID),
		VerifyLink:   fmt.Sprintf("%s/verify/%s", o.AppURL, cert.VerificationHash),
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to render cert email", telemetry.Err(err))
		return
	}

	err = o.Email.Send(ctx, email.Message{
		To:      []string{toEmail},
		Subject: fmt.Sprintf("Your certificate for %s — %s", names.EventName, names.EditionName),
		Body:    body,
		HTML:    true,
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to send cert email", telemetry.Err(err))
		return
	}

	_ = o.DB.MarkCertificationEmailSent(context.Background(), cert.ID)
}

func (o *Operations) recordEmissionError(ctx context.Context, editionID, userID uuid.UUID, templateID *uuid.UUID, programID *uuid.UUID, errMsg string) {
	_ = o.DB.RecordCertEmissionError(ctx, db.RecordCertEmissionErrorParams{
		EditionID:    editionID,
		UserID:       userID,
		TemplateID:   templateID,
		ProgramID:    programID,
		ErrorMessage: errMsg,
	})
}
