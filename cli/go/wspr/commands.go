package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"trieoh.com/wspr/internal/client"
	"trieoh.com/wspr/internal/dotenv"
	"trieoh.com/wspr/internal/models"

	"golang.org/x/term"
)

// app is one run of a command: its flags, and where it reads and writes.
type app struct {
	target             target
	asked              target // only what the flags said
	admin, values, raw bool
	all                bool // revoked keys too
	detailed           bool
	in                 *os.File
	out                io.Writer
	style, err         style // of out and of stderr
	printErr           error // what print ran into
	log                *logger
}

type command struct {
	args int  // how many it takes
	more bool // or more than that
	do   func(a *app, ctx context.Context, args []string) error
	// loggedOut means it also works without a login.
	loggedOut bool
}

var commands = map[string]command{
	"status":  {do: (*app).status},
	"login":   {do: (*app).login, loggedOut: true},
	"logout":  {do: (*app).logout, loggedOut: true},
	"version": {do: (*app).showVersion, loggedOut: true},
	"docs":    {more: true, do: (*app).docs, loggedOut: true},
	"profile": {more: true, do: (*app).profile, loggedOut: true},
	"use":     {more: true, do: (*app).use},
	"create":  {more: true, do: (*app).create},
	"keys":    {more: true, do: (*app).keys},
	"list":    {more: true, do: (*app).list},
	"get":     {args: 1, do: (*app).get},
	"set":     {args: 1, more: true, do: (*app).set},
	"unset":   {args: 1, more: true, do: (*app).unset},
	"import":  {args: 1, do: (*app).importFile},
}

type items[T any] struct {
	Items []T `json:"items"`
}

func escape(segment string) string { return url.PathEscape(segment) }

// api calls WSPR with the saved session.
func (a *app) api(ctx context.Context, method, path string, body, out any) error {
	s, err := a.session()
	if err != nil {
		return err
	}
	a.log.hide(s.Token)
	err = client.Client{URL: a.target.url, Token: s.Token}.Call(ctx, method, path, body, out)
	p, answered := errors.AsType[*client.ProblemError](err)
	if answered && p.Status == http.StatusUnauthorized {
		return errLoggedOut
	}
	return err
}

func (a *app) session() (session, error) {
	if a.target.profile == "" {
		return session{}, &noProfileError{a.target.url}
	}
	all, err := loadSessions()
	if err != nil {
		return session{}, err
	}
	s, ok := all[a.target.profile]
	if !ok || s.URL != a.target.url || time.Now().After(s.ExpiresAt) {
		return session{}, errLoggedOut
	}
	return s, nil
}

// login logs in to the profile in use, or the one --profile says.
func (a *app) login(ctx context.Context, _ []string) error {
	if a.target.profile == "" {
		return &noProfileError{a.target.url}
	}
	s, err := a.signIn(ctx, bufio.NewReader(a.in), a.target.url)
	if err != nil {
		return err
	}
	err = saveSession(a.target.profile, s)
	if err != nil {
		return err
	}
	c, err := loadConfig()
	if err != nil {
		return err
	}
	if len(c.Profiles) > 0 {
		return nil
	}
	c = c.with(a.target.profile, settings{URL: a.target.url}) // the first login makes the first profile
	c.Profile = a.target.profile
	return c.save()
}

// signIn asks for an email and password until they work. It saves nothing.
func (a *app) signIn(ctx context.Context, in *bufio.Reader, address string) (session, error) {
	err := client.CheckSafe(address) // before anyone types a password
	if err != nil {
		return session{}, err
	}
	a.say("%s", a.err.dim("Logging in to "+address))
	api := client.Client{URL: address}
	var created models.Session
	for {
		email, err := a.ask(in, "Email: ", false)
		if err != nil {
			return session{}, err
		}
		password, err := a.ask(in, "Password: ", true)
		if err != nil {
			return session{}, err
		}
		err = api.Call(ctx, http.MethodPost, "/admin/login", models.LoginInput{Email: email, Password: password}, &created)
		if err == nil {
			break
		}
		p, answered := errors.AsType[*client.ProblemError](err)
		if !answered || p.Status != http.StatusUnauthorized || !a.canChoose() {
			return session{}, err
		}
		a.say("%s", fail(a.err, err))
	}
	var me models.Me
	api.Token = created.Token
	err = api.Call(ctx, http.MethodGet, "/me", nil, &me)
	if err != nil {
		return session{}, err
	}
	a.done("Logged in as %s.", a.err.bold(me.Handle))
	return session{URL: address, Token: created.Token, Handle: me.Handle, ExpiresAt: created.ExpiresAt}, nil
}

func (a *app) logout(ctx context.Context, _ []string) error {
	all, err := loadSessions()
	if err != nil {
		return err
	}
	from := ""
	if a.target.several {
		from = " of " + a.err.bold(a.target.profile)
	}
	s, ok := all[a.target.profile]
	if !ok {
		a.say("You're already logged out%s.", from)
		return nil
	}
	err = client.Client{URL: s.URL, Token: s.Token}.Call(ctx, http.MethodPost, "/admin/logout", nil, nil)
	p, answered := errors.AsType[*client.ProblemError](err)
	if err != nil && (!answered || p.Status != http.StatusUnauthorized) {
		return err // still valid over there, so keep it to try again
	}
	delete(all, a.target.profile)
	err = all.save()
	if err != nil {
		return err
	}
	a.done("Logged out%s.", from)
	return nil
}

func (a *app) get(ctx context.Context, args []string) error {
	secrets, err := a.secrets(ctx)
	if err != nil {
		return err
	}
	value, ok := secrets[args[0]]
	if !ok {
		return fmt.Errorf("%s has no %s; see wspr list", a.target, args[0])
	}
	a.print(value)
	return a.printErr
}

// secrets are the environment's, by name.
func (a *app) secrets(ctx context.Context) (map[string]string, error) {
	path, err := a.environmentPath(ctx)
	if err != nil {
		return nil, err
	}
	var found items[models.Secret]
	err = a.api(ctx, http.MethodGet, path+"/secrets?values=true", nil, &found)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, s := range found.Items {
		if s.Value != nil {
			values[s.Name] = *s.Value
			a.log.hide(*s.Value)
		}
	}
	return values, nil
}

func (a *app) set(ctx context.Context, args []string) error {
	_, err := a.environmentPath(ctx) // before asking for a value, so the question says where it goes
	if err != nil {
		return err
	}
	values := map[string]string{}
	unasked := "" // the one with no value yet
	for _, arg := range args {
		name, value, given := strings.Cut(arg, "=")
		_, twice := values[name]
		if twice {
			return fmt.Errorf("%s is there twice", name)
		}
		if !given {
			if len(args) > 1 {
				return fmt.Errorf("%s has no value: to be asked for it, set it on its own", name)
			}
			unasked = name
		}
		values[name] = value
	}
	err = a.confirmReplacing(ctx, values)
	if err != nil {
		return err
	}
	if unasked != "" {
		values[unasked], err = a.readValue(unasked)
		if err != nil {
			return err
		}
	}
	return a.change(ctx, models.ChangeSecretsInput{Set: values})
}

// confirmReplacing asks a person before any of values takes the place of
// another. Scripts aren't asked.
func (a *app) confirmReplacing(ctx context.Context, values map[string]string) error {
	if !a.canChoose() {
		return nil
	}
	saved, err := a.savedNames(ctx)
	if err != nil {
		return err
	}
	var there []string
	for _, name := range saved {
		_, replaced := values[name]
		if replaced {
			there = append(there, name)
		}
	}
	if len(there) == 0 {
		return nil
	}
	has, them := " already has a value in ", "it"
	if len(there) > 1 {
		has, them = " already have a value in ", "them"
	}
	return a.confirm(a.nameThem(there) + has + a.where() + ". Replace " + them + "?")
}

// savedNames are the environment's secrets, without their values.
func (a *app) savedNames(ctx context.Context) ([]string, error) {
	path, err := a.environmentPath(ctx)
	if err != nil {
		return nil, err
	}
	var saved items[models.Secret]
	err = a.api(ctx, http.MethodGet, path+"/secrets", nil, &saved)
	names := make([]string, len(saved.Items))
	for i, secret := range saved.Items {
		names[i] = secret.Name
	}
	return names, err
}

// confirm is errCancelled unless the answer is yes.
func (a *app) confirm(question string) error {
	answer, err := a.ask(bufio.NewReader(a.in), question+" "+a.err.dim("(y/N)")+" ", false)
	if err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	}
	a.say("Nothing changed.")
	return errCancelled
}

// nameThem writes the secrets' names, or how many they are when that's long.
func (a *app) nameThem(names []string) string {
	if len(names) > 3 {
		return count(len(names), "secret")
	}
	painted := make([]string, len(names))
	for i, name := range names {
		painted[i] = a.err.rose(name)
	}
	if len(painted) < 2 {
		return strings.Join(painted, "")
	}
	last := len(painted) - 1
	return strings.Join(painted[:last], ", ") + " and " + painted[last]
}

// unset asks a person first, since there's no undo.
func (a *app) unset(ctx context.Context, args []string) error {
	if a.canChoose() {
		saved, err := a.savedNames(ctx)
		if err != nil {
			return err
		}
		for _, name := range args {
			if !slices.Contains(saved, name) {
				return fmt.Errorf("%s has no %s; see wspr list", a.target, name)
			}
		}
		err = a.confirm("Remove " + a.nameThem(args) + " from " + a.where() + "?")
		if err != nil {
			return err
		}
	}
	return a.change(ctx, models.ChangeSecretsInput{Delete: args})
}

func (a *app) importFile(ctx context.Context, args []string) error {
	in := a.in
	if args[0] != "-" {
		f, err := os.Open(args[0]) //nolint:gosec // the user names the file to import
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		in = f
	}
	text, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	values, err := dotenv.Parse(string(text))
	if err != nil {
		return err
	}
	err = a.confirmReplacing(ctx, values)
	if err != nil {
		return err
	}
	return a.change(ctx, models.ChangeSecretsInput{Set: values})
}

func (a *app) change(ctx context.Context, body models.ChangeSecretsInput) error {
	a.log.hide(slices.Collect(maps.Values(body.Set))...)
	a.log.add("changing secrets: %d to save, %d to remove", len(body.Set), len(body.Delete))
	path, err := a.environmentPath(ctx)
	if err != nil {
		return err
	}
	var v models.EnvironmentVersion
	err = a.api(ctx, http.MethodPatch, path+"/secrets", body, &v)
	if err != nil {
		return err
	}
	if len(body.Set) > 0 {
		a.done("Saved %s in %s.", a.nameThem(slices.Sorted(maps.Keys(body.Set))), a.where())
	} else {
		a.done("Removed %s from %s.", a.nameThem(body.Delete), a.where())
	}
	return nil
}

// print writes a line of results. Commands return printErr at the end, so a
// full disk or a closed pipe isn't mistaken for success.
func (a *app) print(line string) {
	_, err := fmt.Fprintln(a.out, line)
	a.printErr = errors.Join(a.printErr, err)
}

// ask reads one line, without showing it when it's hidden.
func (a *app) ask(in *bufio.Reader, label string, hidden bool) (string, error) {
	label = a.err.accent("?") + " " + label
	fmt.Fprint(os.Stderr, label)
	fd := int(a.in.Fd())
	if hidden && term.IsTerminal(fd) {
		text, err := term.ReadPassword(fd)
		if err == nil && len(text) > 0 { // always as many, so it doesn't tell how long it is
			fmt.Fprint(os.Stderr, a.err.dim("••••••••"))
		}
		fmt.Fprintln(os.Stderr)
		a.log.hide(string(text))
		return string(text), err
	}
	text, err := in.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || text == "") {
		return "", fmt.Errorf("reading the answer: %w", err)
	}
	return strings.TrimRight(text, "\r\n"), nil
}

// readValue asks for a value on a terminal, or takes all of a pipe but its
// last line break.
func (a *app) readValue(name string) (string, error) {
	if term.IsTerminal(int(a.in.Fd())) {
		return a.ask(nil, "Value of "+a.err.rose(name)+" in "+a.where()+": ", true)
	}
	raw, err := io.ReadAll(a.in)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r"), nil
}
