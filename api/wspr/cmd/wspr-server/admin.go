package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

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
	ops := admin.New(admin.Deps{Admin: admin.NewRepo(sqlc.New(pool)), Tx: database.NewPGXTxRunner(pool)})

	in := prompter{
		in:          bufio.NewReader(os.Stdin),
		out:         os.Stderr,
		interactive: term.IsTerminal(int(os.Stdin.Fd())),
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
		fmt.Fprintln(os.Stderr, "Password changed. Every session was ended.")
		return nil
	}

	email, err := in.askUntil("Email: ", admin.CheckEmail)
	if err != nil {
		return err
	}
	handle, err := in.askUntil("Handle (your projects will be <handle>/<project>): ", names.CheckHandle)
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
	fmt.Fprintf(os.Stderr, "Created the admin %s (%s).\n", created.Handle, created.Email)
	return nil
}

// prompter asks on a terminal. With piped input it reads one answer per
// line, in the order they're asked.
type prompter struct {
	in          *bufio.Reader
	out         io.Writer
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
	fd := int(os.Stdin.Fd())
	if !p.interactive || !term.IsTerminal(fd) {
		return p.line(label)
	}
	_, _ = fmt.Fprint(p.writer(), label)
	text, err := term.ReadPassword(fd)
	_, _ = fmt.Fprintln(p.writer())
	return string(text), err
}

func (p prompter) newPassword() (string, error) {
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
