package invitations_test

import (
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/features/invitations"
	"IdentityX/internal/testsetup"
)

// TestDeleteEndedInvitationsRealDB — 30 days from when each one ended, with
// the notifications that repeat it.
func TestDeleteEndedInvitationsRealDB(t *testing.T) {
	const oneDay = 24 * time.Hour
	const justUnder = invitations.InvitationRetention - time.Minute
	f := testsetup.New(t)
	owner := f.Actor("owner@example.com")
	org := f.Org(owner, "acme").ID
	count := func(sql string, args ...any) (n int) {
		err := f.Pool.QueryRow(t.Context(), sql, args...).Scan(&n)
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return n
	}
	type invitation struct {
		id    uuid.UUID
		stays bool
	}
	all := map[string]invitation{}
	add := func(name, status string, expired time.Duration, responded *time.Duration, stays bool) {
		var at *time.Time
		if responded != nil {
			at = new(time.Now().Add(-*responded))
		}
		var id uuid.UUID
		err := f.Pool.QueryRow(t.Context(), `INSERT INTO invitations (target_kind, organization_id, email, role, invited_by, token_hash, status, expires_at, responded_at)
			VALUES ('organization', $1, $2, 'member', $3, $2, $4, $5, $6) RETURNING id`, org, name+"@example.com", owner.ID, status, time.Now().Add(-expired), at).Scan(&id)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		f.Exec(`INSERT INTO notifications (actor_id, kind, reference_id) VALUES ($1, 'invitation_accepted', $2), ($1, 'org_invitation', $2)`, owner.ID, id)
		all[name] = invitation{id, stays}
	}
	add("open", "pending", -oneDay, nil, true)
	for _, status := range []string{"accepted", "declined", "revoked"} {
		add(status+"-30", status, 23*oneDay, new(30*oneDay), false)
		add(status+"-29", status, 60*oneDay, new(justUnder), true)
	}
	add("expired-30", "expired", 30*oneDay, nil, false)
	add("expired-29", "expired", justUnder, nil, true)
	add("unnoticed", "pending", 31*oneDay, nil, false) // the same run expires it first
	add("just-expired", "pending", time.Minute, nil, true)
	f.Exec(`INSERT INTO notifications (actor_id, kind, reference_id) SELECT $1, 'something_else', id FROM invitations`, owner.ID)

	err := invitations.New(invitations.Deps{DB: f.DB}).ExpirePending(t.Context())
	if err != nil {
		t.Fatalf("expire: %v", err)
	}
	for name, inv := range all {
		rows, notified := 0, 1
		if inv.stays {
			rows, notified = 1, 3
		}
		if n := count(`SELECT COUNT(*) FROM invitations WHERE id = $1`, inv.id); n != rows {
			t.Errorf("%s: %d rows, want %d", name, n, rows)
		}
		if n := count(`SELECT COUNT(*) FROM notifications WHERE reference_id = $1`, inv.id); n != notified {
			t.Errorf("%s: %d notifications, want %d", name, n, notified)
		}
	}
}
