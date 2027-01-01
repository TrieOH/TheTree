package authz_test

import (
	"net/http"
	"testing"
	"uuid"

	"wspr/gen/db"
	"wspr/gen/errs"
	"wspr/internal/features/projects"
	"wspr/internal/rules/authz"
	"wspr/internal/testsetup/api"
	"wspr/models"

	"github.com/stretchr/testify/require"
)

func TestEveryProtectedRouteNeedsACaller(t *testing.T) {
	a := api.New(t)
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
		a.Call(route.method, route.path, body).Problem(http.StatusUnauthorized, "unauthenticated")
		a.As("wspr_adm_made-up").Call(route.method, route.path, body).Problem(http.StatusUnauthorized, "invalid-token")
		a.As("a.jwt.token").Call(route.method, route.path, body).Problem(http.StatusUnauthorized, "invalid-token")
	}
}

func TestOwnerManagesTheirProjects(t *testing.T) {
	a := api.New(t)
	token := a.Login()

	var project models.Project
	a.As(token).Call(http.MethodPost, "/projects", models.CreateProjectInput{Slug: "informd"}).Into(http.StatusCreated, &project)
	require.Equal(t, "sophia", project.Owner)
	require.Equal(t, "informd", project.Slug)
	a.As(token).Call(http.MethodPost, "/projects", models.CreateProjectInput{Slug: "informd"}).Problem(http.StatusConflict, "project-exists")
	a.As(token).Call(http.MethodPost, "/projects", models.CreateProjectInput{Slug: "In/formd"}).Problem(http.StatusBadRequest, "validation")

	var projectList api.List[models.Project]
	a.As(token).Call(http.MethodGet, "/projects", nil).Into(http.StatusOK, &projectList)
	require.Equal(t, []models.Project{project}, projectList.Items)

	const envs = "/projects/sophia/informd/environments"
	var env models.Environment
	a.As(token).Call(http.MethodPost, envs, models.CreateEnvironmentInput{Slug: "prod"}).Into(http.StatusCreated, &env)
	require.Equal(t, int64(1), env.Version)
	require.Equal(t, models.RoleManage, env.Role)
	a.As(token).Call(http.MethodPost, envs, models.CreateEnvironmentInput{Slug: "prod"}).Problem(http.StatusConflict, "environment-exists")
	a.As(token).Call(http.MethodPost, envs, models.CreateEnvironmentInput{Slug: "-"}).Problem(http.StatusBadRequest, "validation")

	var envList api.List[models.Environment]
	a.As(token).Call(http.MethodGet, envs, nil).Into(http.StatusOK, &envList)
	require.Equal(t, []models.Environment{env}, envList.Items)
}

// The second owner is inserted straight into the database: nothing creates
// one yet. The super admin gets no way in either.
func TestAnotherOwnersProjectLooksLikeOneThatDoesNotExist(t *testing.T) {
	a := api.New(t)
	token := a.Login()
	queries := db.NewDB(a.DB.Pool)
	az := authz.New(queries)
	ops := projects.New(projects.Deps{DB: queries, Authz: az})

	var other uuid.UUID
	require.NoError(t, a.DB.Pool.QueryRow(t.Context(), "INSERT INTO owners (handle, kind) VALUES ('other', 'user') RETURNING id").Scan(&other))
	ctx, asOther := t.Context(), authz.Caller{OwnerID: other, Handle: "other"}

	// Both have a project and an environment with the same slugs.
	_, err := ops.CreateProject(ctx, asOther, models.CreateProjectInput{Slug: "shop"})
	require.NoError(t, err)
	theirs, err := ops.CreateEnvironment(ctx, asOther, "other", "shop", models.CreateEnvironmentInput{Slug: "prod"})
	require.NoError(t, err)
	var mine models.Environment
	a.As(token).Call(http.MethodPost, "/projects", models.CreateProjectInput{Slug: "shop"}).Into(http.StatusCreated, new(models.Project))
	a.As(token).Call(http.MethodPost, "/projects/sophia/shop/environments", models.CreateEnvironmentInput{Slug: "prod"}).Into(http.StatusCreated, &mine)
	require.NotEqual(t, theirs.ID, mine.ID)

	// The super admin sees only their own.
	var projectList api.List[models.Project]
	a.As(token).Call(http.MethodGet, "/projects", nil).Into(http.StatusOK, &projectList)
	require.Len(t, projectList.Items, 1)
	require.Equal(t, "sophia", projectList.Items[0].Owner)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		taken := a.As(token).Call(method, "/projects/other/shop/environments", models.CreateEnvironmentInput{Slug: "staging"})
		missing := a.As(token).Call(method, "/projects/other/nope/environments", models.CreateEnvironmentInput{Slug: "staging"})
		taken.Problem(http.StatusNotFound, "not-found")
		missing.Problem(http.StatusNotFound, "not-found")
	}

	// And the other owner sees only theirs.
	theirProjects, err := ops.ListProjects(ctx, asOther)
	require.NoError(t, err)
	require.Len(t, theirProjects, 1)
	require.Equal(t, "other", theirProjects[0].Owner)
	_, err = ops.ListEnvironments(ctx, asOther, "sophia", "shop")
	require.ErrorIs(t, err, errs.ErrProjectNotFound)
	_, err = ops.CreateEnvironment(ctx, asOther, "sophia", "shop", models.CreateEnvironmentInput{Slug: "staging"})
	require.ErrorIs(t, err, errs.ErrProjectNotFound)

	ref := models.EnvironmentRef{Owner: "sophia", Project: "shop", Environment: "prod"}
	_, err = az.Environment(ctx, asOther, ref, models.RoleRead)
	require.ErrorIs(t, err, errs.ErrEnvironmentNotFound)
	ref.Owner = "other"
	env, err := az.Environment(ctx, asOther, ref, models.RoleManage)
	require.NoError(t, err)
	require.Equal(t, theirs.ID, env.ID)
}
