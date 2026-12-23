package main

import (
	"testing"

	"wspr/internal/names"

	"github.com/stretchr/testify/require"
)

func TestNamesFollowTheServersRule(t *testing.T) {
	for _, name := range []string{"ab", "my-app_2", "a", "", "-ab", "ab-", "My Shop", "a/b", "ab\n", "café"} {
		require.Equal(t, names.CheckSlug(name) == nil, checkName(name) == nil, "%q", name)
	}
	require.ErrorContains(t, checkName("My Shop!"), ", like my-shop")
	require.NotContains(t, checkName("é").Error(), "like")
}

func TestAScriptCreatesOnlyTheProject(t *testing.T) {
	serve := full()
	serve["POST /projects"] = `{"owner":"rig","slug":"shop"}`
	r := newRig(t, serve)
	r.login()
	require.Contains(t, r.stderr("create", "project", "shop"), "Next: wspr create env prod --project shop")
	require.NotContains(t, r.called, "POST /projects/rig/shop/environments")

	r.called = nil
	for _, args := range [][]string{{}, {"shop"}, {"project"}, {"env"}, {"project", "a", "b"}, {"project", "My Shop"}, {"project", "you/shop"}} {
		_, err := r.wspr("", append([]string{"create"}, args...)...)
		require.Error(t, err, args)
	}
	require.Empty(t, r.called)
}
