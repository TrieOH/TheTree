package main

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSplitRun(t *testing.T) {
	for name, c := range map[string]struct{ args, names, command []string }{
		"only a command":        {[]string{"--", "npm", "run", "dev"}, nil, []string{"npm", "run", "dev"}},
		"no separator":          {[]string{"--timeout", "1m", "cat", "--help"}, nil, []string{"cat", "--help"}},
		"names":                 {[]string{"informd", "dev", "--", "npm"}, []string{"informd", "dev"}, []string{"npm"}},
		"flags among the names": {[]string{"informd", "--timeout", "1m", "--", "npm"}, []string{"informd"}, []string{"npm"}},
		"the command's own --":  {[]string{"web", "--", "npm", "test", "--", "-u"}, []string{"web"}, []string{"npm", "test", "--", "-u"}},
	} {
		fs := newFlags("run")
		fs.Duration("timeout", time.Second, "")
		names, command, err := splitRun(fs, c.args)
		require.NoError(t, err, name)
		require.Equal(t, c.names, names, name)
		require.Equal(t, c.command, command, name)
	}
}

func TestOnly(t *testing.T) {
	all := map[string]string{"A": "1", "B": "2", "C": "3"}
	kept, err := only(all, []string{"A", " C"}, "rig/app dev")
	require.NoError(t, err)
	require.Equal(t, map[string]string{"A": "1", "C": "3"}, kept)
	for _, bad := range []string{"D", ""} {
		_, err = only(all, []string{"A", bad}, "rig/app dev")
		require.ErrorContains(t, err, "rig/app dev has no ")
	}
}

// The rest of run replaces the process: internal/app's CLI tests cover it.
func TestRunRefuses(t *testing.T) {
	r := newRig(t, several())
	r.login()
	for want, args := range map[string][]string{
		`you have no project called "nope"`:           {"nope", "--", "true"},
		`rig/web has no environment "nope"`:           {"web", "nope", "--", "true"},
		"which environment?":                          {"web", "--", "true"},
		`"rig" can be several projects`:               {"rig", "dev", "--", "true"},
		"wspr run works like this":                    {"a", "b", "c", "--", "true"},
		`there's no command called "no-such-command"`: {"no-such-command", "dev"},
	} {
		_, err := r.wspr("", append([]string{"run"}, args...)...)
		require.ErrorContains(t, err, want)
	}
	require.NoError(t, os.WriteFile("notes.txt", nil, 0o600))
	for want, command := range map[string]string{
		`there's no command called "./nope"`:            "./nope",
		`"./notes.txt" isn't a program that can be run`: "./notes.txt",
	} {
		_, err := r.wspr("", "run", "--", command)
		require.EqualError(t, err, want)
	}
	t.Setenv(keyVariable, "wspr_svc_x")
	_, err := r.wspr("", "run", "web", "dev", "--url", r.url, "--", "true")
	require.ErrorContains(t, err, "WSPR_KEY already says")
}
