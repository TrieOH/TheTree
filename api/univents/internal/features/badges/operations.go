package badges

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"time"
	"uuid"

	"univents/gen/cachetags"
	"univents/gen/db"
	"univents/gen/errs"
	"univents/gen/jobs"
	"univents/internal/rules/authz"
	"univents/models"

	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/telemetry"
)

// EmailSender delivers an email with a picture in it: the QR code.
type EmailSender interface {
	SendWithInlineImage(ctx context.Context, msg email.Message, images ...email.InlineImage) error
}

type Deps struct {
	DB       *db.DB
	Accounts identityx.Accounts
	Queue    *jobs.Queue
	Email    EmailSender
	Authz    *authz.Service
	AppURL   string
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// AwardStaffBadgesForEdition emits staff badges for every member of the
// edition's event. Called when an edition is published so staff added before
// publication still get their badge.
func (o *Operations) AwardStaffBadgesForEdition(ctx context.Context, editionID uuid.UUID) error {
	edition, err := o.DB.GetEditionByID(ctx, editionID)
	if err != nil {
		return err
	}

	members, err := o.DB.ListEventMembers(ctx, edition.EventID)
	if err != nil {
		return err
	}

	for _, member := range members {
		_, err = o.DB.UpsertBadgeEmission(ctx, db.UpsertBadgeEmissionParams{
			EditionID: edition.ID,
			UserID:    member.UserID,
			Origin:    models.BadgeEmissionOriginStaff,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// AwardStaffBadgesForUser emits a staff badge for the user on every published
// edition of the event that is current or future (ends_at >= now). Past
// editions are never awarded retroactively; draft editions are awarded when
// published (see AwardStaffBadgesForEdition).
func (o *Operations) AwardStaffBadgesForUser(ctx context.Context, eventID, userID uuid.UUID) error {
	editions, err := o.DB.ListPublicEditions(ctx, eventID)
	if err != nil {
		return err
	}

	now := time.Now()
	for _, edition := range editions {
		if edition.EndsAt.Before(now) {
			continue
		}
		_, err = o.DB.UpsertBadgeEmission(ctx, db.UpsertBadgeEmissionParams{EditionID: edition.ID, UserID: userID, Origin: models.BadgeEmissionOriginStaff})
		if err != nil {
			return err
		}
	}
	return nil
}

func (o *Operations) CreateBadgeTemplate(ctx context.Context, input models.CreateBadgeTemplateInput) (*models.BadgeTemplate, error) {
	design, err := json.Marshal(input.DesignData)
	if err != nil {
		return nil, errs.ErrInvalidDesignData
	}
	err = validateTemplateScope(input)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Edition(ctx, input.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.CreateBadgeTemplate(ctx, db.CreateBadgeTemplateParams{
		EditionID:    input.EditionID,
		TicketTypeID: input.TicketTypeID,
		Origin:       input.Origin,
		Name:         input.Name,
		DesignData:   design,
	})
}

// validateTemplateScope keeps template scopes canonical: origin is either nil
// (default scope: edition default or per-ticket-type) or 'staff', and a staff
// template never targets a ticket type. The DB CHECK constraint
// (chk_badge_template_scope_valid) enforces the same.
func validateTemplateScope(input models.CreateBadgeTemplateInput) error {
	if input.Origin == nil {
		return nil
	}
	if *input.Origin != models.BadgeTemplateOriginStaff {
		return errs.ErrInvalidBadgeOrigin
	}
	if input.TicketTypeID != nil {
		return errs.ErrStaffTemplateWithTicketType
	}
	return nil
}

// UpdateBadgeTemplate changes a template's name and design; what the request
// leaves out stays. ticket_type_id is intentionally immutable: a template's
// target is set at creation and changed by delete + create, keeping
// holder↔template mapping consistent (designs are derived at read time
// anyway).
func (o *Operations) UpdateBadgeTemplate(ctx context.Context, input models.UpdateBadgeTemplateInput) (*models.BadgeTemplate, error) {
	template, err := o.DB.GetBadgeTemplateByID(ctx, input.TemplateID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Edition(ctx, template.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	params := db.UpdateBadgeTemplateParams{ID: template.ID, Name: template.Name, DesignData: template.DesignData}
	if input.Name != nil {
		params.Name = *input.Name
	}
	if input.DesignData != nil {
		params.DesignData, err = json.Marshal(input.DesignData)
		if err != nil {
			return nil, err
		}
	}
	return o.DB.UpdateBadgeTemplate(ctx, params)
}

func (o *Operations) DeleteBadgeTemplate(ctx context.Context, templateID uuid.UUID) error {
	template, err := o.DB.GetBadgeTemplateByID(ctx, templateID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Edition(ctx, template.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	err = o.DB.DeleteBadgeTemplate(ctx, templateID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.BadgeTemplate(templateID), cachetags.EditionBadges(template.EditionID))
	return nil
}

// EmitForConfirmedRegistration emits the participant badge for a confirmed
// registration and enqueues an at-least-once email guarded by email_sent_at.
// Called by checkout and gift claims; no-ops on unconfirmed or accountless
// registrations.
func (o *Operations) EmitForConfirmedRegistration(ctx context.Context, registrationID uuid.UUID) (*models.BadgeEmission, error) {
	reg, err := o.DB.GetRegistrationByID(ctx, registrationID)
	if err != nil {
		return nil, err
	}
	if reg.Status != models.RegistrationStatusConfirmed {
		//nolint:nilnil // no-op contract: pending/failed registrations simply never emit
		return nil, nil
	}
	if reg.AttendeeUserID == nil {
		telemetry.Log().InfoContext(ctx, "badge emission deferred: attendee has no account yet",
			slog.String("registration_id", registrationID.String()))
		//nolint:nilnil // deferred emission is a normal state, not an error
		return nil, nil
	}

	emission, err := o.DB.UpsertBadgeEmission(ctx, db.UpsertBadgeEmissionParams{
		EditionID:      reg.EditionID,
		UserID:         *reg.AttendeeUserID,
		Origin:         models.BadgeEmissionOriginParticipant,
		RegistrationID: &reg.ID,
	})
	if err != nil {
		return nil, err
	}

	if emission.EmailSentAt == nil {
		o.queueEmail(ctx, emission, reg)
	}
	return emission, nil
}

func (o *Operations) GetBadgeTemplate(ctx context.Context, templateID uuid.UUID) (*models.BadgeTemplate, error) {
	return o.DB.GetBadgeTemplateByID(ctx, templateID)
}

// ListEditionBadgeEmissions returns all emissions of an edition for the owner/admin to
// browse (all statuses; holder names are derived front-side).
func (o *Operations) ListEditionBadgeEmissions(ctx context.Context, editionID uuid.UUID) ([]models.BadgeEditionEmission, error) {
	_, err := o.Authz.Edition(ctx, editionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	views, err := o.DB.ListBadgeEmissionViewsByEdition(ctx, editionID)
	if err != nil {
		return nil, err
	}
	idx, err := o.loadTemplateIndex(ctx, views)
	if err != nil {
		return nil, err
	}

	items := make([]models.BadgeEditionEmission, 0, len(views))
	for _, v := range views {
		item := models.BadgeEditionEmission{
			ID:           v.ID,
			UserID:       v.UserID,
			Origin:       v.Origin,
			Status:       v.Status,
			StatusReason: v.StatusReason,
			TicketName:   v.TicketName,
			EmittedAt:    v.EmittedAt,
			UpdatedAt:    v.UpdatedAt,
		}
		if t := idx.match(v.EditionID, v.TicketTypeID, v.Origin); t != nil {
			item.TemplateID = &t.ID
			item.TemplateName = &t.Name
		}
		items = append(items, item)
	}
	return items, nil
}

// ListUserBadges returns a user's active badges grouped by origin (attendant,
// staff), each split into current (edition ends_at >= now) and past editions,
// most current first. Public: no identity or role required.
func (o *Operations) ListUserBadges(ctx context.Context, userID uuid.UUID) (*models.BadgeProfileGroups, error) {
	o.claimGiftsForUser(ctx, userID)

	views, err := o.DB.ListBadgeEmissionViewsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	idx, err := o.loadTemplateIndex(ctx, views)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	var attendantCurrent, attendantPast, staffCurrent, staffPast []profileBadgeEntry
	for _, v := range views {
		entry := profileBadgeEntry{badge: o.profileBadge(v, idx), endsAt: v.EndsAt}
		current := v.EndsAt.After(now) || v.EndsAt.Equal(now)
		switch v.Origin {
		case models.BadgeEmissionOriginStaff:
			if current {
				staffCurrent = append(staffCurrent, entry)
			} else {
				staffPast = append(staffPast, entry)
			}
		default:
			if current {
				attendantCurrent = append(attendantCurrent, entry)
			} else {
				attendantPast = append(attendantPast, entry)
			}
		}
	}

	return &models.BadgeProfileGroups{
		Attendant: flatten(attendantCurrent, attendantPast),
		Staff:     flatten(staffCurrent, staffPast),
	}, nil
}

// claimGiftsForUser ties unclaimed email-only gifts for the user's verified
// email to their account and emits deferred badges. Best-effort so profile
// reads still succeed if IdentityX is unavailable.
func (o *Operations) claimGiftsForUser(ctx context.Context, userID uuid.UUID) {
	actor, err := o.Accounts.GetByID(ctx, userID)
	if err != nil {
		telemetry.Log().WarnContext(ctx, "badge claim: actor lookup failed",
			slog.String("user_id", userID.String()), telemetry.Err(err))
		return
	}
	address := identityx.VerifiedEmail(actor)
	if address == "" {
		return
	}

	claimed, err := o.DB.ClaimAllByAttendeeEmail(ctx, db.ClaimAllByAttendeeEmailParams{AttendeeEmail: address, AttendeeUserID: &userID})
	if err != nil {
		telemetry.Log().WarnContext(ctx, "badge claim: gift claim failed",
			slog.String("user_id", userID.String()), telemetry.Err(err))
		return
	}
	for _, reg := range claimed {
		_, err = o.EmitForConfirmedRegistration(ctx, reg.ID)
		if err != nil {
			telemetry.Log().WarnContext(ctx, "badge claim: emission failed",
				slog.String("registration_id", reg.ID.String()), telemetry.Err(err))
		}
	}
}

func (o *Operations) ListBadgeTemplates(ctx context.Context, editionID uuid.UUID) ([]models.BadgeTemplate, error) {
	return o.DB.ListBadgeTemplatesByEdition(ctx, editionID)
}

// GetEditionBadgesPrint returns the print payload for the edition's active emissions,
// optionally filtered to specific emission ids. Owner/admin only.
func (o *Operations) GetEditionBadgesPrint(ctx context.Context, editionID uuid.UUID, emissionIDs *[]uuid.UUID) ([]models.BadgePrintItem, error) {
	_, err := o.Authz.Edition(ctx, editionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	views, err := o.DB.ListBadgeEmissionViewsByEdition(ctx, editionID)
	if err != nil {
		return nil, err
	}
	idx, err := o.loadTemplateIndex(ctx, views)
	if err != nil {
		return nil, err
	}

	items := make([]models.BadgePrintItem, 0, len(views))
	for _, v := range views {
		if v.Status != models.BadgeEmissionStatusActive {
			continue
		}
		if emissionIDs != nil && len(*emissionIDs) > 0 && !slices.Contains(*emissionIDs, v.ID) {
			continue
		}
		item := models.BadgePrintItem{
			EmissionID:  v.ID,
			UserID:      v.UserID,
			Origin:      v.Origin,
			EventName:   v.EventName,
			EditionName: v.EditionName,
			TicketName:  v.TicketName,
			ActionURL:   o.profileURL(v.UserID),
		}
		if t := idx.match(v.EditionID, v.TicketTypeID, v.Origin); t != nil {
			item.TemplateID = &t.ID
			item.TemplateName = &t.Name
		}
		items = append(items, item)
	}
	return items, nil
}

// profileURL is the attendee's public profile on the Univents front: what a
// badge's QR points at.
func (o *Operations) profileURL(userID uuid.UUID) string {
	return strings.TrimRight(o.AppURL, "/") + "/profile/" + userID.String()
}

// RevokeForRegistration revokes a participant badge when its registration is
// cancelled or expires. Called by the checkout feature.
func (o *Operations) RevokeForRegistration(ctx context.Context, registrationID uuid.UUID, reason string) error {
	return o.DB.RevokeBadgeEmissionByRegistration(ctx, db.RevokeBadgeEmissionByRegistrationParams{RegistrationID: new(registrationID), Reason: new(reason)})
}

// RevokeStaffBadgesForUser revokes the user's staff badges on current and
// future editions of the event. Past-edition badges are kept as keepsakes.
func (o *Operations) RevokeStaffBadgesForUser(ctx context.Context, eventID, userID uuid.UUID) error {
	editions, err := o.DB.ListPublicEditions(ctx, eventID)
	if err != nil {
		return err
	}

	now := time.Now()
	for _, edition := range editions {
		if edition.EndsAt.Before(now) {
			continue
		}
		err = o.DB.RevokeBadgeEmission(ctx, db.RevokeBadgeEmissionParams{
			EditionID: edition.ID,
			UserID:    userID,
			Origin:    models.BadgeEmissionOriginStaff,
			Reason:    new("staff removed"),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// editionTemplates indexes one edition's templates for derivation:
// a specific ticket-type template wins over the edition default (NULL
// ticket_type_id); the staff-only template (origin 'staff') wins for
// staff-origin emissions; no match at all yields no template (placeholder
// badge).
type editionTemplates struct {
	defaultT *models.BadgeTemplate
	staffT   *models.BadgeTemplate
	byTicket map[uuid.UUID]*models.BadgeTemplate
}

type templateIndex map[uuid.UUID]editionTemplates

func indexTemplates(templates []models.BadgeTemplate) templateIndex {
	idx := templateIndex{}
	for i := range templates {
		t := &templates[i]
		et := idx[t.EditionID]
		if et.byTicket == nil {
			et.byTicket = map[uuid.UUID]*models.BadgeTemplate{}
		}
		switch {
		case t.Origin != nil && *t.Origin == models.BadgeTemplateOriginStaff:
			et.staffT = t
		case t.TicketTypeID == nil:
			et.defaultT = t
		default:
			et.byTicket[*t.TicketTypeID] = t
		}
		idx[t.EditionID] = et
	}
	return idx
}

func (idx templateIndex) match(editionID uuid.UUID, ticketTypeID *uuid.UUID, origin models.BadgeEmissionOrigin) *models.BadgeTemplate {
	et, ok := idx[editionID]
	if !ok {
		return nil
	}
	if origin == models.BadgeEmissionOriginStaff && et.staffT != nil {
		return et.staffT
	}
	if ticketTypeID != nil {
		if t, ok := et.byTicket[*ticketTypeID]; ok {
			return t
		}
	}
	return et.defaultT
}

func (o *Operations) loadTemplateIndex(ctx context.Context, views []models.BadgeEmissionView) (templateIndex, error) {
	editionIDs := make([]uuid.UUID, 0, len(views))
	seen := map[uuid.UUID]struct{}{}
	for _, v := range views {
		if _, ok := seen[v.EditionID]; ok {
			continue
		}
		seen[v.EditionID] = struct{}{}
		editionIDs = append(editionIDs, v.EditionID)
	}
	if len(editionIDs) == 0 {
		return templateIndex{}, nil
	}
	templates, err := o.DB.ListBadgeTemplatesByEditionIDs(ctx, editionIDs)
	if err != nil {
		return nil, err
	}
	return indexTemplates(templates), nil
}

func (o *Operations) profileBadge(v models.BadgeEmissionView, idx templateIndex) models.BadgeProfileBadge {
	t := idx.match(v.EditionID, v.TicketTypeID, v.Origin)
	badge := models.BadgeProfileBadge{
		EmissionID:  v.ID,
		EditionID:   v.EditionID,
		EditionName: v.EditionName,
		EventName:   v.EventName,
		Origin:      v.Origin,
		TicketName:  v.TicketName,
		ActionURL:   o.profileURL(v.UserID),
	}
	if t != nil {
		badge.TemplateID = &t.ID
		badge.TemplateName = &t.Name
		badge.DesignData = t.DesignData
	}
	return badge
}

type profileBadgeEntry struct {
	badge  models.BadgeProfileBadge
	endsAt time.Time
}

func flatten(current, past []profileBadgeEntry) models.BadgeOriginGroup {
	// Most current first: current editions end soonest first; past editions
	// are most recent first.
	sort.SliceStable(current, func(i, j int) bool { return current[i].endsAt.Before(current[j].endsAt) })
	sort.SliceStable(past, func(i, j int) bool { return past[i].endsAt.After(past[j].endsAt) })
	g := models.BadgeOriginGroup{
		Current: make([]models.BadgeProfileBadge, 0, len(current)),
		Past:    make([]models.BadgeProfileBadge, 0, len(past)),
	}
	for _, e := range current {
		g.Current = append(g.Current, e.badge)
	}
	for _, e := range past {
		g.Past = append(g.Past, e.badge)
	}
	return g
}
