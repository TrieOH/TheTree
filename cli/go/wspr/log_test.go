package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func (r *rig) log() string {
	r.t.Helper()
	path, err := logPath()
	require.NoError(r.t, err)
	text, err := os.ReadFile(path) //nolint:gosec // in the test's own folder
	require.NoError(r.t, err)
	return string(text)
}

// Secrets end up in the wrong place all the time. None may reach the log,
// which people send us, or --verbose, which they paste.
func TestNothingPrivateIsLogged(t *testing.T) {
	const canary = "hunter2"
	serve := full()
	serve["GET /projects/rig/app/environments/prod/secrets"] = `{"items":[{"name":"A","value":"hunter2-saved"}]}`
	serve["GET /projects/rig/app/environments/prod/keys"] = `{"items":[]}`
	serve["POST /projects/rig/app/environments/prod/keys"] = `{"name":"web","key":"wspr_svc_` + canary + `"}`
	serve["POST /admin/login"] = `{"token":"hunter2-token","expires_at":"2999-01-01T00:00:00Z"}`
	r := newRig(t, serve)
	r.must("profile", "add", "test", r.url)
	_, err := r.wspr("hunter2@example.com\nhunter2-password\n", "login")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile("ok.env", []byte("B=hunter2-imported\n"), 0o600))
	require.NoError(t, os.WriteFile("bad.env", []byte("B='hunter2\n"), 0o600))
	require.NoError(t, os.WriteFile("twice.env", []byte("hunter2=1\nhunter2=2\n"), 0o600))

	var said strings.Builder
	for _, args := range [][]string{
		{"set", "A=hunter2"}, {"set", "A"}, {"set", "A", "hunter2"}, {"set", "A=hunter2", "A=hunter2"}, {"set", "A", "--hunter2"},
		{"set", "A=1", "-hunter2=3"}, {"get", "A"}, {"get", "hunter2"}, {"list", "--values"}, {"list", "hunter2"}, {"list", "app", "hunter2"},
		{"unset", "hunter2"}, {"import", "ok.env"}, {"import", "bad.env"}, {"import", "twice.env"}, {"import", "hunter2.env"},
		{"use", "hunter2"}, {"use", "app", "hunter2"}, {"hunter2"}, {"--hunter2"}, {"help", "hunter2"}, {"docs", "hunter2"},
		{"create", "key", "web"}, {"create", "hunter2"}, {"create", "project", "Hunter2 hunter2"}, {"keys", "revoke", "hunter2"},
		{"keys", "delete", "hunter2"}, {"profile", "hunter2"}, {"profile", "add", "x", "http://me:hunter2@localhost"},
		{"run", "hunter2", "--", "true"}, {"run", "--only", "hunter2", "--", "true"}, {"run", "--", "hunter2"}, {"run", "hunter2=1", "./server"},
		{"run", "--timeout", "hunter2", "--", "true"}, {"list", "--url", "http://me:hunter2@localhost"}, {"list", "--profile", "hunter2"},
	} {
		func() {
			f, err := os.CreateTemp(t.TempDir(), "err")
			require.NoError(t, err)
			before := os.Stderr
			os.Stderr = f
			defer func() { os.Stderr = before }()
			_, _ = r.wspr(canary+"-typed", append([]string{"--verbose"}, args...)...)
			text, err := os.ReadFile(f.Name())
			require.NoError(t, err)
			for line := range strings.Lines(string(text)) {
				if strings.HasPrefix(line, "· ") { // the rest is what the command says to them anyway
					said.WriteString(line)
				}
			}
		}()
	}
	log := r.log()
	require.NotContains(t, strings.ToLower(log), canary)
	require.NotContains(t, strings.ToLower(said.String()), canary)

	// It's still of use.
	require.Contains(t, log, "GET /projects/rig/app/environments/prod/secrets: 200 in ")
	require.Contains(t, log, ": list\n")
	require.NotContains(t, said.String(), ": list\n")
	require.Contains(t, log, "changing secrets: 1 to save, 0 to remove")
	require.Contains(t, log, "failed after ")
	require.Contains(t, said.String(), "profile test ("+r.url+"), in use")

	r.must()
	require.Contains(t, r.log(), ": help\n")
}

func TestVerboseAnywhereButTheCommandItRuns(t *testing.T) {
	r := newRig(t, full())
	r.login()
	for _, args := range [][]string{{"--verbose", "list"}, {"list", "--verbose"}, {"list", "app", "--verbose", "prod"}} {
		require.Contains(t, r.stderr(args...), "· GET /projects/rig/app/environments", args)
	}
	require.NotContains(t, r.stderr("list"), "· ")
	names, command, err := splitRun((&app{}).flags("run"), []string{"npm", "test", "--verbose"})
	require.NoError(t, err)
	require.Empty(t, names)
	require.Equal(t, []string{"npm", "test", "--verbose"}, command)
}

func TestLogFile(t *testing.T) {
	r := newRig(t, full())
	r.must("version")
	path, err := logPath()
	require.NoError(t, err)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	require.Contains(t, r.must("version", "--detailed"), path)

	require.NoError(t, os.WriteFile(path, make([]byte, logLimit+1), 0o600))
	r.must("version")
	info, err = os.Stat(path)
	require.NoError(t, err)
	require.Less(t, info.Size(), int64(1000), "it started over")
	require.FileExists(t, path+".1")
}

func TestItWorksWithNoLog(t *testing.T) {
	r := newRig(t, full())
	blocked := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocked, nil, 0o600))
	t.Setenv("XDG_STATE_HOME", blocked) // not a folder
	r.must("version")

	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv(keyVariable, "wspr_svc_x") // a service
	r.must("version")
	require.NoDirExists(t, filepath.Join(state, "wspr"))
}

func TestTheLogHidesNoMoreThanItMust(t *testing.T) {
	serve := full()
	serve["PATCH /projects/rig/app/environments/prod/secrets"] = `{"version":2}`
	r := newRig(t, serve)
	r.login()
	r.must("set", "DB=environments") // a value that's an ordinary word
	_, err := r.wspr("", "list", "app", "typo")
	require.Error(t, err)
	_, err = r.wspr("", "keys")
	require.Error(t, err)
	require.Contains(t, r.log(), "PATCH /projects/rig/app/environments/prod/secrets: 200")
	require.Contains(t, r.log(), "GET /projects/rig/[hidden]/environments/[hidden]/secrets: 404")
	require.Contains(t, r.log(), "GET /projects/rig/app/environments/prod/keys: 404")

	said := r.stderr("list", "--verbose")
	require.NotContains(t, said, "request ")
	_, err = (&rig{t: t, url: r.url}).wspr("", "profile", "nope")
	require.Error(t, err)
	require.Contains(t, r.log(), "the reason was only on the screen")
}
