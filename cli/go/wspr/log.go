package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"trieoh.com/wspr/internal/client"
	"trieoh.com/wspr/servicekey"
)

// The log is for people to send us when something goes wrong, so it must be
// safe to send. It gets what each command did, never what was typed: a value
// can end up in the wrong place, like "wspr set API_KEY hunter2".

// logLimit is when the log starts over, keeping the one before.
const logLimit = 1 << 20

// logger writes to the log file, and to the terminal with --verbose. A nil
// one does nothing.
type logger struct {
	mu      sync.Mutex
	file    io.Writer // nil when there's nowhere to write
	path    string
	id      string // tells apart commands running at once
	began   time.Time
	verbose bool
	style   style
	early   []string // from before --verbose was read
	typed   []string // hidden in addresses that weren't found
	secrets []string // hidden everywhere, in case
}

// logPath is in the state folder: what's kept between runs, but isn't
// settings.
func logPath() (string, error) {
	dir := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "wspr", "wspr.log"), nil
}

// newLogger never fails: a command works without its log. A service, which
// has a key, writes no file: it's no person's computer.
func newLogger(s style, args []string) *logger {
	id := make([]byte, 2)
	_, _ = rand.Read(id)
	l := &logger{id: hex.EncodeToString(id), began: time.Now(), style: s}
	for _, arg := range args {
		_, value, _ := strings.Cut(arg, "=") // --env=prod
		l.typed = append(l.typed, arg, value)
	}
	if os.Getenv(keyVariable) != "" {
		l.hide(os.Getenv(keyVariable))
		return l
	}
	path, err := logPath()
	if err != nil {
		return l
	}
	l.file, err = openLog(path)
	if err != nil {
		l.file = nil
		return l
	}
	l.path = path
	return l
}

func openLog(path string) (*os.File, error) {
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err == nil && info.Size() > logLimit {
		err = os.Rename(path, path+".1")
		if err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // our own file, in the user's state folder
}

// add writes one line. Never pass it anything the user typed, or a value.
func (l *logger) add(format string, args ...any) {
	line := l.without(fmt.Sprintf(format, args...))
	l.write(line, line)
}

// without takes out known secrets, in case one got this far.
func (l *logger) without(line string) string {
	if l == nil {
		return line
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, secret := range l.secrets {
		line = strings.ReplaceAll(line, secret, hidden)
	}
	return line
}

// write puts one line in the file and shows the other, when there is one.
// Some things only help whoever gets the file.
func (l *logger) write(inFile, shown string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		inFile = strings.ReplaceAll(inFile, "\n", " ")
		_, _ = fmt.Fprintf(l.file, "%s %s %s\n", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), l.id, inFile)
	}
	switch {
	case shown == "":
	case l.verbose:
		l.show(shown)
	default:
		l.early = append(l.early, shown)
	}
}

func (l *logger) show(line string) { fmt.Fprintln(os.Stderr, l.style.dim("· "+line)) }

// speak turns on --verbose, starting with what it missed.
func (l *logger) speak() {
	if l == nil || l.verbose {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.verbose = true
	for _, line := range l.early {
		l.show(line)
	}
	l.early = nil
}

const hidden = "[hidden]"

// hide keeps values out of the log, wherever they might turn up. Short ones
// would hide half of it, and are no secret.
func (l *logger) hide(values ...string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, value := range values {
		if len(value) >= 6 {
			l.secrets = append(l.secrets, value)
		}
	}
}

// kindOf says what went wrong without repeating the error, which can have what
// the user typed or a line of their .env file. Only errors known to have
// neither are written as they are.
func kindOf(err error) string {
	if p, ok := errors.AsType[*client.ProblemError](err); ok {
		return fmt.Sprintf("WSPR refused with %d", p.Status)
	}
	if unreachable, ok := errors.AsType[*client.UnreachableError](err); ok {
		return unreachable.Error()
	}
	if garbled, ok := errors.AsType[*client.GarbledError](err); ok {
		return garbled.Error()
	}
	if file, ok := errors.AsType[*configError](err); ok {
		return file.path + " can't be read" // one has the logins, so not why
	}
	for _, known := range []error{errLoggedOut, errNoProjects, servicekey.ErrMalformed, servicekey.ErrUndecryptable} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	if errno, ok := errors.AsType[syscall.Errno](err); ok {
		return errno.Error()
	}
	return "what was typed didn't work; the reason was only on the screen"
}

// started is only for the file: whoever ran it knows what they ran.
func (l *logger) started(command string) {
	info, _ := debug.ReadBuildInfo()
	l.write(fmt.Sprintf("wspr %s on %s/%s: %s", versionOf(version, info), runtime.GOOS, runtime.GOARCH, command), "")
}

func (l *logger) ended(err error) {
	if l == nil {
		return
	}
	took := time.Since(l.began).Round(time.Millisecond)
	switch {
	case err == nil:
		l.add("done in %s", took)
	case errors.Is(err, errCancelled):
		l.add("cancelled after %s", took)
	default:
		failed := fmt.Sprintf("failed after %s", took)
		l.write(l.without(failed+": "+kindOf(err)), failed) // the error itself is shown next
	}
}

// exchanged is one request to WSPR. Its path can have names of projects and
// environments, and IDs. What was typed is only a name if WSPR knows it.
func (l *logger) exchanged(e client.Exchange) {
	if l == nil {
		return
	}
	if e.Status < 200 || e.Status > 299 {
		e.Path = l.withoutTyped(e.Path)
	}
	took := e.Took.Round(time.Millisecond)
	if e.Err != nil {
		l.add("%s %s: no answer after %s: %s", e.Method, e.Path, took, e.Err)
		return
	}
	line := fmt.Sprintf("%s %s: %d in %s", e.Method, e.Path, e.Status, took)
	inFile := line
	if e.RequestID != "" {
		inFile += ", request " + e.RequestID
	}
	l.write(inFile, line)
}

// withoutTyped hides what was typed in /projects/{owner}/{project}/..., the
// only paths with names in them.
func (l *logger) withoutTyped(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) < 3 || parts[1] != "projects" {
		return path
	}
	for i := 2; i < len(parts); i++ {
		for _, typed := range l.typed {
			if parts[i] != "" && slices.Contains(strings.Split(typed, "/"), parts[i]) && !slices.Contains(pathWords, parts[i]) {
				parts[i] = hidden
				break
			}
		}
	}
	return strings.Join(parts, "/")
}

// pathWords are the API's own, which a command can be called too.
var pathWords = []string{"environments", "secrets", "keys", "revoked-keys"}
