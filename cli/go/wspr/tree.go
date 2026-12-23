package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"unicode/utf8"

	"trieoh.com/wspr/internal/dotenv"
	"trieoh.com/wspr/internal/models"

	"golang.org/x/sync/errgroup"
)

// branch is a project with everything in it.
type branch struct {
	owner, slug  string
	environments []leaf
}

type leaf struct {
	name    string
	secrets []models.Secret
}

// tree draws projects under their owner, and environments under their project.
type tree struct {
	current target // marked as in use
	secrets bool   // also draw each environment's
}

func (t tree) draw(w io.Writer, s style, branches []branch) error {
	var lines []string
	owner := ""
	for _, b := range branches {
		if b.owner != owner {
			if owner != "" {
				lines = append(lines, "")
			}
			owner = b.owner
			lines = append(lines, s.accent(owner))
		}
		lines = append(lines, "  "+s.bold(b.slug))
		if len(b.environments) == 0 {
			lines = append(lines, "    "+s.dim("no environments yet"))
		}
		width := 0
		for _, e := range b.environments {
			width = max(width, utf8.RuneCountInString(e.name))
		}
		for _, e := range b.environments {
			line := "    " + pad(e.name, width) + "  " + s.dim(count(len(e.secrets), "secret"))
			if t.current.project == b.owner+"/"+b.slug && t.current.environment == e.name {
				line += "  " + s.green("● in use")
			}
			lines = append(lines, line)
			if t.secrets {
				for _, secret := range e.secrets {
					lines = append(lines, "      "+secretLine(s, secret))
				}
			}
		}
	}
	_, err := fmt.Fprintln(w, strings.Join(lines, "\n"))
	return err
}

func secretLine(s style, secret models.Secret) string {
	line := s.rose(secret.Name)
	if secret.Value != nil {
		line += strings.TrimPrefix(dotenv.Format(secret.Name, *secret.Value), secret.Name)
	}
	return line
}

// atOnce is how many requests load a tree together.
const atOnce = 8

// branches loads everything in projects, in their order.
func (a *app) branches(ctx context.Context, projects []models.Project) ([]branch, error) {
	path := func(p models.Project) string {
		return "/projects/" + escape(p.Owner) + "/" + escape(p.Slug) + "/environments"
	}
	all := make([]branch, len(projects))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(atOnce)
	for i, p := range projects {
		g.Go(func() error {
			var found items[models.Environment]
			err := a.api(gctx, http.MethodGet, path(p), nil, &found)
			all[i] = branch{owner: p.Owner, slug: p.Slug, environments: make([]leaf, len(found.Items))}
			for k, e := range found.Items {
				all[i].environments[k].name = e.Slug
			}
			return err
		})
	}
	err := g.Wait()
	if err != nil {
		return nil, err
	}

	g, gctx = errgroup.WithContext(ctx)
	g.SetLimit(atOnce)
	for i, p := range projects {
		for k := range all[i].environments {
			e := &all[i].environments[k]
			g.Go(func() error {
				var err error
				e.secrets, err = a.load(gctx, path(p)+"/"+escape(e.name))
				return err
			})
		}
	}
	return all, g.Wait()
}

// load gets an environment's secrets, with their values if asked to.
func (a *app) load(ctx context.Context, environmentPath string) ([]models.Secret, error) {
	path := environmentPath + "/secrets"
	if a.values {
		path += "?values=true"
	}
	var secrets items[models.Secret]
	err := a.api(ctx, http.MethodGet, path, nil, &secrets)
	return secrets.Items, err
}

// list shows everything, one project, or one environment, depending on how
// much it's told.
func (a *app) list(ctx context.Context, args []string) error {
	if len(args) > 2 {
		return worksLikeThis("list")
	}
	args = append(args, "", "")
	project, environment := firstOf(args[0], a.asked.project), firstOf(args[1], a.asked.environment)
	if (environment != "" || a.values) && project != "" && !strings.Contains(project, "/") { // about one project only
		var err error
		project, err = a.findProject(ctx, project)
		if err != nil {
			return err
		}
	}
	if environment != "" || (a.values && project == "") {
		a.target.project = firstOf(project, a.target.project)
		if project != "" || environment != "" {
			a.target.environment = environment
		}
		return a.listOne(ctx)
	}

	projects, err := a.listed(ctx, project)
	if errors.Is(err, errNoProjects) {
		a.say("%v", err)
		return nil
	}
	if err != nil {
		return err
	}
	var all []models.Project // only when it's everything
	if project == "" {
		all = projects
	}
	branches, err := a.branches(ctx, projects)
	if err != nil {
		return err
	}
	current := a.current(ctx, all)
	if len(branches) == 1 && len(branches[0].environments) == 1 {
		return a.showOne(branches[0], current)
	}
	return tree{current: current, secrets: project != "" && len(branches) == 1}.draw(a.out, a.style, branches)
}

// listed is the projects to list: all of them, or what project can mean.
func (a *app) listed(ctx context.Context, project string) ([]models.Project, error) {
	var names []string
	var err error
	switch {
	case project == "":
		names, err = a.projectNames(ctx)
	case strings.Contains(project, "/"):
		here := *a
		here.target.project = project
		_, err = here.projectPath(ctx) // checks how it's written
		names = []string{project}
	default:
		names, _, err = a.matchProjects(ctx, project)
	}
	projects := make([]models.Project, len(names))
	for i, name := range names {
		projects[i].Owner, projects[i].Slug, _ = strings.Cut(name, "/")
	}
	return projects, err
}

func (a *app) listOne(ctx context.Context) error {
	path, err := a.environmentPath(ctx)
	if err != nil {
		return err
	}
	secrets, err := a.load(ctx, path)
	if err != nil {
		return err
	}
	owner, slug, _ := strings.Cut(a.target.project, "/")
	b := branch{owner: owner, slug: slug, environments: []leaf{{name: a.target.environment, secrets: secrets}}}
	return a.showOne(b, a.current(ctx, nil))
}

// showOne draws a branch with one environment. Only the secrets go to stdout,
// so a script gets just those.
func (a *app) showOne(b branch, current target) error {
	err := tree{current: current}.draw(os.Stderr, a.err, []branch{b})
	if err != nil {
		return err
	}
	if len(b.environments[0].secrets) == 0 {
		flags := a.flagsFor(b.owner+"/"+b.slug, b.environments[0].name, current)
		a.say("\nAdd a secret with %s", a.err.rose("wspr set <name>"+flags))
		a.say("Import your secrets with %s", a.err.rose("wspr import <file>"+flags))
	}
	for _, secret := range b.environments[0].secrets {
		line := secretLine(a.style, secret)
		if a.style.on {
			line = "      " + line
		}
		a.print(line)
	}
	return a.printErr
}

// flagsFor is what a suggested command needs to be about that environment:
// nothing when it's the current one.
func (a *app) flagsFor(project, environment string, current target) string {
	flags := ""
	if current.project != project || current.environment != environment {
		flags = " --project " + project + " --env " + environment
	}
	if a.asked.profile != "" {
		flags += " --profile " + a.asked.profile
	}
	return flags
}
