package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"wspr/models"

	"golang.org/x/term"
)

// hostedURL is the WSPR we run, offered at the first login.
const hostedURL = "https://api.wspr.trieoh.com"

var errNoProjects = errors.New("you have no projects yet; create one with wspr projects create <name>")

func (f target) String() string { return strings.TrimSpace(f.project + " " + f.environment) }

// projectPath is the API path of the project the command is about. With none
// given it's the only one there is, or the one the user picks.
func (a *app) projectPath(ctx context.Context) (string, error) {
	if a.target.project == "" {
		var projects items[models.Project]
		err := a.api(ctx, http.MethodGet, "/projects", nil, &projects)
		if err != nil {
			return "", err
		}
		if len(projects.Items) == 0 {
			return "", errNoProjects
		}
		names := make([]string, len(projects.Items))
		for i, p := range projects.Items {
			names[i] = p.Owner + "/" + p.Slug
		}
		a.target.project, err = a.pick("project", names)
		if err != nil {
			return "", err
		}
	}
	if !strings.Contains(a.target.project, "/") { // one of the user's own
		s, err := a.session()
		if err != nil {
			return "", err
		}
		a.target.project = s.Handle + "/" + a.target.project
	}
	owner, slug, _ := strings.Cut(a.target.project, "/")
	if owner == "" || slug == "" || strings.Contains(slug, "/") {
		return "", fmt.Errorf("%q isn't a project: write it as owner/project", a.target.project)
	}
	return "/projects/" + escape(owner) + "/" + escape(slug), nil
}

// environmentPath is projectPath for the environment.
func (a *app) environmentPath(ctx context.Context) (string, error) {
	path, err := a.projectPath(ctx)
	if err != nil {
		return "", err
	}
	if a.target.environment == "" {
		environments, err := a.environments(ctx, path)
		if err != nil {
			return "", err
		}
		a.target.environment, err = a.pick("environment", environments)
		if err != nil {
			return "", err
		}
	}
	if strings.Contains(a.target.environment, "/") {
		return "", fmt.Errorf("%q isn't an environment", a.target.environment)
	}
	return path + "/environments/" + escape(a.target.environment), nil
}

// environments lists the names of a project's. None is an error: every caller
// needs one.
func (a *app) environments(ctx context.Context, projectPath string) ([]string, error) {
	var found items[models.Environment]
	err := a.api(ctx, http.MethodGet, projectPath+"/environments", nil, &found)
	if err != nil {
		return nil, err
	}
	if len(found.Items) == 0 {
		return nil, fmt.Errorf("%s has no environments yet; create one with wspr envs create prod --project %s", a.target.project, a.target.project)
	}
	names := make([]string, len(found.Items))
	for i, e := range found.Items {
		names[i] = e.Slug
	}
	return names, nil
}

// pick returns the only name there is, or asks on a terminal. A script gets an
// error instead of a guess.
func (a *app) pick(kind string, names []string) (string, error) {
	if len(names) == 1 {
		return names[0], nil
	}
	if !term.IsTerminal(int(a.in.Fd())) {
		flag := "--" + kind
		if kind == "environment" {
			flag = "--env"
		}
		return "", fmt.Errorf("which %s? Pass %s, or run wspr use. There are: %s", kind, flag, strings.Join(names, ", "))
	}
	for i, name := range names {
		a.say("  %d  %s", i+1, name)
	}
	in := bufio.NewReader(a.in)
	for {
		answer, err := a.ask(in, "Which "+kind+"? ", false)
		if err != nil {
			return "", err
		}
		answer = strings.TrimSpace(answer)
		if slices.Contains(names, answer) {
			return answer, nil
		}
		n, err := strconv.Atoi(answer)
		if err == nil && n >= 1 && n <= len(names) {
			return names[n-1], nil
		}
		a.say("Type its number or its name.")
	}
}

// use saves what commands are about when nothing else says so.
func (a *app) use(ctx context.Context, args []string) error {
	if len(args) > 2 {
		return errors.New("usage: wspr use [project] [environment]")
	}
	a.target.project, a.target.environment = "", ""
	if len(args) > 0 {
		a.target.project = args[0]
	}
	path, err := a.projectPath(ctx)
	if err != nil {
		return err
	}
	environments, err := a.environments(ctx, path) // also checks the project is there
	if err != nil {
		return err
	}
	if len(args) == 2 {
		if !slices.Contains(environments, args[1]) {
			return fmt.Errorf("%s has no environment %q. There are: %s", a.target.project, args[1], strings.Join(environments, ", "))
		}
		a.target.environment = args[1]
	} else {
		a.target.environment, err = a.pick("environment", environments)
		if err != nil {
			return err
		}
	}
	err = settings{URL: a.target.url, Project: a.target.project, Environment: a.target.environment}.saveDefaults()
	if err != nil {
		return err
	}
	a.say("Using %s.", a.target)
	now, err := target{}.resolve() // what a plain command would be about
	if err == nil && (now.url != a.target.url || now.String() != a.target.String()) {
		a.say("But not in this folder: WSPR_URL or a %s here says otherwise.", settingsFile)
	}
	return err
}

// status shows where the user is and everything they have.
func (a *app) status(ctx context.Context, _ []string) error {
	if a.target.url == "" {
		a.say("wspr keeps the secrets of your services. Start with:\n\n  wspr login\n\nwspr help lists every command.")
		return nil
	}
	s, err := a.session()
	if err != nil {
		return err
	}
	var projects items[models.Project]
	err = a.api(ctx, http.MethodGet, "/projects", nil, &projects)
	if err != nil {
		return err
	}
	a.print(fmt.Sprintf("%s, as %s until %s", a.target.url, s.Handle, day(s.ExpiresAt)))
	if len(projects.Items) == 0 {
		a.print("")
		a.print("No projects yet. Create one with wspr projects create <name>.")
		return a.printErr
	}
	current := a.current(ctx, projects.Items)
	w := tabwriter.NewWriter(a.out, 0, 0, 3, ' ', 0)
	for _, p := range projects.Items {
		name := p.Owner + "/" + p.Slug
		_, _ = fmt.Fprintf(w, "\n%s\n", name) // Flush reports it
		var environments items[models.Environment]
		path := "/projects/" + escape(p.Owner) + "/" + escape(p.Slug) + "/environments"
		err = a.api(ctx, http.MethodGet, path, nil, &environments)
		if err != nil {
			return err
		}
		if len(environments.Items) == 0 {
			_, _ = fmt.Fprintln(w, "  no environments yet")
		}
		for _, e := range environments.Items {
			var secrets items[models.Secret]
			err = a.api(ctx, http.MethodGet, path+"/"+escape(e.Slug)+"/secrets", nil, &secrets)
			if err != nil {
				return err
			}
			mark := " "
			if current == (target{project: name, environment: e.Slug}) {
				mark = "*"
			}
			_, _ = fmt.Fprintf(w, "%s %s\t%s\tversion %d\n", mark, e.Slug, count(len(secrets.Items), "secret"), e.Version)
		}
	}
	err = errors.Join(a.printErr, w.Flush())
	if err != nil {
		return err
	}
	if current.environment == "" {
		a.say("\nPick one to work on with wspr use. wspr help lists every command.")
	} else {
		a.say("\n* is what commands are about. wspr use changes it, wspr list shows its secrets.")
	}
	return nil
}

// current is what a command run here would be about, without asking. Its
// environment is empty when it would have to ask.
func (a *app) current(ctx context.Context, projects []models.Project) target {
	t := target{project: a.target.project, environment: a.target.environment}
	if t.project == "" && len(projects) == 1 {
		t.project = projects[0].Owner + "/" + projects[0].Slug
	}
	if t.project == "" || t.environment != "" {
		return t
	}
	quiet := app{target: target{url: a.target.url, project: t.project}, in: a.in, out: a.out}
	path, err := quiet.projectPath(ctx)
	if err != nil {
		return t
	}
	t.project = quiet.target.project
	environments, err := quiet.environments(ctx, path)
	if err == nil && len(environments) == 1 {
		t.environment = environments[0]
	}
	return t
}

func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return strconv.Itoa(n) + " " + thing + "s"
}

func day(t time.Time) string { return t.Local().Format("Mon 2 Jan 15:04") }
