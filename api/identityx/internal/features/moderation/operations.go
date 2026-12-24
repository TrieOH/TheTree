// Package moderation is the moderation feature: bans of projects and people,
// and the warnings IdentityX gives a project (ADR-0033). What a ban stops is
// decided elsewhere, by reading it: internal/sessiongate for sign-ins and
// sign-ups, the token check for sessions already out, and the views
// blocked_projects and active_humans for the rest. Build wires it.
package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"strings"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/emails"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/invitations"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/keyedhash"
	"IdentityX/internal/plaintext"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

type Deps struct {
	DB     *sqlc.DB
	Authz  *authz.Service
	Hasher *keyedhash.Hasher
	// Transfers and Invitations take back what a banned person offered.
	Transfers   *transfers.Operations
	Invitations *invitations.Operations
	// APIKeys forgets the keys a ban stops.
	APIKeys *api_keys.Operations
	Audit   *audit.Log
	Jobs    libjobs.Enqueuer
	Tx      database.TxRunner
	// AppName is what the platform is called in its emails.
	AppName string
	// ContactEmail is where people write to the platform.
	ContactEmail string
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// ── people ────────────────────────────────────────────────────────────────

// BanPlatformUser bans an account of IdentityX itself, for platform admins.
func (o *Operations) BanPlatformUser(ctx context.Context, caller *models.Identity, actorID uuid.UUID, reason string) (*models.Ban, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	actor, err := o.DB.GetActorByID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if actor.ProjectID != nil {
		return nil, errs.ErrNotBannable
	}
	role, err := o.DB.GetPlatformRoleByActor(ctx, actorID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, err
	}
	if role == models.PlatformRoleSuperAdmin {
		return nil, errs.ErrNotBannable
	}
	reason, err = checkBannable(caller, actor, reason)
	if err != nil {
		return nil, err
	}
	var ban *models.Ban
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		ban, err = o.banUser(ctx, caller, actor, reason)
		if err != nil {
			return err
		}
		return o.takeBackOffers(ctx, actorID)
	})
	if err != nil {
		return nil, err
	}
	o.APIKeys.Forget()
	o.tellPerson(ctx, emails.AccountBanned, ban)
	// Their personal projects leave the public pages with them.
	purgePerson(ctx, actorID)
	return ban, nil
}

// BanProjectUser bans one of a project's users, for the project's owner and
// admins.
func (o *Operations) BanProjectUser(ctx context.Context, caller *models.Identity, projectID, actorID uuid.UUID, reason string) (*models.Ban, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	actor, err := o.DB.GetActorByID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if actor.ProjectID == nil || *actor.ProjectID != projectID {
		// Whether it's an account of somewhere else isn't theirs to know.
		return nil, &database.NotFoundError{Named: errs.ErrActorNotFound}
	}
	reason, err = checkBannable(caller, actor, reason)
	if err != nil {
		return nil, err
	}
	var ban *models.Ban
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		ban, err = o.banUser(ctx, caller, actor, reason)
		return err
	})
	if err != nil {
		return nil, err
	}
	o.APIKeys.Forget()
	o.tellPerson(ctx, emails.AccountBanned, ban)
	return ban, nil
}

// checkBannable refuses a ban of anything but another person's account, and
// one without a reason. It returns the reason, cleaned.
func checkBannable(caller *models.Identity, actor *models.Actor, reason string) (string, error) {
	if actor.Type != models.HumanActorType || actor.ID == caller.Sub.ID {
		return "", errs.ErrNotBannable
	}
	return checkReason(reason)
}

// banUser bans the account in its own scope, in the caller's transaction.
func (o *Operations) banUser(ctx context.Context, caller *models.Identity, actor *models.Actor, reason string) (*models.Ban, error) {
	// The links of an email change work without a session. The change is
	// dropped before the account is locked, in the order confirming one takes
	// both, so that neither waits for the other.
	err := o.DB.DeleteActiveEmailChangeRequestByActor(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	_, err = o.DB.GetActorByIDForUpdate(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	id, err := o.DB.CreateBan(ctx, sqlc.CreateBanParams{
		Kind:      models.BanOfUser,
		ProjectID: actor.ProjectID,
		ActorID:   &actor.ID,
		Reason:    reason,
		BannedBy:  caller.Sub.ID,
	})
	if err != nil {
		return nil, err
	}
	err = KeepIdentities(ctx, o.DB, o.Hasher, id, actor.ID)
	if err != nil {
		return nil, err
	}
	ban, err := o.DB.GetActiveUserBan(ctx, sqlc.GetActiveUserBanParams{ProjectID: actor.ProjectID, ActorID: &actor.ID})
	if err != nil {
		return nil, err
	}
	return ban, o.Audit.Record(ctx, userEvent(models.AuditUserBanned, ban))
}

func userEvent(action models.AuditAction, ban *models.Ban) audit.Event {
	return audit.Event{Action: action, Target: ban.ActorID, ProjectID: ban.ProjectID, After: audit.Fields{"ban_id": ban.ID}}
}

// takeBackOffers ends what waits for the person or on them.
func (o *Operations) takeBackOffers(ctx context.Context, actorID uuid.UUID) error {
	err := o.Transfers.CancelOfBanned(ctx, actorID)
	if err != nil {
		return err
	}
	return o.Invitations.RevokeSentBy(ctx, actorID)
}

// UnbanPlatformUser lifts the ban of an account of IdentityX itself.
func (o *Operations) UnbanPlatformUser(ctx context.Context, caller *models.Identity, actorID uuid.UUID) error {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return err
	}
	err = o.unbanUser(ctx, caller, nil, actorID)
	if err != nil {
		return err
	}
	purgePerson(ctx, actorID)
	return nil
}

// UnbanProjectUser lifts the ban of a project's user.
func (o *Operations) UnbanProjectUser(ctx context.Context, caller *models.Identity, projectID, actorID uuid.UUID) error {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	return o.unbanUser(ctx, caller, &projectID, actorID)
}

func (o *Operations) unbanUser(ctx context.Context, caller *models.Identity, projectID *uuid.UUID, actorID uuid.UUID) error {
	ban, err := o.DB.GetActiveUserBan(ctx, sqlc.GetActiveUserBanParams{ProjectID: projectID, ActorID: &actorID})
	if err != nil {
		return err
	}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.lift(ctx, caller, ban)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, userEvent(models.AuditUserUnbanned, ban))
	})
	if err != nil {
		return err
	}
	o.tellPerson(ctx, emails.AccountUnbanned, ban)
	return nil
}

// lift ends the ban, by the caller. Its hashes go with it, and sessions from
// before stay ended, since the ban keeps when it was lifted.
func (o *Operations) lift(ctx context.Context, caller *models.Identity, ban *models.Ban) error {
	err := o.DB.LiftBan(ctx, sqlc.LiftBanParams{ID: ban.ID, LiftedBy: &caller.Sub.ID})
	if err != nil {
		return err
	}
	return o.DB.DeleteBanIdentities(ctx, ban.ID)
}

// ListBans lists the banned projects and accounts of IdentityX, for platform
// admins.
func (o *Operations) ListBans(ctx context.Context, email *string) ([]models.Ban, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListActiveBans(ctx, sqlc.ListActiveBansParams{Hash: o.hashOf(email)})
}

// ListProjectUserBans lists a project's banned users, for its owner and
// admins.
func (o *Operations) ListProjectUserBans(ctx context.Context, projectID uuid.UUID, email *string) ([]models.Ban, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListActiveBans(ctx, sqlc.ListActiveBansParams{ProjectID: &projectID, Hash: o.hashOf(email)})
}

func (o *Operations) hashOf(email *string) *string {
	if email == nil {
		return nil
	}
	return new(o.Hasher.Email(*email))
}

// ── projects ──────────────────────────────────────────────────────────────

// BanProject closes a project, for platform admins.
func (o *Operations) BanProject(ctx context.Context, caller *models.Identity, projectID uuid.UUID, reason string) (*models.Ban, error) {
	project, err := o.asPlatformAdmin(ctx, projectID)
	if err != nil {
		return nil, err
	}
	reason, err = checkReason(reason)
	if err != nil {
		return nil, err
	}
	owner, err := o.Authz.ProjectOwner(ctx, project)
	if err != nil {
		return nil, err
	}
	var ban *models.Ban
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		id, err := o.DB.CreateBan(ctx, sqlc.CreateBanParams{
			Kind:      models.BanOfProject,
			ProjectID: &projectID,
			Reason:    reason,
			BannedBy:  caller.Sub.ID,
		})
		if err != nil {
			return err
		}
		// Whoever was offered it didn't know of the ban.
		err = o.Transfers.CancelOf(ctx, &projectID, nil)
		if err != nil {
			return err
		}
		ban, err = o.DB.GetActiveProjectBan(ctx, &projectID)
		if err != nil {
			return err
		}
		err = o.notifyOwner(ctx, owner, project, models.NotificationProjectBanned, models.NotificationCategoryAlert, id, map[string]any{"reason": reason})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{Action: models.AuditProjectBanned, Target: &projectID, After: audit.Fields{"ban_id": id}})
	})
	if err != nil {
		return nil, err
	}
	o.APIKeys.Forget()
	purgeProject(ctx, project)
	o.tellOwner(ctx, owner, emails.SendModerationEmailArgs{Notice: emails.ProjectBanned, Scope: project.Name, Reason: reason})
	return ban, nil
}

// UnbanProject opens it again. The project may be paused by now, together
// with its owner's account.
func (o *Operations) UnbanProject(ctx context.Context, caller *models.Identity, projectID uuid.UUID) error {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return err
	}
	ban, err := o.DB.GetActiveProjectBan(ctx, &projectID)
	if err != nil {
		return err
	}
	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	var owner uuid.UUID
	if project != nil {
		owner, err = o.Authz.ProjectOwner(ctx, project)
		if err != nil {
			return err
		}
	}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.lift(ctx, caller, ban)
		if err != nil {
			return err
		}
		if project != nil {
			err = o.notifyOwner(ctx, owner, project, models.NotificationProjectUnbanned, models.NotificationCategoryInfo, ban.ID, nil)
			if err != nil {
				return err
			}
		}
		return o.Audit.Record(ctx, audit.Event{Action: models.AuditProjectUnbanned, Target: &projectID, After: audit.Fields{"ban_id": ban.ID}})
	})
	if err != nil || project == nil {
		return err
	}
	purgeProject(ctx, project)
	o.tellOwner(ctx, owner, emails.SendModerationEmailArgs{Notice: emails.ProjectUnbanned, Scope: project.Name})
	return nil
}

// GetProjectBan is why a project is banned, for its owner and admins too.
func (o *Operations) GetProjectBan(ctx context.Context, projectID uuid.UUID) (*models.Ban, error) {
	byPlatform, err := o.checkReader(ctx, projectID)
	if err != nil {
		return nil, err
	}
	ban, err := o.DB.GetActiveProjectBan(ctx, &projectID)
	if err != nil {
		return nil, err
	}
	if !byPlatform {
		ban.BannedBy = nil
	}
	return ban, nil
}

// WarnProject tells a project's owner what has to change, for platform
// admins.
func (o *Operations) WarnProject(ctx context.Context, caller *models.Identity, projectID uuid.UUID, reason string, deadline *time.Time) (*models.ProjectWarning, error) {
	project, err := o.asPlatformAdmin(ctx, projectID)
	if err != nil {
		return nil, err
	}
	reason, err = checkReason(reason)
	if err != nil {
		return nil, err
	}
	if deadline != nil && !deadline.After(time.Now()) {
		return nil, errs.ErrWarningDeadlinePassed
	}
	owner, err := o.Authz.ProjectOwner(ctx, project)
	if err != nil {
		return nil, err
	}
	var warning *models.ProjectWarning
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		warning, err = o.DB.CreateProjectWarning(ctx, sqlc.CreateProjectWarningParams{
			ProjectID: projectID,
			Reason:    reason,
			Deadline:  deadline,
			WarnedBy:  caller.Sub.ID,
		})
		if err != nil {
			return err
		}
		err = o.notifyOwner(ctx, owner, project, models.NotificationProjectWarned, models.NotificationCategoryAlert, warning.ID,
			map[string]any{"reason": reason, "deadline": deadline})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action: models.AuditProjectWarned, Target: &projectID, After: audit.Fields{"warning_id": warning.ID, "deadline": deadline},
		})
	})
	if err != nil {
		return nil, err
	}
	o.tellOwner(ctx, owner, emails.SendModerationEmailArgs{Notice: emails.ProjectWarned, Scope: project.Name, Reason: reason, Deadline: deadline})
	return warning, nil
}

// ListProjectWarnings lists them for the project's owner and admins too.
func (o *Operations) ListProjectWarnings(ctx context.Context, projectID uuid.UUID) ([]models.ProjectWarning, error) {
	byPlatform, err := o.checkReader(ctx, projectID)
	if err != nil {
		return nil, err
	}
	list, err := o.DB.ListProjectWarnings(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !byPlatform {
		for i := range list {
			list[i].WarnedBy = nil
		}
	}
	return list, nil
}

// ── what every operation shares ───────────────────────────────────────────

// asPlatformAdmin is the project, once the caller is known to be a platform
// admin.
func (o *Operations) asPlatformAdmin(ctx context.Context, projectID uuid.UUID) (*models.Project, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.GetProjectByID(ctx, projectID)
}

// checkReader lets in platform admins, and the project's owner and admins.
func (o *Operations) checkReader(ctx context.Context, projectID uuid.UUID) (byPlatform bool, err error) {
	err = o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		return false, err
	}
	return false, o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
}

func checkReason(reason string) (string, error) {
	reason = plaintext.Clean(reason)
	if reason == "" {
		return "", errs.ErrBanReasonRequired
	}
	return reason, nil
}

func (o *Operations) notifyOwner(ctx context.Context, owner uuid.UUID, project *models.Project, kind string, category models.NotificationCategory, reference uuid.UUID, more map[string]any) error {
	fields := map[string]any{"project_id": project.ID, "project_name": project.Name, "contact_email": o.ContactEmail}
	maps.Copy(fields, more)
	payload, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	_, err = o.DB.NotifyActiveHuman(ctx, sqlc.NotifyActiveHumanParams{
		ActorID:     owner,
		Kind:        kind,
		Category:    string(category),
		Payload:     payload,
		ReferenceID: reference,
	})
	return err
}

// tellOwner emails a project's owner, who writes to the platform about it.
func (o *Operations) tellOwner(ctx context.Context, ownerID uuid.UUID, args emails.SendModerationEmailArgs) {
	owner, err := o.DB.GetActorByID(ctx, ownerID)
	if err != nil {
		o.logUnsent(ctx, args.Notice, ownerID, err)
		return
	}
	args.ContactEmail = o.ContactEmail
	o.send(ctx, owner.ID, owner.Email, args)
}

// tellPerson emails who was banned, or isn't any more. An account that is
// gone has no email left to write to.
func (o *Operations) tellPerson(ctx context.Context, notice emails.ModerationNotice, ban *models.Ban) {
	args := emails.SendModerationEmailArgs{Notice: notice, Scope: o.AppName, Platform: ban.ProjectID == nil, Reason: ban.Reason, ContactEmail: o.ContactEmail}
	if ban.ProjectID != nil {
		project, err := o.DB.GetProjectByID(ctx, *ban.ProjectID)
		if err != nil {
			o.logUnsent(ctx, notice, *ban.ActorID, err)
			return
		}
		args.Scope = project.Name
		if project.SupportEmail != nil {
			args.ContactEmail = *project.SupportEmail
		}
	}
	o.send(ctx, *ban.ActorID, ban.Email, args)
}

// send queues the email. What it tells already happened, so a queue that
// refuses it is only logged.
func (o *Operations) send(ctx context.Context, actorID uuid.UUID, to *string, args emails.SendModerationEmailArgs) {
	if to == nil {
		return
	}
	args.ToEmail, args.AppName = *to, o.AppName
	args.Scope = strings.Join(strings.Fields(args.Scope), " ") // it goes in the subject
	err := o.Jobs.Enqueue(ctx, args)
	if err != nil {
		o.logUnsent(ctx, args.Notice, actorID, err)
	}
}

func (o *Operations) logUnsent(ctx context.Context, notice emails.ModerationNotice, actorID uuid.UUID, err error) {
	telemetry.Log().ErrorContext(ctx, "could not send a moderation email",
		slog.String("notice", string(notice)), slog.String("actor_id", actorID.String()), telemetry.Err(err))
}

func purgePerson(ctx context.Context, actorID uuid.UUID) {
	httpcache.Purge(ctx, cachetags.Directory, cachetags.Profile(actorID), cachetags.ProfilesByHandle)
}

// purgeProject clears every public page the project can be on.
func purgeProject(ctx context.Context, project *models.Project) {
	owner := cachetags.Profile(project.OwnerID)
	if project.OrganizationID != nil {
		owner = cachetags.Org(*project.OrganizationID)
	}
	httpcache.Purge(ctx, cachetags.Directory, owner)
}
