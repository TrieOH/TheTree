// Package form_links is the private links that let chosen people answer a
// form, with an account or without one.
package form_links

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"uuid"

	"Informd/assets"
	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/gen/jobs"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/authz"
	"Informd/internal/rules/respondents"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/fielderr"
	kitjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/validator"
)

// emailsPerDay keeps one person from using up everyone's email.
const emailsPerDay = 100

type Deps struct {
	DB     *db.DB
	Authz  *authz.Service
	Audit  *audit_log.Log
	People *respondents.Service
	Queue  *jobs.Queue
	Email  email.Sender
	AppURL string
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) Jobs() kitjobs.List {
	return kitjobs.List{kitjobs.On("form_link.email", o.SendFormLink)}
}

// shown fills in what opens the link.
func (o *Operations) shown(link models.FormLink) models.FormLink {
	link.Token = o.People.LinkToken(link.ID)
	link.URL = o.AppURL + "/f/" + link.FormID.String() + "?link=" + link.Token
	return link
}

func (o *Operations) CreateFormLinks(ctx context.Context, caller *idx.Identity, formID uuid.UUID, body models.CreateFormLinksInput) ([]models.FormLink, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	var problems []fielderr.Field
	if body.ExpiresAt != nil && body.ExpiresAt.Before(time.Now()) {
		problems = append(problems, fielderr.Field{Field: "expires_at", Message: "it's in the past"})
	}
	if body.SendEmails && len(body.Emails) == 0 {
		problems = append(problems, fielderr.Field{Field: "emails", Message: "say who to send them to"})
	}
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}

	emails := make([]string, len(body.Emails))
	for i, address := range body.Emails {
		emails[i] = string(address.Normalize())
	}
	slices.Sort(emails)
	emails = slices.Compact(emails) // one statement can't update a row twice

	event := audit_log.Event{Action: models.AuditFormLinksCreated, FormID: &formID, Target: &formID, After: audit_log.Fields{"count": max(len(emails), 1)}}
	var links []models.FormLink
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		if len(emails) == 0 {
			link, err := o.DB.CreateOpenFormLink(ctx, db.CreateOpenFormLinkParams{FormID: formID, ExpiresAt: body.ExpiresAt, CreatedBy: caller.Sub.ID})
			if err != nil {
				return err
			}
			links = []models.FormLink{*link}
			return nil
		}
		if body.SendEmails {
			today, err := o.DB.CountLinksEmailedToday(ctx, caller.Sub.ID)
			if err != nil {
				return err
			}
			if int(today)+len(emails) > emailsPerDay {
				return errs.ErrTooManyLinkEmails
			}
		}
		links, err = o.DB.CreateFormLinks(ctx, db.CreateFormLinksParams{
			FormID: formID, Emails: emails, ExpiresAt: body.ExpiresAt, CreatedBy: caller.Sub.ID, Emailed: body.SendEmails,
		})
		if err != nil || !body.SendEmails {
			return err
		}
		for _, link := range links {
			err = o.Queue.FormLinkEmail(ctx, models.FormLinkEmail{LinkID: link.ID})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range links {
		links[i] = o.shown(links[i])
	}
	return links, nil
}

func (o *Operations) ListFormLinks(ctx context.Context, formID uuid.UUID, cursor *uuid.UUID, limit *int) (*models.FormLinkPage, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	page, err := models.NewPage(limit, func(l *models.FormLink) uuid.UUID { return l.ID }, func(limit int) ([]models.FormLink, error) {
		return o.DB.ListFormLinks(ctx, db.ListFormLinksParams{FormID: formID, Cursor: cursor, MaxRows: limit})
	})
	if err != nil {
		return nil, err
	}
	for i := range page.Items {
		page.Items[i] = o.shown(page.Items[i])
	}
	return page, nil
}

// DeleteFormLink stops a link from working. What was answered with it stays.
func (o *Operations) DeleteFormLink(ctx context.Context, formID, linkID uuid.UUID) error {
	_, err := o.Authz.Form(ctx, formID, models.RoleAdmin)
	if err != nil {
		return err
	}
	event := audit_log.Event{Action: models.AuditFormLinkDeleted, FormID: &formID, Target: &linkID}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		return o.DB.DeleteFormLink(ctx, db.DeleteFormLinkParams{ID: linkID, FormID: formID})
	})
}

// SendFormLink emails a link, unless it was deleted meanwhile.
func (o *Operations) SendFormLink(ctx context.Context, args models.FormLinkEmail) error {
	link, err := o.DB.GetFormLink(ctx, args.LinkID)
	if errors.Is(err, errs.ErrFormLinkNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	form, err := o.DB.GetFormByID(ctx, link.FormID)
	if err != nil {
		return err
	}
	title := strings.Join(strings.Fields(form.Title), " ") // on one line, for the subject
	body, err := assets.Emails.Render("form_link.html", assets.FormLinkEmail{Title: title, Link: o.shown(*link).URL, ExpiresAt: link.ExpiresAt})
	if err != nil {
		return err
	}
	return o.Email.Send(ctx, email.Message{To: []string{*link.Email}, Subject: "You're asked to answer: " + title, Body: body, HTML: true})
}
