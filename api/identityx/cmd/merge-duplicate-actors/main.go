// Command merge-duplicate-actors is a one-off: it merges the human actors
// that share an email in one scope (LOWER(email), project_id) into a single
// survivor, so migration 027 (one human per email per scope, ADR-0027) can
// build its unique index. See README.md for the run order.
//
// It is a dry run unless -apply is given: every change runs inside one
// transaction per database and is rolled back at the end, so the printed
// plan is exactly what -apply would do.
//
//	merge-duplicate-actors -identityx "$IDENTITYX_DATABASE_URL" -univents "$UNIVENTS_DATABASE_URL" [-project <uuid>] [-apply]
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func main() {
	identityxURL := flag.String("identityx", os.Getenv("IDENTITYX_DATABASE_URL"), "IdentityX database URL (default $IDENTITYX_DATABASE_URL)")
	univentsURL := flag.String("univents", os.Getenv("UNIVENTS_DATABASE_URL"), "Univents database URL (default $UNIVENTS_DATABASE_URL)")
	skipUnivents := flag.Bool("skip-univents", false, "do not remap Univents (only when no Univents data can reference the merged actors)")
	project := flag.String("project", "", "only merge duplicates in this project id (default: every scope)")
	apply := flag.Bool("apply", false, "commit the merge (default: dry run, everything rolled back)")
	flag.Parse()

	err := runMain(context.Background(), *identityxURL, *univentsURL, *skipUnivents, Options{Apply: *apply, Project: *project}, os.Stdout)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "merge-duplicate-actors:", err)
		os.Exit(1)
	}
}

func runMain(ctx context.Context, identityxURL, univentsURL string, skipUnivents bool, opts Options, out io.Writer) error {
	if identityxURL == "" {
		return errors.New("-identityx (or IDENTITYX_DATABASE_URL) is required")
	}
	if univentsURL == "" && !skipUnivents {
		return errors.New("-univents (or UNIVENTS_DATABASE_URL) is required; pass -skip-univents only if Univents holds none of these actors")
	}
	idx, err := pgx.Connect(ctx, identityxURL)
	if err != nil {
		return fmt.Errorf("connect identityx: %w", err)
	}
	defer func() { _ = idx.Close(ctx) }()
	var uni *pgx.Conn
	if univentsURL != "" {
		uni, err = pgx.Connect(ctx, univentsURL)
		if err != nil {
			return fmt.Errorf("connect univents: %w", err)
		}
		defer func() { _ = uni.Close(ctx) }()
	}
	_, err = Run(ctx, idx, uni, opts, out)
	return err
}

// Options steer a run.
type Options struct {
	// Apply commits; false rolls everything back (dry run).
	Apply bool
	// Project limits the merge to one project id; empty is every scope.
	Project string
}

// Member is one human actor in a duplicate group.
type Member struct {
	ID          string
	Email       string
	ProjectID   *string
	Verified    bool
	HasPassword bool
	AuthMethod  string
}

// Group is the actors sharing one (LOWER(email), project_id): the
// survivor first, then the secondaries merged into it.
type Group struct {
	Survivor    Member
	Secondaries []Member
}

// Report is what a run did (or would do).
type Report struct {
	Groups []Group
	// Moved counts rows repointed per "db.table.column".
	Moved map[string]int64
	// Dropped counts secondary rows dropped because the survivor already
	// had the equivalent one, per "db.table".
	Dropped map[string]int64
	// Applied is true when the changes were committed.
	Applied bool
}

// The survivor rule: the earliest-verified actor, else (none verified) the
// earliest-created one, with the id as the final tie-break. A verified
// account is the one whose owner proved the email, so it keeps its id.
const duplicateGroupsSQL = `
SELECT id::text, LOWER(email), project_id::text, verified_at IS NOT NULL, password_hash IS NOT NULL, auth_method
FROM (
    SELECT a.*, count(*) OVER (PARTITION BY LOWER(a.email), a.project_id) AS n
    FROM actors a
    WHERE a.type = 'human'
      AND ($1::text = '' OR a.project_id::text = $1::text)
) d
WHERE n > 1
ORDER BY project_id NULLS FIRST, LOWER(email),
         (verified_at IS NULL), verified_at, created_at, id`

// univentsActorColumns are every Univents column holding an IdentityX actor
// id (api/univents/db/migrations). Univents has no foreign key to IdentityX,
// so they are listed by hand; a column missing in the target schema is
// skipped.
var univentsActorColumns = [][2]string{
	{"events", "owner_id"},
	{"event_members", "user_id"},
	{"editions", "created_by"},
	{"registrations", "purchaser_id"},
	{"registrations", "attendee_user_id"},
	{"purchases", "purchaser_id"},
	{"product_purchases", "purchaser_id"},
	{"product_purchases", "recipient_id"},
	{"certifications", "user_id"},
	{"cert_emission_errors", "user_id"},
	{"badge_emissions", "user_id"},
	{"signatures", "created_by"},
	{"signatures", "signatory_user_id"},
	{"signature_requests", "created_by"},
	{"signature_requests", "signatory_user_id"},
	{"ws_tokens", "user_id"},
}

// Run merges the duplicate groups. uni may be nil when Univents is skipped.
// Univents is committed before IdentityX: if the IdentityX commit then
// fails, Univents only points at survivors (which still exist) and a rerun
// finishes the merge.
func Run(ctx context.Context, idx, uni *pgx.Conn, opts Options, out io.Writer) (*Report, error) {
	rep := &Report{Moved: map[string]int64{}, Dropped: map[string]int64{}}

	idxTx, err := idx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = idxTx.Rollback(ctx) }()
	var uniTx pgx.Tx
	if uni != nil {
		uniTx, err = uni.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer func() { _ = uniTx.Rollback(ctx) }()
	}

	rep.Groups, err = loadGroups(ctx, idxTx, opts.Project)
	if err != nil {
		return nil, err
	}
	mode := "DRY RUN (rolled back; pass -apply to commit)"
	if opts.Apply {
		mode = "APPLY"
	}
	_, _ = fmt.Fprintf(out, "merge-duplicate-actors: %s\n", mode)
	_, _ = fmt.Fprintf(out, "%d duplicate group(s)\n", len(rep.Groups))
	if len(rep.Groups) == 0 {
		return rep, nil
	}
	printPlan(out, rep.Groups)

	if uniTx != nil {
		for _, g := range rep.Groups {
			for _, s := range g.Secondaries {
				err = remapUnivents(ctx, uniTx, s.ID, g.Survivor.ID, rep)
				if err != nil {
					return nil, fmt.Errorf("univents: merging %s into %s: %w", s.ID, g.Survivor.ID, err)
				}
			}
		}
	}

	refs, err := identityxActorRefs(ctx, idxTx)
	if err != nil {
		return nil, err
	}
	for _, g := range rep.Groups {
		err = mergeIdentityX(ctx, idxTx, g, refs, rep)
		if err != nil {
			return nil, fmt.Errorf("identityx: merging into %s: %w", g.Survivor.ID, err)
		}
	}

	left, err := loadGroups(ctx, idxTx, opts.Project)
	if err != nil {
		return nil, err
	}
	if len(left) > 0 {
		return nil, fmt.Errorf("%d duplicate group(s) remain after merging", len(left))
	}

	printCounts(out, rep)
	if !opts.Apply {
		_, _ = fmt.Fprintln(out, "dry run: rolled back, nothing changed")
		return rep, nil
	}
	if uniTx != nil {
		err = uniTx.Commit(ctx)
		if err != nil {
			return nil, fmt.Errorf("commit univents: %w", err)
		}
	}
	err = idxTx.Commit(ctx)
	if err != nil {
		return nil, fmt.Errorf("commit identityx (univents already committed; rerun to finish): %w", err)
	}
	rep.Applied = true
	_, _ = fmt.Fprintln(out, "applied: committed univents, then identityx")
	return rep, nil
}

func loadGroups(ctx context.Context, tx pgx.Tx, project string) ([]Group, error) {
	rows, err := tx.Query(ctx, duplicateGroupsSQL, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var groups []Group
	var key string
	for rows.Next() {
		var m Member
		err = rows.Scan(&m.ID, &m.Email, &m.ProjectID, &m.Verified, &m.HasPassword, &m.AuthMethod)
		if err != nil {
			return nil, err
		}
		k := m.Email + "|"
		if m.ProjectID != nil {
			k += *m.ProjectID
		}
		if k != key || len(groups) == 0 {
			groups = append(groups, Group{Survivor: m})
			key = k
			continue
		}
		last := &groups[len(groups)-1]
		last.Secondaries = append(last.Secondaries, m)
	}
	return groups, rows.Err()
}

func scopeLabel(p *string) string {
	if p == nil {
		return "platform"
	}
	return "project " + *p
}

func describe(m Member) string {
	return fmt.Sprintf("%s (%s, verified=%t, password=%t)", m.ID, m.AuthMethod, m.Verified, m.HasPassword)
}

func printPlan(out io.Writer, groups []Group) {
	for i, g := range groups {
		reason := "earliest verified"
		if !g.Survivor.Verified {
			reason = "none verified: earliest created"
		}
		_, _ = fmt.Fprintf(out, "\n[%d] %s <%s>\n", i+1, scopeLabel(g.Survivor.ProjectID), g.Survivor.Email)
		_, _ = fmt.Fprintf(out, "    keep   %s  [%s]\n", describe(g.Survivor), reason)
		for _, s := range g.Secondaries {
			_, _ = fmt.Fprintf(out, "    merge  %s\n", describe(s))
		}
		if pw := inheritedPassword(g); pw != nil {
			_, _ = fmt.Fprintf(out, "    password: survivor has none; takes the one of verified %s\n", pw.ID)
		}
	}
	_, _ = fmt.Fprintln(out)
}

// inheritedPassword is the secondary whose password the survivor takes
// when it has none: the first verified secondary with one. An unverified
// secondary's password is never carried over (nobody proved the email, the
// same rule as the OAuth auto-link).
func inheritedPassword(g Group) *Member {
	if g.Survivor.HasPassword {
		return nil
	}
	for i := range g.Secondaries {
		s := &g.Secondaries[i]
		if s.Verified && s.HasPassword {
			return s
		}
	}
	return nil
}

func printCounts(out io.Writer, rep *Report) {
	_, _ = fmt.Fprintln(out, "rows repointed to survivors:")
	for _, k := range sortedKeys(rep.Moved) {
		_, _ = fmt.Fprintf(out, "    %-55s %d\n", k, rep.Moved[k])
	}
	if len(rep.Dropped) > 0 {
		_, _ = fmt.Fprintln(out, "secondary rows dropped (the survivor already had one):")
		for _, k := range sortedKeys(rep.Dropped) {
			_, _ = fmt.Fprintf(out, "    %-55s %d\n", k, rep.Dropped[k])
		}
	}
}

func sortedKeys(m map[string]int64) []string {
	return slices.Sorted(maps.Keys(m))
}

func columnExists(ctx context.Context, tx pgx.Tx, table, column string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2)`, table, column).Scan(&ok)
	return ok, err
}

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

func ident(s string) string { return pgx.Identifier{s}.Sanitize() }

// remapUnivents repoints every Univents reference from the secondary to
// the survivor. A unique clash means both accounts hold the same thing:
// a ws token is dropped (ephemeral), an event membership of the secondary
// is soft-deleted (the survivor's stays), and anything else (two active
// registrations for one edition, two certificates for one program, ...)
// stops the run so a person decides.
func remapUnivents(ctx context.Context, tx pgx.Tx, from, to string, rep *Report) error {
	for _, tc := range univentsActorColumns {
		table, col := tc[0], tc[1]
		ok, err := columnExists(ctx, tx, table, col)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		key := "univents." + table + "." + col
		n, err := updateRefs(ctx, tx, table, col, from, to, func(ctid string) (bool, error) {
			switch table {
			case "ws_tokens":
				_, err := tx.Exec(ctx, `DELETE FROM ws_tokens WHERE ctid = $1::tid`, ctid)
				rep.Dropped["univents.ws_tokens"]++
				return err == nil, err
			case "event_members":
				_, err := tx.Exec(ctx, `UPDATE event_members SET deleted_at = NOW(), user_id = $2 WHERE ctid = $1::tid`, ctid, to)
				rep.Dropped["univents.event_members (soft-deleted)"]++
				return err == nil, err
			}
			return false, nil
		})
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		rep.Moved[key] += n
	}
	return nil
}

// updateRefs repoints table.col from one actor to another, one statement
// when nothing clashes. On a unique clash it goes row by row; onConflict
// resolves a clashing row (true) or leaves it, which fails the run.
func updateRefs(ctx context.Context, tx pgx.Tx, table, col, from, to string, onConflict func(ctid string) (bool, error)) (int64, error) {
	stmt := fmt.Sprintf(`UPDATE %s SET %s = $2 WHERE %s = $1`, ident(table), ident(col), ident(col))
	sp, err := tx.Begin(ctx)
	if err != nil {
		return 0, err
	}
	tag, err := sp.Exec(ctx, stmt, from, to)
	if err == nil {
		return tag.RowsAffected(), sp.Commit(ctx)
	}
	_ = sp.Rollback(ctx)
	if !isUniqueViolation(err) {
		return 0, err
	}

	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT ctid::text FROM %s WHERE %s = $1`, ident(table), ident(col)), from)
	if err != nil {
		return 0, err
	}
	ctids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	var moved int64
	for _, ctid := range ctids {
		sp, err := tx.Begin(ctx)
		if err != nil {
			return moved, err
		}
		_, err = sp.Exec(ctx, fmt.Sprintf(`UPDATE %s SET %s = $2 WHERE ctid = $1::tid`, ident(table), ident(col)), ctid, to)
		if err == nil {
			moved++
			err = sp.Commit(ctx)
			if err != nil {
				return moved, err
			}
			continue
		}
		_ = sp.Rollback(ctx)
		if !isUniqueViolation(err) {
			return moved, err
		}
		resolved, rerr := onConflict(ctid)
		if rerr != nil {
			return moved, rerr
		}
		if !resolved {
			return moved, fmt.Errorf("row %s clashes with one the survivor %s already has (%w); resolve it by hand, then rerun", ctid, to, err)
		}
	}
	return moved, nil
}

// actorRef is one IdentityX foreign-key column pointing at actors(id).
type actorRef struct{ table, column string }

// identityxActorRefs discovers every single-column foreign key onto
// actors(id) in the live schema, so the merge follows whatever migration
// level the database is at.
func identityxActorRefs(ctx context.Context, tx pgx.Tx) ([]actorRef, error) {
	rows, err := tx.Query(ctx, `
SELECT c.conrelid::regclass::text, a.attname
FROM pg_constraint c
JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1]
WHERE c.contype = 'f'
  AND c.confrelid = 'actors'::regclass
  AND array_length(c.conkey, 1) = 1
ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (actorRef, error) {
		var ref actorRef
		err := r.Scan(&ref.table, &ref.column)
		return ref, err
	})
}

// mergeIdentityX folds the secondaries into the survivor: credentials and
// account state first, then every reference, then the secondaries go.
func mergeIdentityX(ctx context.Context, tx pgx.Tx, g Group, refs []actorRef, rep *Report) error {
	to := g.Survivor.ID
	if pw := inheritedPassword(g); pw != nil {
		_, err := tx.Exec(ctx, `UPDATE actors SET password_hash = (SELECT password_hash FROM actors WHERE id = $2), updated_at = NOW() WHERE id = $1`, to, pw.ID)
		if err != nil {
			return err
		}
	}
	ids := make([]string, 0, len(g.Secondaries))
	for _, s := range g.Secondaries {
		ids = append(ids, s.ID)
	}
	// Latest sign-in wins; survivor metadata keys win over the secondaries'.
	_, err := tx.Exec(ctx, `
UPDATE actors s
SET last_login_at = GREATEST(s.last_login_at, (SELECT max(last_login_at) FROM actors WHERE id = ANY($2::uuid[]))),
    metadata = COALESCE((SELECT jsonb_object_agg(k, v) FROM actors x, jsonb_each(COALESCE(x.metadata, '{}'::jsonb)) AS e(k, v) WHERE x.id = ANY($2::uuid[])), '{}'::jsonb) || COALESCE(s.metadata, '{}'::jsonb),
    updated_at = NOW()
WHERE s.id = $1`, to, ids)
	if err != nil {
		return err
	}
	// One active member keeps the merged account active.
	hasDeactivation, err := columnExists(ctx, tx, "actors", "deactivated_at")
	if err != nil {
		return err
	}
	if hasDeactivation {
		_, err = tx.Exec(ctx, `
UPDATE actors SET deactivated_at = NULL
WHERE id = $1 AND deactivated_at IS NOT NULL
  AND EXISTS (SELECT 1 FROM actors WHERE id = ANY($2::uuid[]) AND deactivated_at IS NULL)`, to, ids)
		if err != nil {
			return err
		}
	}

	for _, from := range ids {
		// A provider the survivor already has keeps the survivor's identity:
		// one identity per provider per actor (027).
		tag, err := tx.Exec(ctx, `
DELETE FROM actor_external_identities x
WHERE x.actor_id = $1
  AND EXISTS (SELECT 1 FROM actor_external_identities s WHERE s.actor_id = $2 AND s.provider = x.provider)`, from, to)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			rep.Dropped["identityx.actor_external_identities"] += tag.RowsAffected()
		}
		for _, ref := range refs {
			key := "identityx." + ref.table + "." + ref.column
			n, err := updateRefs(ctx, tx, ref.table, ref.column, from, to, func(ctid string) (bool, error) {
				_, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE ctid = $1::tid`, ident(ref.table)), ctid)
				rep.Dropped["identityx."+ref.table]++
				return err == nil, err
			})
			if err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			rep.Moved[key] += n
		}
	}

	tag, err := tx.Exec(ctx, `DELETE FROM actors WHERE id = ANY($1::uuid[])`, ids)
	if err != nil {
		return err
	}
	rep.Moved["identityx.actors (deleted secondaries)"] += tag.RowsAffected()
	return nil
}
