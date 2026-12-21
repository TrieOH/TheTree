package app

import (
	"net/http"
	"testing"
	"uuid"

	"wspr/errs"
	"wspr/internal/authz"
	"wspr/internal/features/projects"
	"wspr/internal/sqlc"
	"wspr/models"

	"github.com/stretchr/testify/require"
)

type list[T any] struct{ Items []T }

func TestEveryProtectedRouteNeedsACaller(t *testing.T) {
	a := newAPI(t)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/me"},
		{http.MethodPost, "/admin/logout"},
		{http.MethodGet, "/projects"},
		{http.MethodPost, "/projects"},
		{http.MethodGet, "/projects/sophia/informd/environments"},
		{http.MethodPost, "/projects/sophia/informd/environments"},
		{http.MethodGet, "/projects/sophia/informd/environments/prod/secrets"},
		{http.MethodPatch, "/projects/sophia/informd/environments/prod/secrets"},
		{http.MethodGet, "/projects/sophia/informd/environments/prod/keys"},
		{http.MethodPost, "/projects/sophia/informd/environments/prod/keys"},
		{http.MethodDelete, "/projects/sophia/informd/environments/prod/keys/" + uuid.New().String()},
	} {
		body := map[string]string{"slug": "informd", "name": "informd"}
		a.call("", route.method, route.path, body).problem(http.StatusUnauthorized, "unauthenticated")
		a.call("wspr_adm_made-up", route.method, route.path, body).problem(http.StatusUnauthorized, "invalid-token")
		a.call("a.jwt.token", route.method, route.path, body).problem(http.StatusUnauthorized, "invalid-token")
	}
}

func TestOwnerManagesTheirProjects(t *testing.T) {
	a := newAPI(t)
	token := a.login()

	var project models.Project
	a.call(token, http.MethodPost, "/projects", models.CreateProjectInput{Slug: "informd"}).into(http.StatusCreated, &project)
	require.Equal(t, "sophia", project.Owner)
	require.Equal(t, "informd", project.Slug)
	a.call(token, http.MethodPost, "/projects", models.CreateProjectInput{Slug: "informd"}).problem(http.StatusConflict, "project-exists")
	a.call(token, http.MethodPost, "/projects", models.CreateProjectInput{Slug: "In/formd"}).problem(http.StatusBadRequest, "validation")

	var projectList list[models.Project]
	a.call(token, http.MethodGet, "/projects", nil).into(http.StatusOK, &projectList)
	require.Equal(t, []models.Project{project}, projectList.Items)

	const envs = "/projects/sophia/informd/environments"
	var env models.Environment
	a.call(token, http.MethodPost, envs, models.CreateEnvironmentInput{Slug: "prod"}).into(http.StatusCreated, &env)
	require.Equal(t, int64(1), env.Version)
	require.Equal(t, models.RoleManage, env.Role)
	a.call(token, http.MethodPost, envs, models.CreateEnvironmentInput{Slug: "prod"}).problem(http.StatusConflict, "environment-exists")
	a.call(token, http.MethodPost, envs, models.CreateEnvironmentInput{Slug: "-"}).problem(http.StatusBadRequest, "validation")

	var envList list[models.Environment]
	a.call(token, http.MethodGet, envs, nil).into(http.StatusOK, &envList)
	require.Equal(t, []models.Environment{env}, envList.Items)
}

// The second owner is inserted straight into the database: nothing creates
// one yet. The super admin gets no way in either.
func TestAnotherOwnersProjectLooksLikeOneThatDoesNotExist(t *testing.T) {
	a := newAPI(t)
	token := a.login()
	repo := projects.NewRepo(sqlc.New(a.pool))
	az := authz.New(repo)
	ops := projects.New(projects.Deps{Projects: repo, Authz: az})

	var other uuid.UUID
	require.NoError(t, a.pool.QueryRow(t.Context(), "INSERT INTO owners (handle, kind) VALUES ('other', 'user') RETURNING id").Scan(&other))
	asOther := authz.WithCaller(t.Context(), authz.Caller{OwnerID: other, Handle: "other"})

	// Both have a project and an environment with the same slugs.
	_, err := ops.CreateProject(asOther, models.CreateProjectInput{Slug: "shop"})
	require.NoError(t, err)
	theirs, err := ops.CreateEnvironment(asOther, "other", "shop", models.CreateEnvironmentInput{Slug: "prod"})
	require.NoError(t, err)
	var mine models.Environment
	a.call(token, http.MethodPost, "/projects", models.CreateProjectInput{Slug: "shop"}).into(http.StatusCreated, new(models.Project))
	a.call(token, http.MethodPost, "/projects/sophia/shop/environments", models.CreateEnvironmentInput{Slug: "prod"}).into(http.StatusCreated, &mine)
	require.NotEqual(t, theirs.ID, mine.ID)

	// The super admin sees only their own.
	var projectList list[models.Project]
	a.call(token, http.MethodGet, "/projects", nil).into(http.StatusOK, &projectList)
	require.Len(t, projectList.Items, 1)
	require.Equal(t, "sophia", projectList.Items[0].Owner)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		taken := a.call(token, method, "/projects/other/shop/environments", models.CreateEnvironmentInput{Slug: "staging"})
		missing := a.call(token, method, "/projects/other/nope/environments", models.CreateEnvironmentInput{Slug: "staging"})
		taken.problem(http.StatusNotFound, "not-found")
		missing.problem(http.StatusNotFound, "not-found")
	}

	// And the other owner sees only theirs.
	theirProjects, err := ops.ListProjects(asOther)
	require.NoError(t, err)
	require.Len(t, theirProjects, 1)
	require.Equal(t, "other", theirProjects[0].Owner)
	_, err = ops.ListEnvironments(asOther, "sophia", "shop")
	require.ErrorIs(t, err, errs.ErrProjectNotFound)
	_, err = ops.CreateEnvironment(asOther, "sophia", "shop", models.CreateEnvironmentInput{Slug: "staging"})
	require.ErrorIs(t, err, errs.ErrProjectNotFound)

	ref := models.EnvironmentRef{Owner: "sophia", Project: "shop", Environment: "prod"}
	_, err = az.Environment(asOther, ref, models.RoleRead)
	require.ErrorIs(t, err, errs.ErrEnvironmentNotFound)
	_, err = az.Environment(t.Context(), ref, models.RoleRead)
	require.ErrorIs(t, err, errs.ErrInvalidToken)
	ref.Owner = "other"
	env, err := az.Environment(asOther, ref, models.RoleManage)
	require.NoError(t, err)
	require.Equal(t, theirs.ID, env.ID)
}
