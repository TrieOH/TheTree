package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"wspr/errs"
	"wspr/internal/config"
	"wspr/internal/features/admin"
	"wspr/internal/names"
	"wspr/internal/problems"
	"wspr/internal/sqlc"

	libconfig "github.com/TrieOH/ts/kit/config"
	"github.com/TrieOH/ts/kit/database"
	"golang.org/x/term"
)

const usage = `usage:
  migrate                 create or update the database's tables
  admin create            make the super admin (only once)
  admin reset-password    set a new password and end every session`

var errPasswordsDiffer = errors.New("the passwords are different")

func runAdmin(ctx context.Context, args []string) error {
	if len(args) != 1 || (args[0] != "create" && args[0] != "reset-password") {
		return errors.New(usage)
	}
	cfg := libconfig.Load[config.Config]()
	pool, err := database.SetupDB(ctx, libconfig.DBConnectionConfig(cfg.Postgres), problems.Constraints())
	if err != nil {
		return err
	}
	defer database.CloseDB(pool)
	repo := admin.NewRepo(sqlc.New(pool))
	ops := admin.New(admin.Deps{Admin: repo, Tx: database.NewPGXTxRunner(pool)})

	interactive := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd())) && os.Getenv("TERM") != "dumb"
	in := prompter{
		in:          bufio.NewReader(os.Stdin),
		tty:         os.Stdin,
		out:         os.Stderr,
		style:       styleFor(os.Stderr),
		interactive: interactive,
	}
	if args[0] == "reset-password" {
		password, err := in.newPassword()
		if err != nil {
			return err
		}
		err = ops.ResetPassword(ctx, password)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(os.Stderr, "Password changed. Every session was ended.")
		return nil
	}

	// Refuse before prompting when an admin already exists.
	_, err = repo.Get(ctx)
	if err == nil {
		return errs.ErrAdminExists
	}
	if !errors.Is(err, errs.ErrNoAdmin) {
		return err
	}

	email, err := in.askField(emailField(), admin.CheckEmail)
	if err != nil {
		return err
	}
	handle, err := in.askField(handleField(), names.CheckHandle)
	if err != nil {
		return err
	}
	password, err := in.newPassword()
	if err != nil {
		return err
	}
	created, err := ops.Create(ctx, handle, email, password)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(os.Stderr, "Created the admin %s (%s).\n", created.Handle, created.Email)
	return nil
}

func emailField() fieldSpec {
	return fieldSpec{
		label: "Email",
		hint:  "used to log in with wspr login",
		validate: func(v string) (bool, string) {
			err := admin.CheckEmail(v)
			if err != nil {
				return false, "enter a valid email address"
			}
			return true, "valid email"
		},
	}
}

func handleField() fieldSpec {
	return fieldSpec{
		label: "Handle",
		hint:  "your projects will be <handle>/<project>",
		validate: func(v string) (bool, string) {
			err := names.CheckHandle(v)
			if err == nil {
				return true, fmt.Sprintf("projects will be %s/<project>", v)
			}
			if errors.Is(err, errs.ErrHandleReserved) {
				return false, fmt.Sprintf("%q is reserved", v)
			}
			return false, "2 to 39 lowercase letters, digits, - or _, starting and ending with a letter or digit"
		},
	}
}

func passwordField() fieldSpec {
	return fieldSpec{
		label:  "Password",
		hint:   fmt.Sprintf("at least %d characters", admin.MinPasswordLength),
		masked: true,
		validate: func(v string) (bool, string) {
			n := utf8.RuneCountInString(v)
			if n >= admin.MinPasswordLength {
				return true, fmt.Sprintf("%d characters", n)
			}
			need := admin.MinPasswordLength - n
			return false, fmt.Sprintf("%d/%d characters (%d more needed)", n, admin.MinPasswordLength, need)
		},
	}
}

func confirmPasswordField(first string) fieldSpec {
	return fieldSpec{
		label:  "Password again",
		hint:   "type the same password again",
		masked: true,
		validate: func(v string) (bool, string) {
			if v == first {
				return true, "matches"
			}
			return false, "does not match"
		},
	}
}

// prompter asks on a terminal with live validation, or reads one answer per
// line from piped input.
type prompter struct {
	in          *bufio.Reader
	tty         *os.File
	out         io.Writer
	style       termStyle
	interactive bool
}

func (p prompter) writer() io.Writer {
	if p.out != nil {
		return p.out
	}
	return os.Stderr
}

func (p prompter) line(label string) (string, error) {
	_, _ = fmt.Fprint(p.writer(), label)
	text, err := p.in.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || text == "") {
		return "", fmt.Errorf("reading the answer: %w", err)
	}
	return strings.TrimRight(text, "\r\n"), nil
}

func (p prompter) askField(spec fieldSpec, check func(string) error) (string, error) {
	if p.interactive && p.tty != nil {
		return askLive(p.tty, p.writer(), p.style, spec)
	}
	return p.askUntil(spec.label+": ", check)
}

func (p prompter) askUntil(label string, check func(string) error) (string, error) {
	for {
		value, err := p.line(label)
		if err != nil {
			return "", err
		}
		err = check(value)
		if err == nil {
			return value, nil
		}
		if !p.interactive {
			return "", err
		}
		_, _ = fmt.Fprintln(p.writer(), err)
	}
}

func (p prompter) password(label string) (string, error) {
	if p.interactive && p.tty != nil && term.IsTerminal(int(p.tty.Fd())) {
		_, _ = fmt.Fprint(p.writer(), label)
		text, err := term.ReadPassword(int(p.tty.Fd()))
		_, _ = fmt.Fprintln(p.writer())
		return string(text), err
	}
	return p.line(label)
}

func (p prompter) newPassword() (string, error) {
	if p.interactive && p.tty != nil {
		password, err := askLive(p.tty, p.writer(), p.style, passwordField())
		if err != nil {
			return "", err
		}
		_, err = askLive(p.tty, p.writer(), p.style, confirmPasswordField(password))
		if err != nil {
			return "", err
		}
		return password, nil
	}
	label := fmt.Sprintf("Password (at least %d characters): ", admin.MinPasswordLength)
	for {
		password, err := p.password(label)
		if err != nil {
			return "", err
		}
		err = admin.CheckPassword(password)
		if err != nil {
			if !p.interactive {
				return "", err
			}
			_, _ = fmt.Fprintln(p.writer(), err)
			continue
		}
		again, err := p.password("Password again: ")
		if err != nil {
			return "", err
		}
		if password != again {
			if !p.interactive {
				return "", errPasswordsDiffer
			}
			_, _ = fmt.Fprintln(p.writer(), errPasswordsDiffer)
			continue
		}
		return password, nil
	}
}
