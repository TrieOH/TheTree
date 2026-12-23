package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"trieoh.com/wspr/internal/models"
)

// hostedURL is the WSPR we run, used unless something says otherwise.
const hostedURL = "https://api.wspr.trieoh.com"

// hostedName is the profile the first login there makes.
const hostedName = "default"

var errNoProjects = errors.New("you have no projects yet; create one with wspr create project")

func (f target) String() string { return strings.TrimSpace(f.project + " " + f.environment) }

// projectPath is the API path of the project the command is about. With none
// given it's the only one there is, or the one the user picks.
func (a *app) projectPath(ctx context.Context) (string, error) {
	if a.target.project == "" {
		names, err := a.projectNames(ctx)
		if err != nil {
			return "", err
		}
		a.target.project, err = a.pick("project", names, "")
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

// projectNames lists the user's projects as owner/project. None is an error:
// every caller needs one.
func (a *app) projectNames(ctx context.Context) ([]string, error) {
	var projects items[models.Project]
	err := a.api(ctx, http.MethodGet, "/projects", nil, &projects)
	if err != nil {
		return nil, err
	}
	if len(projects.Items) == 0 {
		return nil, errNoProjects
	}
	names := make([]string, len(projects.Items))
	for i, p := range projects.Items {
		names[i] = p.Owner + "/" + p.Slug
	}
	return names, nil
}

// matchProjects is every project name can mean: those called that, and those
// of an owner called that. called is the first of the former. None is an error.
func (a *app) matchProjects(ctx context.Context, name string) (found []string, called string, err error) {
	all, err := a.projectNames(ctx)
	if err != nil {
		return nil, "", err
	}
	for _, full := range all {
		owner, slug, _ := strings.Cut(full, "/")
		if slug == name && called == "" {
			called = full
		}
		if slug == name || owner == name {
			found = append(found, full)
		}
	}
	if len(found) == 0 {
		return nil, "", fmt.Errorf("you have no project called %q. There are:\n  %s", name, strings.Join(all, "\n  "))
	}
	return found, called, nil
}

// findProject is the one project the user means by name. It asks when that can
// be several.
func (a *app) findProject(ctx context.Context, name string) (string, error) {
	found, called, err := a.matchProjects(ctx, name)
	if err != nil {
		return "", err
	}
	if len(found) > 1 && !a.canChoose() {
		return "", fmt.Errorf("%q can be several projects. Write one in full: %s", name, strings.Join(found, ", "))
	}
	return a.pick("project", found, called)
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
		a.target.environment, err = a.pick("environment", environments, "")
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
		return nil, fmt.Errorf("%s has no environments yet; create one with wspr create env prod --project %s", a.target.project, a.target.project)
	}
	names := make([]string, len(found.Items))
	for i, e := range found.Items {
		names[i] = e.Slug
	}
	return names, nil
}

// pick returns the only name there is, or asks on a terminal. A script gets an
// error instead of a guess. The arrow starts on first, or else on the one in
// use.
func (a *app) pick(kind string, names []string, first string) (string, error) {
	if len(names) == 1 {
		return names[0], nil
	}
	if !a.canChoose() {
		flag := "--" + kind
		if kind == "environment" {
			flag = "--env"
		}
		return "", fmt.Errorf("which %s? Pass %s, or run wspr use. There are: %s", kind, flag, strings.Join(names, ", "))
	}
	m := menu{question: "Which " + kind + "?", names: names}
	saved, err := target{profile: a.target.profile}.resolve()
	if err != nil {
		return "", err
	}
	if kind == "project" {
		m.inUse = saved.project
	} else {
		m.question = "Which environment of " + a.err.accent(a.target.project) + "?"
		if saved.project == a.target.project {
			m.inUse = saved.environment
		}
	}
	m.at = max(0, slices.Index(names, firstOf(first, m.inUse)))
	return a.choose(m)
}

// use saves what commands are about when nothing else says so.
func (a *app) use(ctx context.Context, args []string) error {
	if len(args) > 2 {
		return worksLikeThis("use")
	}
	args = append(args, "", "")
	err := a.aim(ctx, firstOf(args[0], a.asked.project), firstOf(args[1], a.asked.environment))
	if err != nil {
		return err
	}
	return a.saveInUse()
}

// aim makes the target what the user named, asking for what's missing or can
// be several.
func (a *app) aim(ctx context.Context, project, environment string) error {
	a.target.project, a.target.environment = project, ""
	if project != "" && !strings.Contains(project, "/") {
		var err error
		a.target.project, err = a.findProject(ctx, project)
		if err != nil {
			return err
		}
	}
	path, err := a.projectPath(ctx)
	if err != nil {
		return err
	}
	environments, err := a.environments(ctx, path) // also checks the project is there
	if err != nil {
		return err
	}
	if environment == "" {
		a.target.environment, err = a.pick("environment", environments, "")
		return err
	}
	if !slices.Contains(environments, environment) {
		return fmt.Errorf("%s has no environment %q. There are: %s", a.target.project, environment, strings.Join(environments, ", "))
	}
	a.target.environment = environment
	return nil
}

// saveInUse makes the target what commands are about from now on.
func (a *app) saveInUse() error {
	c, err := loadConfig()
	if err != nil {
		return err
	}
	before, after := c.Profiles[a.target.profile], settings{URL: a.target.url, Project: a.target.project, Environment: a.target.environment}
	err = c.with(a.target.profile, after).save()
	if err != nil {
		return err
	}
	word := "now"
	if before == after {
		word = "already"
	}
	a.say("%s", a.err.bright(fmt.Sprintf("● %s is %s the project in use, on %s", a.target.project, word, a.target.environment)))
	now, err := target{}.resolve() // what a plain command would be about
	if err == nil && now.profile != a.target.profile {
		a.say("  That's in the profile %s. The one in use is %s.", a.err.bold(a.target.profile), a.err.bold(firstOf(now.profile, now.url)))
	}
	return err
}

// status shows the profile, its login, and the project and environment in use.
func (a *app) status(ctx context.Context, _ []string) error {
	s, err := a.session()
	if err != nil {
		return err
	}
	var projects items[models.Project]
	err = a.api(ctx, http.MethodGet, "/projects", nil, &projects)
	if err != nil {
		return err
	}
	a.print(a.style.green("●") + " Profile " + a.style.bold(a.target.profile) + "  " + a.style.dim(a.target.url))
	a.print(a.style.green("✓") + " Logged in as " + a.style.bold(s.Handle))
	if len(projects.Items) == 0 {
		a.say("  No projects yet. Create one with %s", a.err.rose("wspr create project"))
		return a.printErr
	}
	now := a.current(ctx, projects.Items)
	if now.project == "" || now.environment == "" {
		a.say("  No project in use. Choose one with %s", a.err.rose("wspr use"))
		return a.printErr
	}
	a.target.project, a.target.environment = now.project, now.environment
	path, err := a.environmentPath(ctx)
	if err != nil {
		return err
	}
	secrets, err := a.load(ctx, path)
	if err != nil {
		return err
	}
	a.print(a.style.green("●") + " Using " + a.style.accent(a.target.project) + " " + a.style.bold(a.target.environment) +
		"  " + a.style.dim(count(len(secrets), "secret")))
	return a.printErr
}

// current is what a command run here without --project and --env would be
// about, without asking. Its environment is empty when it would have to ask.
// projects are all of the user's, or nil to load them if they're needed.
func (a *app) current(ctx context.Context, projects []models.Project) target {
	t, err := target{profile: a.target.profile}.resolve()
	if err != nil {
		return target{}
	}
	quiet := app{target: t, in: a.in, out: a.out}
	if t.project == "" && projects == nil {
		var all items[models.Project]
		err = quiet.api(ctx, http.MethodGet, "/projects", nil, &all)
		if err != nil {
			return t
		}
		projects = all.Items
	}
	if t.project == "" && len(projects) == 1 {
		t.project = projects[0].Owner + "/" + projects[0].Slug
	}
	if t.project == "" {
		return t
	}
	quiet.target.project = t.project
	path, err := quiet.projectPath(ctx)
	if err != nil {
		return t
	}
	t.project = quiet.target.project
	if t.environment != "" {
		return t
	}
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
