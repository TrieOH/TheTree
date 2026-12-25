package main

import (
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVersion(t *testing.T) {
	r := newRig(t, answers{}) // it needs no login
	require.Equal(t, "wspr not a release\n", r.must("version"))
	require.Equal(t, r.must("version"), r.must("--version"))
	require.Regexp(t, `(?m)^  system   \w+/\w+$`, r.must("version", "--detailed"))
}

func TestVersionOf(t *testing.T) {
	installed := func(v string) *debug.BuildInfo { return &debug.BuildInfo{Main: debug.Module{Version: v}} }
	require.Equal(t, "1.0.0", versionOf("", installed("v1.0.0"))) // go install
	require.Equal(t, "1.2.3", versionOf("v1.2.3", installed("(devel)")))
	for _, v := range []string{"", "(devel)", "v0.0.0-20261223015527-97ac975cbea9+dirty", "v1.0.1-0.20261223015527-97ac975cbea9", "v1.0.0+dirty"} {
		require.Equal(t, "not a release", versionOf("", installed(v)), v)
	}
	require.Equal(t, "not a release", versionOf("", nil))
}

func TestBuildDetails(t *testing.T) {
	info := &debug.BuildInfo{Settings: []debug.BuildSetting{
		{Key: "vcs.revision", Value: "7c8c94afe"},
		{Key: "vcs.time", Value: "2026-12-22T23:14:31Z"},
		{Key: "vcs.modified", Value: "true"},
	}}
	details := buildDetails(info)
	require.Equal(t, [2]string{"commit", "7c8c94afe, with changes on top"}, details[0])
	require.Equal(t, [2]string{"date", "2026-12-22 23:14:31 UTC"}, details[1])
	require.Len(t, buildDetails(nil), 2)
}
