// Package verification is the project verification feature (ADR-0034): the
// checklist, the limit on projects that aren't verified, the grace of those
// that stop being it, and the two contacts a project publishes. Build wires
// it.
package verification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"IdentityX/gen/cachetags"
	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/gen/jobs"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/sessions"
	"IdentityX/internal/rules/authz"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/telemetry"
	"github.com/TrieOH/ts/kit/types"
)

type Deps struct {
	DB           *db.DB
	ActionTokens *sessions.ActionTokenManager
	Authz        *authz.Service
	Audit        *audit_log.Log
	Queue        *jobs.Queue
	AppName      string
	// AppURL is where the link that confirms a support email leads.
	AppURL string
	// Now overrides time.Now when non-nil, in tests.
	Now func() time.Time
}

// Operations does nothing to a project's verification when it's nil, for the
// unit tests of the features that report changes to it.
type Operations struct {
	Deps

	links *linkLimit
}

func New(d Deps) *Operations {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Operations{Deps: d, links: newLinkLimit()}
}

// GetProjectVerification is the checklist, for the project's owner and
// admins.
func (o *Operations) GetProjectVerification(ctx context.Context, projectID uuid.UUID) (*models.ProjectVerification, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	standing, err := o.DB.GetProjectRequirements(ctx, projectID)
	if err != nil {
		return nil, err
	}
	state, err := o.state(ctx, projectID)
	if err != nil {
		return nil, err
	}
	exempt, err := o.DB.IsExemptFromUserLimit(ctx, projectID)
	if err != nil {
		return nil, err
	}
	people, err := o.DB.CountProjectHumans(ctx, db.CountProjectHumansParams{ProjectID: &projectID, Lim: math.MaxInt32})
	if err != nil {
		return nil, err
	}
	out := &models.ProjectVerification{
		Verified: standing.Verified(), Requirements: standing.Requirements,
		Users: people, UserLimit: models.UserLimit, SignUpsOpen: exempt || people < models.UserLimit,
	}
	if !out.Verified && state.InGrace(o.Now()) {
		out.Grace = &models.VerificationGrace{Reason: *state.GraceReason, EndsAt: *state.GraceEndsAt}
	}
	return out, nil
}

// state is what was last seen of the project, the zero value for nothing.
func (o *Operations) state(ctx context.Context, projectID uuid.UUID) (models.VerificationState, error) {
	state, err := o.DB.GetProjectVerification(ctx, projectID)
	if err != nil || state == nil {
		return models.VerificationState{}, err
	}
	return *state, nil
}

// ── the limit ─────────────────────────────────────────────────────────────

// Place is one more person in a project, once Take gave it.
type Place struct {
	o         *Operations
	projectID uuid.UUID
	warn      bool
}

// Taken is called once the account committed. It warns the project's owner
// when there are few places left.
func (p Place) Taken(ctx context.Context) {
	if p.warn {
		p.o.Refresh(ctx, p.projectID)
	}
}

// Take refuses one more person in a project that isn't verified and is full.
// Every way to create a person's account calls it, in the transaction that
// creates it and before anything there that tells whether the email is free: a
// full project answers everybody the same. A nil project is the platform, which
// has no limit, and nil operations have none either, in unit tests.
func (o *Operations) Take(ctx context.Context, projectID *uuid.UUID) (Place, error) {
	if o == nil || projectID == nil {
		return Place{}, nil
	}
	warn, err := o.takePlace(ctx, *projectID)
	return Place{o: o, projectID: *projectID, warn: warn}, err
}

// takePlace lets one more person sign up to the project, or answers
// errs.ErrSignUpsClosed. Call it in the transaction that creates the account:
// the place is held until that ends. warn asks for a Refresh once it
// committed, since the owner has to hear that the project is filling up.
//
// A verified project, or one in its grace, costs one query and no lock.
func (o *Operations) takePlace(ctx context.Context, projectID uuid.UUID) (warn bool, err error) {
	exempt, err := o.DB.IsExemptFromUserLimit(ctx, projectID)
	if err != nil || exempt {
		return false, err
	}
	err = o.DB.LockProjectSignUps(ctx, projectID)
	if err != nil {
		return false, err
	}
	// Counted after the lock, so it sees whoever had it before.
	people, err := o.DB.CountProjectHumans(ctx, db.CountProjectHumansParams{ProjectID: &projectID, Lim: models.UserLimit})
	if err != nil {
		return false, err
	}
	if people >= models.UserLimit {
		return false, errs.ErrSignUpsClosed
	}
	state, err := o.state(ctx, projectID)
	if err != nil {
		return false, err
	}
	people++
	if state.LimitWarnedAt != nil {
		// Refresh also takes an old warning back, once the project emptied.
		return people < models.UserLimitRearmBelow, nil
	}
	return people >= models.UserLimitWarnAt, nil
}

// ── keeping up with changes ───────────────────────────────────────────────

// refreshTimeout bounds what a refresh may add to the request that caused
// it.
const refreshTimeout = 10 * time.Second

// Refresh looks at the projects again after something they are verified by
// changed, or somebody signed up: it starts or ends a grace and tells the
// owner. Call it once the change committed. It never fails the caller, since
// RunDaily does the same later.
func (o *Operations) Refresh(ctx context.Context, projectIDs ...uuid.UUID) {
	for _, id := range projectIDs {
		o.RefreshSince(ctx, id, nil)
	}
}

// RefreshOwned is Refresh for every project a person answers for.
func (o *Operations) RefreshOwned(ctx context.Context, ownerID uuid.UUID) {
	if o == nil {
		return
	}
	ids, err := o.DB.ListOwnedProjectIDs(ctx, &ownerID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "could not look at an owner's projects again",
			slog.String("owner_id", ownerID.String()), telemetry.Err(err))
		return
	}
	o.Refresh(ctx, ids...)
}

// RefreshSince is Refresh when what the project lost had been failing since
// a time before: its grace counts from there.
func (o *Operations) RefreshSince(ctx context.Context, projectID uuid.UUID, since *time.Time) {
	if o == nil {
		return
	}
	run, cancel := context.WithTimeout(context.WithoutCancel(ctx), refreshTimeout)
	defer cancel()
	changed, err := o.refresh(run, projectID, since)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "could not look at a project's verification again",
			slog.String("project_id", projectID.String()), telemetry.Err(err))
		return
	}
	if !changed {
		return
	}
	httpcache.Purge(ctx, cachetags.Directory)
	// A caller outside a request has no response to carry that one.
	err = o.Queue.Signal(run, httpcache.Purged(cachetags.Directory))
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "could not purge the directory after a project's verification changed",
			slog.String("project_id", projectID.String()), telemetry.Err(err))
	}
}

// RunDaily looks at every project. It catches what no request caused, like
// the end of a grace or of the time to accept the agreement.
func (o *Operations) RunDaily(ctx context.Context) error {
	ids, err := o.DB.ListVerifiableProjects(ctx)
	if err != nil {
		return err
	}
	var failed []error
	anyChanged := false
	for _, id := range ids {
		changed, err := o.refresh(ctx, id, nil)
		if err != nil {
			failed = append(failed, fmt.Errorf("project %s: %w", id, err))
		}
		anyChanged = anyChanged || changed
	}
	if anyChanged {
		// A job has no response to carry the purge.
		failed = append(failed, o.Queue.Signal(ctx, httpcache.Purged(cachetags.Directory)))
	}
	return errors.Join(failed...)
}

func (o *Operations) refresh(ctx context.Context, projectID uuid.UUID, since *time.Time) (changed bool, err error) {
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		changed, err = o.RefreshIn(ctx, projectID, since)
		return err
	})
	return changed && err == nil, err
}

// RefreshIn is RefreshSince in the caller's transaction, which it fails when
// it can't. changed is whether the project was verified before and isn't now,
// or the other way around: the directory has to be purged then.
func (o *Operations) RefreshIn(ctx context.Context, projectID uuid.UUID, since *time.Time) (changed bool, err error) {
	if o == nil {
		return false, nil
	}
	err = o.DB.EnsureProjectVerification(ctx, projectID)
	if err != nil {
		return false, err
	}
	state, err := o.DB.LockProjectVerification(ctx, projectID)
	if err != nil {
		return false, err
	}
	// Read after the lock, so that of two refreshes the last one sees all.
	standing, err := o.DB.GetProjectRequirements(ctx, projectID)
	if errors.Is(err, database.ErrNotFound) {
		return false, nil // paused or deleted meanwhile
	}
	if err != nil || standing.Blocked {
		// The owner of a project that is closed by a ban can't do anything
		// about it. The daily run goes on once it's open.
		return false, err
	}
	people, err := o.DB.CountProjectHumans(ctx, db.CountProjectHumansParams{ProjectID: &projectID, Lim: models.UserLimit})
	if err != nil {
		return false, err
	}

	before, met := *state, standing.Verified()
	notice := state.Advance(met, people, since, o.Now())
	if *state == before {
		return false, nil
	}
	err = o.DB.SaveProjectVerification(ctx, db.SaveProjectVerificationParams{
		ProjectID:       projectID,
		Verified:        state.Verified,
		VerifiedSince:   state.VerifiedSince,
		GraceReason:     state.GraceReason,
		GraceEndsAt:     state.GraceEndsAt,
		GraceToldAt:     state.GraceToldAt,
		GraceRemindedAt: state.GraceRemindedAt,
		LapsedAt:        state.LapsedAt,
		LimitWarnedAt:   state.LimitWarnedAt,
	})
	if err != nil {
		return false, err
	}
	changed = before.Verified != state.Verified
	if changed {
		err = o.record(ctx, standing, state)
		if err != nil {
			return false, err
		}
	}
	if notice == "" {
		return changed, nil
	}
	return changed, o.tell(ctx, notice, standing, state, people)
}

// record writes that the project became verified, or stopped being it. It's
// the system's doing: what caused it has its own entry.
func (o *Operations) record(ctx context.Context, standing *models.ProjectStanding, state *models.VerificationState) error {
	event := audit_log.Event{Action: models.AuditProjectVerified, Target: &standing.ProjectID}
	if !state.Verified {
		event.Action = models.AuditProjectVerificationLost
		event.After = audit_log.Fields{"missing": joinRequirements(standing.Missing())}
		if state.InGrace(o.Now()) {
			event.After["grace_ends_at"] = state.GraceEndsAt.UTC().Format(time.RFC3339)
		}
	}
	return o.Audit.Record(audit_log.AsSystem(ctx), event)
}

func joinRequirements(list []models.ProjectRequirement) string {
	names := make([]string, 0, len(list))
	for _, r := range list {
		names = append(names, string(r))
	}
	return strings.Join(names, ", ")
}

// inApp is how each notice shows in the app.
var inApp = map[models.VerificationNotice]string{
	models.NoticeGraceStarted:     models.NotificationVerificationGrace,
	models.NoticeVerificationLost: models.NotificationVerificationLost,
	models.NoticeGraceEnding:      models.NotificationVerificationGraceEnding,
	models.NoticeUserLimit:        models.NotificationUserLimit,
}

// tell notifies and emails the project's owner, in the caller's transaction.
// The email is queued last: when the queue refuses it nothing is kept, and
// the next refresh tries again.
func (o *Operations) tell(ctx context.Context, notice models.VerificationNotice, standing *models.ProjectStanding, state *models.VerificationState, people int) error {
	var graceEndsAt *time.Time
	if state.InGrace(o.Now()) {
		graceEndsAt = state.GraceEndsAt
	}
	missing := standing.Missing()
	payload, err := json.Marshal(map[string]any{
		"project_id": standing.ProjectID, "project_name": standing.ProjectName, "missing": missing,
		"grace_ends_at": graceEndsAt, "users": people, "user_limit": models.UserLimit,
	})
	if err != nil {
		return err
	}
	_, err = o.DB.NotifyActiveHuman(ctx, db.NotifyActiveHumanParams{
		ActorID: standing.OwnerID, Kind: inApp[notice], Category: string(models.NotificationCategoryAlert), Payload: payload, ReferenceID: standing.ProjectID,
	})
	if err != nil {
		return err
	}
	to, err := o.DB.GetActiveHumanEmail(ctx, standing.OwnerID)
	if err != nil || to == nil {
		return err
	}
	return o.Queue.VerificationEmailSend(ctx, models.VerificationEmail{
		Notice: notice, ToEmail: *to, Project: oneLine(standing.ProjectName), Missing: missing,
		GraceEndsAt: graceEndsAt, Users: people, AppName: o.AppName,
	})
}

// oneLine is a name that can go in a subject.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// ── the support email ─────────────────────────────────────────────────────

// SendSupportEmailConfirmation sends the link that confirms the project's
// support email to that address, for its owner and admins.
func (o *Operations) SendSupportEmailConfirmation(ctx context.Context, caller *models.Identity, projectID uuid.UUID) error {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	project, err := o.DB.GetProjectByID(ctx, projectID)
	switch {
	case err != nil:
		return err
	case project.SupportEmail == nil:
		return errs.ErrSupportEmailNotSet
	case project.SupportEmailConfirmedAt != nil:
		return nil
	case !o.links.take(projectID, o.Now()):
		return httpserver.ErrRateLimited
	}
	token, ttl, err := o.ActionTokens.MintSupportEmail(ctx, caller.Sub.ID, projectID, *project.SupportEmail)
	if err != nil {
		return err
	}
	return o.Queue.SupportEmailConfirmationSend(ctx, models.SupportEmailConfirmation{
		ToEmail: *project.SupportEmail, Project: oneLine(project.Name), Token: token, BaseURL: o.AppURL,
		ExpiryHours: int(ttl.Hours()), AppName: o.AppName,
	})
}

// ConfirmSupportEmail redeems the link. Whoever has it reads the address, and
// that is all it proves. The link is dead once the project has another
// address. Using it twice is fine while the address it confirmed stands.
func (o *Operations) ConfirmSupportEmail(ctx context.Context, token string) error {
	var projectID uuid.UUID
	// One transaction, so a link isn't used up by a confirmation that failed.
	err := o.DB.WithTx(ctx, func(ctx context.Context) error {
		var email string
		var err error
		projectID, email, err = o.ActionTokens.RedeemSupportEmail(ctx, token)
		if errors.Is(err, errs.ErrActionTokenUsed) {
			return o.checkConfirmed(ctx, projectID, email)
		}
		if err != nil {
			return err
		}
		err = o.DB.ConfirmSupportEmail(ctx, db.ConfirmSupportEmailParams{ProjectID: projectID, Email: email})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit_log.Event{Action: models.AuditProjectSupportEmailConfirmed, Target: &projectID})
	})
	if err != nil {
		return err
	}
	o.Refresh(ctx, projectID)
	return nil
}

// checkConfirmed answers for a link that was used before.
func (o *Operations) checkConfirmed(ctx context.Context, projectID uuid.UUID, email string) error {
	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err == nil && project.SupportEmailConfirmedAt != nil && project.SupportEmail != nil && *project.SupportEmail == email {
		return nil
	}
	return errs.ErrActionTokenUsed
}

// ── the data protection contact ───────────────────────────────────────────

const maxContactName = 200

// SetDataProtectionContact replaces whom the project's users ask about their
// data, for its owner and admins.
func (o *Operations) SetDataProtectionContact(ctx context.Context, in models.SetDataProtectionContactInput) (*models.Project, error) {
	err := o.Authz.CheckProject(ctx, in.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	name := oneLine(types.Clean(in.Name))
	email, ok := types.ParseEmail(in.Email)
	if !ok || name == "" || utf8.RuneCountInString(name) > maxContactName {
		return nil, errs.ErrInvalidDataProtectionContact
	}
	return o.changeContact(ctx, in.ProjectID, &models.DataProtectionContact{Name: name, Email: string(email)})
}

// RemoveDataProtectionContact clears it.
func (o *Operations) RemoveDataProtectionContact(ctx context.Context, projectID uuid.UUID) error {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	_, err = o.changeContact(ctx, projectID, nil)
	return err
}

func (o *Operations) changeContact(ctx context.Context, projectID uuid.UUID, contact *models.DataProtectionContact) (*models.Project, error) {
	event := audit_log.Event{Action: models.AuditProjectDataProtectionContactRemoved, Target: &projectID}
	in := db.SetDataProtectionContactParams{ProjectID: projectID}
	if contact != nil {
		event.Action = models.AuditProjectDataProtectionContactSet
		in.Name, in.Email = &contact.Name, &contact.Email
	}
	var updated *models.Project
	err := o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		var err error
		updated, err = o.DB.SetDataProtectionContact(ctx, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	o.Refresh(ctx, projectID)
	return updated, nil
}

// PublicContact is what the project's privacy policy shows, nil without one.
func (o *Operations) PublicContact(ctx context.Context, projectID uuid.UUID) (*models.DataProtectionContact, error) {
	if o == nil {
		return nil, nil //nolint:nilnil // no contact is an answer here
	}
	return o.DB.GetPublicDataProtectionContact(ctx, projectID)
}
