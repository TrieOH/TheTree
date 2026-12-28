package secrets_test

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"wspr/internal/testsetup/api"

	"github.com/stretchr/testify/require"
	"trieoh.com/wspr/servicekey"
)

// shell runs the real wspr command in its own home and folder.
type shell struct {
	t         *testing.T
	bin, home string
	dir       string
	env       []string
}

func newShell(t *testing.T) *shell {
	t.Helper()
	home := t.TempDir()
	bin := filepath.Join(home, "wspr")
	out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "trieoh.com/wspr").CombinedOutput() //nolint:gosec // a path in the test's own folder
	require.NoError(t, err, string(out))
	return &shell{
		t: t, bin: bin, home: home, dir: t.TempDir(),
		env: []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "XDG_CONFIG_HOME=" + home + "/config"},
	}
}

type result struct {
	out, err string
	code     int
}

func (s *shell) command(stdin string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(s.t.Context(), s.bin, args...) //nolint:gosec // the binary this test built
	cmd.Env, cmd.Dir, cmd.Stdin = s.env, s.dir, strings.NewReader(stdin)
	return cmd
}

func (s *shell) run(stdin string, args ...string) result {
	s.t.Helper()
	cmd := s.command(stdin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if _, exited := errors.AsType[*exec.ExitError](err); !exited {
		require.NoError(s.t, err)
	}
	return result{stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()}
}

func (s *shell) ok(stdin string, args ...string) string {
	s.t.Helper()
	r := s.run(stdin, args...)
	require.Zero(s.t, r.code, "wspr %v: %s", args, r.err)
	return r.out
}

func (s *shell) fails(want string, args ...string) {
	s.t.Helper()
	r := s.run("", args...)
	require.Equal(s.t, 1, r.code, "wspr %v: %s", args, r.out)
	require.Contains(s.t, r.err, want)
	require.Empty(s.t, r.out)
}

// ready is a shell logged in, with sophia/shop's prod set up through the
// command alone.
func ready(t *testing.T) *shell {
	t.Helper()
	a := api.New(t)
	_, err := a.Admins.Create(t.Context(), "sophia", api.AdminEmail, api.AdminPassword)
	require.NoError(t, err)
	server := httptest.NewServer(a.Handler)
	t.Cleanup(server.Close)

	s := newShell(t)
	s.fails("not logged in", "list")
	s.ok("", "profile", "add", "test", server.URL)
	s.ok(api.AdminEmail+"\n"+api.AdminPassword+"\n", "login")
	s.ok("", "create", "project", "shop")
	s.ok("", "create", "env", "prod")
	return s
}

func TestCLIFromAnEmptyDatabase(t *testing.T) {
	s := ready(t)
	require.Empty(t, s.ok("", "list")) // no secrets yet

	s.ok("", "set", "FOO=bar=baz", "EMPTY=")
	s.ok("piped $value\n", "set", "PIPED")
	require.NoError(t, os.WriteFile(filepath.Join(s.dir, "x.env"), []byte("A=1\nB='two\nlines'\nBLANK=   # note\n"), 0o600))
	s.ok("", "import", "x.env")
	s.ok("C=3\n", "import", "-")
	s.ok("", "unset", "EMPTY", "C")
	require.Equal(t, "A\nB\nBLANK\nFOO\nPIPED\n", s.ok("", "list"))
	require.Equal(t, "A=1\nB=\"two\\nlines\"\nBLANK=\"\"\nFOO=bar=baz\nPIPED=\"piped \\$value\"\n", s.ok("", "list", "--values"))

	key := strings.TrimSpace(s.ok("", "create", "key", "shop", "--raw"))
	s.env = append(s.env, "WSPR_KEY="+key, "FOO=from outside", "KEPT=yes")
	require.Equal(t, "bar=baz|two\nlines|piped $value|yes|unset\n",
		s.ok("", "run", "--", "sh", "-c", `echo "$FOO|$B|$PIPED|$KEPT|${WSPR_KEY-unset}"`))
	require.Equal(t, "bar=baz|unset|yes\n", s.ok("", "run", "--only", "FOO", "--", "sh", "-c", `echo "$FOO|${B-unset}|$KEPT"`))
	s.fails(`the environment of this WSPR_KEY has no "NOPE"`, "run", "--only", "FOO,NOPE", "--", "true")

	// Nothing but the binary, the session and what this test wrote is on disk.
	for _, root := range []string{s.home, s.dir} {
		require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || path == s.bin || filepath.Base(path) == "x.env" {
				return err
			}
			content, err := os.ReadFile(path) //nolint:gosec // in the test's own folders
			require.NotContains(t, string(content), "piped")
			require.NotContains(t, string(content), key)
			return err
		}))
	}
}

// In the spike, flags after an argument were silently ignored.
func TestCLIFlagsWorkAfterArguments(t *testing.T) {
	s := ready(t)
	s.ok("", "create", "env", "dev")
	s.ok("", "set", "WHERE=dev", "--env", "dev")
	s.ok("", "set", "--env=dev", "FIRST=1", "--project", "sophia/shop", "LAST=2")
	require.Equal(t, "sophia\n  shop\n    dev   3 secrets\n    prod  0 secrets\n", s.ok("", "list"))
	require.Equal(t, "FIRST\nLAST\nWHERE\n", s.ok("", "list", "--env", "dev"))
	s.fails("flag provided but not defined", "set", "A=1", "--evn", "dev")
	s.fails("environment not found", "set", "A=1", "--env", "nope")
	s.fails("isn't a project", "list", "--project", "a/b/c")
	s.fails("your own handle", "create", "project", "other/shop")
	s.fails("works like this", "create", "key")
	s.fails("can't be a name", "create", "project", "My Shop")
	s.fails("already have a project called shop", "create", "project", "shop")
	s.fails("already has an environment called dev", "create", "env", "dev")
}

func TestCLIRunIsTheService(t *testing.T) {
	s := ready(t)
	key := strings.TrimSpace(s.ok("", "create", "key", "shop", "--raw"))
	s.env = append(s.env, "WSPR_KEY="+key)

	require.Equal(t, 42, s.run("", "run", "--", "sh", "-c", "exit 42").code)
	require.Equal(t, "from stdin", s.ok("from stdin", "run", "cat"))

	// The signal reaches the service itself, which picks its own exit code.
	cmd := s.command("", "run", "--", "sh", "-c", `trap 'exit 7' TERM; echo ready; while :; do sleep 0.05; done`)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	line := make([]byte, len("ready\n"))
	_, err = stdout.Read(line)
	require.NoError(t, err)
	require.NoError(t, cmd.Process.Signal(syscall.SIGTERM))
	_ = cmd.Wait()
	require.Equal(t, 7, cmd.ProcessState.ExitCode())

	s.fails(`there's no command called "no-such-command"`, "run", "--", "no-such-command")
	require.Contains(t, s.ok("", "run", "--"), "Start your app")
}

func TestCLIRunAsAPersonTakesNames(t *testing.T) {
	s := ready(t)
	s.ok("", "create", "env", "dev")
	s.ok("", "set", "WHERE=dev", "--env", "dev")
	s.ok("", "set", "WHERE=prod", "--env", "prod")
	show := []string{"--", "sh", "-c", "echo $WHERE"}
	require.Equal(t, "dev\n", s.ok("", append([]string{"run", "shop", "dev"}, show...)...))
	require.Equal(t, "prod\n", s.ok("", append([]string{"run", "sophia/shop", "--env", "prod"}, show...)...))
	s.fails("which environment?", append([]string{"run"}, show...)...)
	s.ok("", "use", "shop", "prod")
	require.Equal(t, "prod\n", s.ok("", append([]string{"run"}, show...)...))
	require.Equal(t, "dev\n", s.ok("", append([]string{"run", "shop", "dev"}, show...)...))
}

func TestCLIRunRefusesABadKeyAtOnce(t *testing.T) {
	s := ready(t)
	key := strings.TrimSpace(s.ok("", "create", "key", "shop", "--raw"))
	s.ok("", "keys", "revoke", "shop")
	require.Contains(t, s.ok("", "keys", "--all"), "revoked")
	require.Empty(t, s.ok("", "keys"))
	s.fails("no active key", "keys", "revoke", "shop")
	s.ok("", "create", "key", "second", "--raw")
	s.fails("still works", "keys", "delete", "second")
	s.ok("", "keys", "delete", "shop")
	require.NotContains(t, s.ok("", "keys", "--all"), "shop")
	s.ok("", "keys", "revoke", "second")
	s.ok("", "keys", "delete", "--all")
	require.Empty(t, s.ok("", "keys", "--all"))

	base := s.env
	start := time.Now()
	for _, bad := range []struct{ key, want string }{
		{key, "unknown or revoked"},
		{servicekey.New(), "unknown or revoked"},
		{"typo", "isn't a WSPR service key"},
	} {
		s.env = slices.Concat(base, []string{"WSPR_KEY=" + bad.key})
		s.fails(bad.want, "run", "--", "true")
	}
	require.Less(t, time.Since(start), 10*time.Second)
}

func TestCLISessionIsPrivateAndTiedToItsWSPR(t *testing.T) {
	s := ready(t)
	info, err := os.Stat(filepath.Join(s.home, "config", "wspr", "sessions.json"))
	require.NoError(t, err)
	require.Equal(t, fs.FileMode(0o600), info.Mode().Perm())

	// Another WSPR doesn't get the token.
	s.fails("no profile for http://127.0.0.1:1", "list", "--url", "http://127.0.0.1:1")
	s.fails("isn't HTTPS", "profile", "add", "other", "http://wspr.example.com")

	s.ok("", "logout")
	s.fails("not logged in", "list")
}
