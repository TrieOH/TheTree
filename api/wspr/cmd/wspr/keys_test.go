package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKeys(t *testing.T) {
	serve := full()
	const path = "/projects/rig/app/environments/prod/keys"
	serve["GET "+path] = `{"items":[
		{"id":"00000000-0000-7000-8000-000000000001","name":"web","created_at":"2026-01-02T12:00:00Z"},
		{"id":"00000000-0000-7000-8000-000000000002","name":"job","created_at":"2026-01-02T12:00:00Z"},
		{"id":"00000000-0000-7000-8000-000000000003","name":"job","created_at":"2026-01-02T12:00:00Z"},
		{"id":"00000000-0000-7000-8000-000000000004","name":"old","created_at":"2026-01-02T12:00:00Z","revoked_at":"2026-01-03T12:00:00Z"}]}`
	serve["POST "+path] = `{"name":"web","key":"wspr_svc_x"}`
	serve["DELETE "+path+"/00000000-0000-7000-8000-000000000001"] = `{}`
	r := newRig(t, serve)
	r.login()

	require.Equal(t, "web  active  created 2026-01-02\n"+
		"job  active  created 2026-01-02  00000000-0000-7000-8000-000000000002\n"+
		"job  active  created 2026-01-02  00000000-0000-7000-8000-000000000003\n", r.must("keys"))
	require.Contains(t, r.stderr("keys"), "1 revoked key not shown")
	require.Contains(t, r.must("keys", "--all"), "old  revoked 2026-01-03  created 2026-01-02\n")

	require.Equal(t, "wspr_svc_x\n", r.must("create", "key", "web", "--raw"))
	require.Equal(t, "WSPR_KEY=wspr_svc_x\n", r.must("create", "key", "web"))
	require.Contains(t, r.stderr("keys", "revoke", "web"), "✓ Revoked the key web of rig/app prod.")
	for want, args := range map[string][]string{
		"Revoke one by its ID:\n  00000000-0000-7000-8000-000000000002": {"revoke", "job"},
		`no active key called "old"`:                                    {"revoke", "old"},
		"wspr keys works like this":                                     {"revoke"},
		`no environment "nope"`:                                         {"app", "nope"},
	} {
		_, err := r.wspr("", append([]string{"keys"}, args...)...)
		require.ErrorContains(t, err, want)
	}
}

func TestNoKeysSaysHowToCreateOne(t *testing.T) {
	serve := full()
	serve["GET /projects/rig/app/environments/prod/keys"] = `{"items":[]}`
	r := newRig(t, serve)
	r.login()
	require.Contains(t, r.stderr("keys"), "Create one with wspr create key <name>\n")

	serve = several()
	serve["GET /projects/rig/web/environments/dev/keys"] = `{"items":[]}`
	r = newRig(t, serve)
	r.login()
	r.must("use", "app", "prod")
	require.Contains(t, r.stderr("keys", "--project", "web", "--env", "dev"), "wspr create key <name> --project rig/web --env dev\n")
	require.Contains(t, r.stderr("keys", "web", "dev"), "wspr create key <name> --project rig/web --env dev\n")
	require.Contains(t, r.must("status"), "● Using rig/app prod") // it only looked
}
