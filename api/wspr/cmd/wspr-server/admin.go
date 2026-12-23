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

	in := prompter{in: bufio.NewReader(os.Stdin)}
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

	email, err := in.line("Email: ")
	if err != nil {
		return err
	}
	handle, err := in.line("Handle (your projects will be <handle>/<project>): ")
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
	in *bufio.Reader
}

func (p prompter) line(label string) (string, error) {
	fmt.Fprint(os.Stderr, label)
	text, err := p.in.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || text == "") {
		return "", fmt.Errorf("reading the answer: %w", err)
	}
	return strings.TrimRight(text, "\r\n"), nil
}

func (p prompter) password(label string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return p.line(label)
	}
	fmt.Fprint(os.Stderr, label)
	text, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	return string(text), err
}

func (p prompter) newPassword() (string, error) {
	password, err := p.password("Password: ")
	if err != nil {
		return "", err
	}
	again, err := p.password("Password again: ")
	if err != nil {
		return "", err
	}
	if password != again {
		return "", errPasswordsDiffer
	}
	return password, nil
}
