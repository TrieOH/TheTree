package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"wspr/internal/client"
	"wspr/internal/dotenv"
	"wspr/models"

	"github.com/BurntSushi/toml"
	"golang.org/x/term"
)

// app is one run of a command: its flags, and where it reads and writes.
type app struct {
	target             target
	admin, values, raw bool
	in                 *os.File
	out                io.Writer
	style, err         style // of out and of stderr
	printErr           error // what print ran into
}

type command struct {
	args int  // how many it takes
	more bool // or more than that
	do   func(a *app, ctx context.Context, args []string) error
	// loggedOut means it also works without a login.
	loggedOut bool
}

var commands = map[string]command{
	"status":          {do: (*app).status},
	"login":           {do: (*app).login, loggedOut: true},
	"logout":          {do: (*app).logout, loggedOut: true},
	"use":             {more: true, do: (*app).use},
	"init":            {do: (*app).init},
	"projects list":   {do: (*app).listProjects},
	"projects create": {args: 1, do: (*app).createProject},
	"envs list":       {do: (*app).listEnvironments},
	"envs create":     {args: 1, do: (*app).createEnvironment},
	"list":            {do: (*app).listSecrets},
	"get":             {args: 1, do: (*app).get},
	"set":             {args: 1, more: true, do: (*app).set},
	"unset":           {args: 1, more: true, do: (*app).unset},
	"import":          {args: 1, do: (*app).importFile},
	"keys list":       {do: (*app).listKeys},
	"keys create":     {args: 1, do: (*app).createKey},
	"keys revoke":     {args: 1, do: (*app).revokeKey},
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
	err = client.Client{URL: a.target.url, Token: s.Token}.Call(ctx, method, path, body, out)
	p, answered := errors.AsType[*client.ProblemError](err)
	if answered && p.Status == http.StatusUnauthorized {
		return errLoggedOut
	}
	return err
}

func (a *app) session() (session, error) {
	all, err := loadSessions()
	if err != nil {
		return session{}, err
	}
	s, ok := all[a.target.url]
	if !ok || time.Now().After(s.ExpiresAt) {
		return session{}, errLoggedOut
	}
	return s, nil
}

func (a *app) login(ctx context.Context, _ []string) error {
	in := bufio.NewReader(a.in)
	err := client.CheckSafe(a.target.url) // before anyone types a password
	if err != nil {
		return err
	}
	a.say("%s", a.err.dim("Logging in to "+a.target.url))
	email, err := a.ask(in, "Email: ", false)
	if err != nil {
		return err
	}
	password, err := a.ask(in, "Password: ", true)
	if err != nil {
		return err
	}
	var created models.Session
	api := client.Client{URL: a.target.url}
	err = api.Call(ctx, http.MethodPost, "/admin/login", models.LoginInput{Email: email, Password: password}, &created)
	if err != nil {
		return err
	}
	var me models.Me
	api.Token = created.Token
	err = api.Call(ctx, http.MethodGet, "/me", nil, &me)
	if err != nil {
		return err
	}
	all, err := loadSessions()
	if err != nil {
		return err
	}
	all[a.target.url] = session{Token: created.Token, Handle: me.Handle, ExpiresAt: created.ExpiresAt}
	err = all.save()
	if err != nil {
		return err
	}
	mine, err := loadDefaults()
	if err != nil {
		return err
	}
	if mine.URL != a.target.url {
		err = settings{URL: a.target.url}.saveDefaults()
		if err != nil {
			return err
		}
	}
	a.done("Logged in as %s.", a.err.bold(me.Handle))
	return nil
}

func (a *app) logout(ctx context.Context, _ []string) error {
	all, err := loadSessions()
	if err != nil {
		return err
	}
	s, ok := all[a.target.url]
	if !ok {
		a.say("You're already logged out.")
		return nil
	}
	err = client.Client{URL: a.target.url, Token: s.Token}.Call(ctx, http.MethodPost, "/admin/logout", nil, nil)
	p, answered := errors.AsType[*client.ProblemError](err)
	if err != nil && (!answered || p.Status != http.StatusUnauthorized) {
		return err // still valid over there, so keep it to try again
	}
	delete(all, a.target.url)
	err = all.save()
	if err != nil {
		return err
	}
	a.done("Logged out.")
	return nil
}

func (a *app) init(ctx context.Context, _ []string) error {
	_, err := os.Stat(settingsFile)
	if err == nil {
		return errors.New(settingsFile + " is already here; edit it instead")
	}
	_, err = a.environmentPath(ctx)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(settingsFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644) //nolint:gosec // it holds no secrets and is meant to be committed
	if errors.Is(err, fs.ErrExist) {
		return errors.New(settingsFile + " is already here; edit it instead")
	}
	if err != nil {
		return err
	}
	err = toml.NewEncoder(f).Encode(settings{URL: a.target.url, Project: a.target.project, Environment: a.target.environment})
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	a.done("This folder now uses %s.", a.where())
	a.say("%s", a.err.dim("  Saved in "+settingsFile+", which has no secrets, so you can commit it."))
	return nil
}

func (a *app) listProjects(ctx context.Context, _ []string) error {
	var projects items[models.Project]
	err := a.api(ctx, http.MethodGet, "/projects", nil, &projects)
	if err != nil {
		return err
	}
	for _, p := range projects.Items {
		a.print(p.Owner + "/" + p.Slug)
	}
	if len(projects.Items) == 0 {
		a.say("%v", errNoProjects)
	}
	return a.printErr
}

func (a *app) createProject(ctx context.Context, args []string) error {
	s, err := a.session()
	if err != nil {
		return err
	}
	owner, slug, named := strings.Cut(args[0], "/")
	if !named {
		owner, slug = s.Handle, args[0]
	}
	if owner != s.Handle {
		return fmt.Errorf("you can only create projects under your own handle: %s/%s", s.Handle, slug)
	}
	var p models.Project
	err = a.api(ctx, http.MethodPost, "/projects", models.CreateProjectInput{Slug: slug}, &p)
	if err != nil {
		return err
	}
	a.done("Created %s.", a.err.accent(p.Owner+"/"+p.Slug))
	a.say("  Next: %s", a.err.rose("wspr envs create prod --project "+p.Slug))
	return nil
}

func (a *app) listEnvironments(ctx context.Context, _ []string) error {
	path, err := a.projectPath(ctx)
	if err != nil {
		return err
	}
	var environments items[models.Environment]
	err = a.api(ctx, http.MethodGet, path+"/environments", nil, &environments)
	if err != nil {
		return err
	}
	for _, e := range environments.Items {
		a.print(e.Slug)
	}
	if len(environments.Items) == 0 {
		a.say("%s has no environments yet; create one with wspr envs create prod", a.target.project)
	}
	return a.printErr
}

func (a *app) createEnvironment(ctx context.Context, args []string) error {
	path, err := a.projectPath(ctx)
	if err != nil {
		return err
	}
	var e models.Environment
	err = a.api(ctx, http.MethodPost, path+"/environments", models.CreateEnvironmentInput{Slug: args[0]}, &e)
	if err != nil {
		return err
	}
	a.done("Created %s in %s.", a.err.bold(e.Slug), a.err.accent(a.target.project))
	return nil
}

func (a *app) listSecrets(ctx context.Context, _ []string) error {
	path, err := a.environmentPath(ctx)
	if err != nil {
		return err
	}
	path += "/secrets"
	if a.values {
		path += "?values=true"
	}
	var secrets items[models.Secret]
	err = a.api(ctx, http.MethodGet, path, nil, &secrets)
	if err != nil {
		return err
	}
	a.heading(count(len(secrets.Items), "secret"))
	for _, s := range secrets.Items {
		line := a.style.rose(s.Name)
		if s.Value != nil {
			line += strings.TrimPrefix(dotenv.Format(s.Name, *s.Value), s.Name)
		}
		if a.style.on {
			line = "  " + line
		}
		a.print(line)
	}
	return a.printErr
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
			value, err = a.readValue(name)
			if err != nil {
				return err
			}
		}
		values[name] = value
	}
	return a.change(ctx, models.ChangeSecretsInput{Set: values})
}

func (a *app) unset(ctx context.Context, args []string) error {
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
	return a.change(ctx, models.ChangeSecretsInput{Set: values})
}

func (a *app) change(ctx context.Context, body models.ChangeSecretsInput) error {
	path, err := a.environmentPath(ctx)
	if err != nil {
		return err
	}
	var v models.EnvironmentVersion
	err = a.api(ctx, http.MethodPatch, path+"/secrets", body, &v)
	if err != nil {
		return err
	}
	what := "Saved " + count(len(body.Set), "secret")
	if len(body.Set) == 0 {
		what = "Removed " + count(len(body.Delete), "secret")
	}
	a.done("%s in %s.", what, a.where())
	a.say("%s", a.err.dim("  Services get the change when they restart."))
	return nil
}

func (a *app) keys(ctx context.Context) ([]models.ServiceKey, string, error) {
	path, err := a.environmentPath(ctx)
	if err != nil {
		return nil, "", err
	}
	var keys items[models.ServiceKey]
	err = a.api(ctx, http.MethodGet, path+"/keys", nil, &keys)
	return keys.Items, path + "/keys", err
}

func (a *app) listKeys(ctx context.Context, _ []string) error {
	keys, _, err := a.keys(ctx)
	if err != nil {
		return err
	}
	a.heading(count(len(keys), "service key"))
	width := 0
	for _, k := range keys {
		width = max(width, utf8.RuneCountInString(k.Name))
	}
	for _, k := range keys {
		state := a.style.green("active")
		if k.RevokedAt != nil {
			state = a.style.dim("revoked " + k.RevokedAt.Local().Format(time.DateOnly))
		}
		line := a.style.rose(pad(k.Name, width)) + "  " + state + "  " + a.style.dim("created "+k.CreatedAt.Local().Format(time.DateOnly)+"  "+k.ID.String())
		if a.style.on {
			line = "  " + line
		}
		a.print(line)
	}
	return a.printErr
}

func (a *app) createKey(ctx context.Context, args []string) error {
	path, err := a.environmentPath(ctx)
	if err != nil {
		return err
	}
	var key models.CreatedServiceKey
	err = a.api(ctx, http.MethodPost, path+"/keys", models.CreateServiceKeyInput{Name: args[0]}, &key)
	if err != nil {
		return err
	}
	if !a.raw {
		a.done("Created %s for %s.", a.err.bold(key.Name), a.where())
		a.say("  Give it to the service as WSPR_KEY. %s\n", a.err.bold("It won't be shown again:"))
	}
	a.print(key.Key)
	return a.printErr
}

func (a *app) revokeKey(ctx context.Context, args []string) error {
	keys, path, err := a.keys(ctx)
	if err != nil {
		return err
	}
	var found []models.ServiceKey
	for _, k := range keys {
		if k.RevokedAt == nil && (k.ID.String() == args[0] || k.Name == args[0]) {
			found = append(found, k)
		}
	}
	switch len(found) {
	case 0:
		return fmt.Errorf("no active key is called %q; see wspr keys list", args[0])
	case 1:
	default:
		return fmt.Errorf("%d active keys are called %q; revoke one by its ID, from wspr keys list", len(found), args[0])
	}
	err = a.api(ctx, http.MethodDelete, path+"/"+found[0].ID.String(), nil, nil)
	if err != nil {
		return err
	}
	a.done("Revoked %s.", a.err.bold(found[0].Name))
	a.say("%s", a.err.dim("  Services already running keep their secrets until they restart."))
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
