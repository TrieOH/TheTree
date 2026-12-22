package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// answers is a WSPR by its answers: "METHOD /path" to the JSON it sends.
type answers map[string]string

const (
	oneProject = `{"items":[{"owner":"rig","slug":"app"}]}`
	oneEnv     = `{"items":[{"slug":"prod","version":3}]}`
	twoSecrets = `{"items":[{"name":"A","value":"one"},{"name":"B","value":"two"}]}` //nolint:gosec // made up
)

func full() answers {
	return answers{ //nolint:gosec // a made up token
		"POST /admin/login":                  `{"token":"t","expires_at":"2999-01-01T00:00:00Z"}`,
		"GET /me":                            `{"handle":"rig"}`,
		"GET /projects":                      oneProject,
		"GET /projects/rig/app/environments": oneEnv,
		"GET /projects/rig/app/environments/prod/secrets":   twoSecrets,
		"PATCH /projects/rig/app/environments/prod/secrets": `{"version":4}`,
	}
}

type rig struct {
	t      *testing.T
	url    string
	mu     sync.Mutex
	called []string
}

// newRig is a user with an empty home, in an empty folder.
func newRig(t *testing.T, serve answers) *rig {
	t.Helper()
	r := &rig{t: t}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		call := req.Method + " " + req.URL.Path
		r.mu.Lock()
		r.called = append(r.called, call)
		r.mu.Unlock()
		body, ok := serve[call]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"detail": "no " + call})
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	r.url = server.URL
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("WSPR_URL", "")
	t.Chdir(t.TempDir())
	return r
}

// wspr runs one command with input piped in.
func (r *rig) wspr(input string, args ...string) (string, error) {
	r.t.Helper()
	in, err := os.CreateTemp(r.t.TempDir(), "in")
	require.NoError(r.t, err)
	defer func() { _ = in.Close() }()
	_, err = in.WriteString(input)
	require.NoError(r.t, err)
	_, err = in.Seek(0, io.SeekStart)
	require.NoError(r.t, err)
	var out bytes.Buffer
	a := app{in: in, out: &out}
	err = a.dispatch(r.t.Context(), args)
	return out.String(), err
}

func (r *rig) login() {
	r.t.Helper()
	_, err := r.wspr("me@example.com\npassword\n", "login", "--url", r.url)
	require.NoError(r.t, err)
}

func (r *rig) must(args ...string) string {
	r.t.Helper()
	out, err := r.wspr("", args...)
	require.NoError(r.t, err)
	return out
}

func TestAfterLoginNothingElseIsNeeded(t *testing.T) {
	r := newRig(t, full())
	r.login()
	require.Equal(t, "A=one\nB=two\n", r.must("list", "--values"))
	require.Equal(t, "two\n", r.must("get", "B"))
	require.Equal(t, "prod\n", r.must("envs"))
	require.Equal(t, r.must("envs", "list"), r.must("env"))
	r.must("set", "A=three")
	require.Contains(t, r.called, "PATCH /projects/rig/app/environments/prod/secrets")
}

func TestStatus(t *testing.T) {
	r := newRig(t, full())
	r.login()
	require.Equal(t, "✓ Logged in as rig  "+r.url+"\n\nrig\n  app\n    prod  2 secrets  ● in use\n", r.must("status"))
}

func TestHelp(t *testing.T) {
	r := newRig(t, full())
	r.login()
	r.called = nil
	require.Equal(t, usage, r.must())
	require.Equal(t, usage, r.must("--help"))
	for word := range details {
		require.Contains(t, usage, "\n  "+word+" ")
		require.Contains(t, r.must(word, "--help"), "\n  wspr "+word)
		require.Equal(t, r.must(word, "--help"), r.must("help", word))
	}
	for name := range commands {
		word, _, _ := strings.Cut(name, " ")
		require.Contains(t, details, word)
	}
	_, err := r.wspr("", "get")
	require.ErrorContains(t, err, "wspr get works like this:")
	require.Empty(t, r.called)
}

func TestLoggedOutThereIsOnlyTheLogin(t *testing.T) {
	r := newRig(t, full())
	for _, args := range [][]string{{}, {"help"}, {"--help"}, {"set", "--help"}, {"help", "set"}, {"run"}} {
		require.Equal(t, welcome, r.must(args...), args)
	}
	for _, args := range [][]string{{"list"}, {"set", "A=1"}, {"set"}, {"status"}, {"use"}, {"init"}, {"run", "true"}} {
		_, err := r.wspr("", args...)
		require.ErrorIs(t, err, errLoggedOut, args)
	}
	r.must("logout")
	require.Empty(t, r.called)
}

func TestAServiceNamesItsWSPR(t *testing.T) {
	r := newRig(t, full())
	t.Setenv(keyVariable, "wspr_svc_x")
	_, err := r.wspr("", "run", "true")
	require.ErrorContains(t, err, "Set WSPR_URL")
}

func several() answers {
	serve := full()
	serve["GET /projects"] = `{"items":[{"owner":"rig","slug":"app"},{"owner":"rig","slug":"web"}]}`
	serve["GET /projects/rig/web/environments"] = `{"items":[{"slug":"dev"},{"slug":"prod"}]}`
	serve["GET /projects/rig/web/environments/dev/secrets"] = `{"items":[{"name":"W"}]}`
	serve["GET /projects/rig/web/environments/prod/secrets"] = `{"items":[]}`
	return serve
}

func TestAScriptIsNeverGuessedFor(t *testing.T) {
	r := newRig(t, several())
	r.login()
	_, err := r.wspr("", "unset", "A")
	require.ErrorContains(t, err, "which project? Pass --project, or run wspr use. There are: rig/app, rig/web")
	_, err = r.wspr("", "unset", "A", "--project", "web")
	require.ErrorContains(t, err, "which environment? Pass --env, or run wspr use. There are: dev, prod")
	require.NotContains(t, strings.Join(r.called, " "), "PATCH")
}

func TestUse(t *testing.T) {
	r := newRig(t, several())
	r.login()
	_, err := r.wspr("", "use", "web", "nope")
	require.ErrorContains(t, err, "There are: dev, prod")
	r.must("use", "web", "dev")
	require.Regexp(t, `dev +1 secret +● in use`, r.must("list"))
	require.Regexp(t, `dev +1 secret +● in use`, r.must("status"))

	// Another project's environment isn't assumed to be the one in use.
	r.called = nil
	r.must("list", "--project", "app")
	require.Contains(t, r.called, "GET /projects/rig/app/environments/prod/secrets")

	r.login() // logging in again keeps it
	require.Regexp(t, `dev +1 secret +● in use`, r.must("list"))
}

func TestAFolderHasItsOwn(t *testing.T) {
	r := newRig(t, several())
	r.login()
	r.must("use", "web", "dev")
	r.must("init", "--project", "app", "--env", "prod")
	require.Equal(t, "two\n", r.must("get", "B"))
	t.Chdir(t.TempDir())
	require.Regexp(t, `dev +1 secret +● in use`, r.must("list"))
}

func TestTheProjectInUseIsOnlyForItsOwnWSPR(t *testing.T) {
	r := newRig(t, several())
	r.login()
	r.must("use", "web", "dev")
	got, err := target{url: "https://other.example.com"}.resolve()
	require.NoError(t, err)
	require.Equal(t, target{url: "https://other.example.com"}, got)
}

func TestAServiceNeedsNoHomeFolder(t *testing.T) {
	newRig(t, full())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	t.Setenv("WSPR_URL", "https://wspr.example.com")
	got, err := target{}.resolve()
	require.NoError(t, err)
	require.Equal(t, "https://wspr.example.com", got.url)
}

func TestColorsOnlyChangeTheLook(t *testing.T) {
	codes := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, text := range []string{usage, welcome, details["set"], details["keys"]} {
		painted := paintHelp(style{on: true}, text)
		require.NotEqual(t, text, painted)
		require.Equal(t, strings.ReplaceAll(text, ":\n", "\n"), codes.ReplaceAllString(painted, ""))
		require.Equal(t, text, paintHelp(style{}, text))
	}
}

func TestTheLogoFitsWithoutFullColor(t *testing.T) {
	require.Equal(t, logo, style{on: true, full: true}.fit(logo))
	fitted := style{on: true}.fit(logo)
	require.NotContains(t, fitted, ";2;")
	require.Equal(t, "1;38;5;167", style{}.fit("1;38;2;206;70;104"))
	require.Equal(t, "38;5;88", style{}.fit("38;2;142;31;65"), "dark red, not magenta")
}

func TestListGoesAsDeepAsAsked(t *testing.T) {
	r := newRig(t, several())
	r.login()
	require.Equal(t, "rig\n"+
		"  app\n    prod  2 secrets\n"+
		"  web\n    dev   1 secret\n    prod  0 secrets\n", r.must("list"))
	require.Equal(t, "rig\n  web\n    dev   1 secret\n      W\n    prod  0 secrets\n", r.must("list", "web"))
	require.Equal(t, "W\n", r.must("list", "web", "dev"))
	require.Equal(t, "W\n", r.must("list", "rig/web", "dev"))
	require.Equal(t, "W\n", r.must("list", "--project", "web", "--env", "dev"))

	// Values are never spilled for everything at once.
	_, err := r.wspr("", "list", "--values")
	require.ErrorContains(t, err, "which project?")
	r.must("use", "web", "dev")
	require.Equal(t, "W\n", r.must("list", "--values"))
}
