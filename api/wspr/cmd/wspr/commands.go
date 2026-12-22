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
	"text/tabwriter"
	"time"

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
	printErr           error // what print ran into
}

type command struct {
	usage string
	args  int  // how many it takes
	more  bool // or more than that
	do    func(a *app, ctx context.Context, args []string) error
	// anywhere means it also runs before any WSPR is known.
	anywhere bool
}

var commands = map[string]command{
	"status":          {usage: "status", do: (*app).status, anywhere: true},
	"login":           {usage: "login [--url <url>]", do: (*app).login, anywhere: true},
	"logout":          {usage: "logout", do: (*app).logout},
	"use":             {usage: "use [project] [environment]", more: true, do: (*app).use},
	"init":            {usage: "init [--project project] [--env environment]", do: (*app).init},
	"projects list":   {usage: "projects list", do: (*app).listProjects},
	"projects create": {usage: "projects create <project>", args: 1, do: (*app).createProject},
	"envs list":       {usage: "envs list", do: (*app).listEnvironments},
	"envs create":     {usage: "envs create <environment>", args: 1, do: (*app).createEnvironment},
	"list":            {usage: "list [--values]", do: (*app).listSecrets},
	"get":             {usage: "get NAME", args: 1, do: (*app).get},
	"set":             {usage: "set NAME | set NAME=value ...", args: 1, more: true, do: (*app).set},
	"unset":           {usage: "unset NAME ...", args: 1, more: true, do: (*app).unset},
	"import":          {usage: "import <file | ->", args: 1, do: (*app).importFile},
	"keys list":       {usage: "keys list", do: (*app).listKeys},
	"keys create":     {usage: "keys create <name> [--raw]", args: 1, do: (*app).createKey},
	"keys revoke":     {usage: "keys revoke <id | name>", args: 1, do: (*app).revokeKey},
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
		return errors.New("your session has ended; log in again with wspr login")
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
		return session{}, fmt.Errorf("you aren't logged in to %s; run wspr login", a.target.url)
	}
	return s, nil
}

func (a *app) login(ctx context.Context, _ []string) error {
	in := bufio.NewReader(a.in)
	if a.target.url == "" {
		url, err := a.ask(in, "WSPR address ["+hostedURL+"]: ", false)
		if err != nil {
			return err
		}
		a.target.url, err = client.NormalizeURL(firstOf(strings.TrimSpace(url), hostedURL))
		if err != nil {
			return err
		}
	}
	err := client.CheckSafe(a.target.url) // before anyone types a password
	if err != nil {
		return err
	}
	a.say("Logging in to %s", a.target.url)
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
	a.say("Logged in as %s, until %s. Run wspr to see what you have.", me.Handle, day(created.ExpiresAt))
	return nil
}

func (a *app) logout(ctx context.Context, _ []string) error {
	all, err := loadSessions()
	if err != nil {
		return err
	}
	s, ok := all[a.target.url]
	if !ok {
		a.say("You weren't logged in to %s.", a.target.url)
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
	a.say("Logged out of %s.", a.target.url)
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
	a.say("In this folder, wspr is now about %s. That's in %s, which has no secrets, so you can commit it.", a.target, settingsFile)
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
	a.say("Created %s/%s. Next: wspr envs create prod --project %s/%s", p.Owner, p.Slug, p.Owner, p.Slug)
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
	a.say("Created %s in %s.", e.Slug, a.target.project)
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
	a.say("%s: %s", a.target, count(len(secrets.Items), "secret"))
	for _, s := range secrets.Items {
		if s.Value == nil {
			a.print(s.Name)
		} else {
			a.print(dotenv.Format(s.Name, *s.Value))
		}
	}
	return a.printErr
}

func (a *app) get(ctx context.Context, args []string) error {
	path, err := a.environmentPath(ctx)
	if err != nil {
		return err
	}
	var secrets items[models.Secret]
	err = a.api(ctx, http.MethodGet, path+"/secrets?values=true", nil, &secrets)
	if err != nil {
		return err
	}
	for _, s := range secrets.Items {
		if s.Name == args[0] && s.Value != nil {
			a.print(*s.Value)
			return a.printErr
		}
	}
	return fmt.Errorf("%s has no %s; see wspr list", a.target, args[0])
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
	a.say("Changed %d in %s, now at version %d. Services get it when they restart.",
		len(body.Set)+len(body.Delete), a.target, v.Version)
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
	a.say("%s: %s", a.target, count(len(keys), "service key"))
	w := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
	for _, k := range keys {
		state := "active"
		if k.RevokedAt != nil {
			state = "revoked " + k.RevokedAt.Local().Format(time.DateOnly)
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\tcreated %s\t%s\n", k.ID, k.Name, k.CreatedAt.Local().Format(time.DateOnly), state) // Flush reports it
	}
	return w.Flush()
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
		a.say("Created %s for %s. Give it to the service as WSPR_KEY. It won't be shown again:",
			key.Name, a.target)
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
	a.say("Revoked %s. Services already running keep their secrets until they restart.", found[0].Name)
	return nil
}

// print writes a line of results. Commands return printErr at the end, so a
// full disk or a closed pipe isn't mistaken for success.
func (a *app) print(line string) {
	_, err := fmt.Fprintln(a.out, line)
	a.printErr = errors.Join(a.printErr, err)
}

// say is for people. It goes to stderr, so stdout has only results.
func (*app) say(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }

// ask reads one line, without showing it when it's hidden.
func (a *app) ask(in *bufio.Reader, label string, hidden bool) (string, error) {
	fmt.Fprint(os.Stderr, label)
	fd := int(a.in.Fd())
	if hidden && term.IsTerminal(fd) {
		text, err := term.ReadPassword(fd)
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
		return a.ask(nil, name+" in "+a.target.String()+": ", true)
	}
	raw, err := io.ReadAll(a.in)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r"), nil
}
