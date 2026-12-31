package secrets_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"wspr/gen/db"
	"wspr/gen/errs"
	"wspr/internal/features/keys"
	"wspr/internal/features/secrets"
	"wspr/internal/rules/authz"
	"wspr/internal/testsetup/api"
	"wspr/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"trieoh.com/wspr/servicekey"
)

const prod = "/projects/sophia/shop/environments/prod"

// newProd is an API with the admin logged in and sophia/shop's prod created.
func newProd(t *testing.T) (a *api.API, token string) {
	t.Helper()
	a = api.New(t)
	token = a.Login()
	a.Call(token, http.MethodPost, "/projects", models.CreateProjectInput{Slug: "shop"}).Into(http.StatusCreated, new(models.Project))
	a.Call(token, http.MethodPost, "/projects/sophia/shop/environments", models.CreateEnvironmentInput{Slug: "prod"}).
		Into(http.StatusCreated, new(models.Environment))
	return a, token
}

func change(a *api.API, token string, body models.ChangeSecretsInput) (version int64) {
	a.T.Helper()
	var v models.EnvironmentVersion
	a.Call(token, http.MethodPatch, prod+"/secrets", body).Into(http.StatusOK, &v)
	return v.Version
}

func newKey(a *api.API, token string) models.CreatedServiceKey {
	a.T.Helper()
	var key models.CreatedServiceKey
	a.Call(token, http.MethodPost, prod+"/keys", models.CreateServiceKeyInput{Name: "shop"}).Into(http.StatusCreated, &key)
	return key
}

// bundle asks for a bundle with this X-API-Key.
func bundle(a *api.API, apiKey string) api.Answer {
	a.T.Helper()
	req := httptest.NewRequestWithContext(a.T.Context(), http.MethodGet, "/bundle", http.NoBody)
	req.Header.Set("X-API-Key", apiKey)
	rec := httptest.NewRecorder()
	a.Handler.ServeHTTP(rec, req)
	return api.Answer{T: a.T, Status: rec.Code, Body: rec.Body.Bytes()}
}

// open does what wspr run does: fetch the bundle and decrypt it.
func open(a *api.API, raw string) (values map[string]string, version int64) {
	a.T.Helper()
	key, err := servicekey.Derive(raw)
	require.NoError(a.T, err)
	var b models.Bundle
	bundle(a, key.Lookup).Into(http.StatusOK, &b)
	values, err = servicekey.Open(key.BundleKey, b.KeyID, b.Version, b.Ciphertext)
	require.NoError(a.T, err)
	return values, b.Version
}

func TestSecretsReachTheService(t *testing.T) {
	a, token := newProd(t)
	key := newKey(a, token)

	values, version := open(a, key.Key)
	require.Empty(t, values)
	require.Equal(t, int64(1), version, "creating a key changes no secret")

	require.Equal(t, int64(2), change(a, token, models.ChangeSecretsInput{Set: map[string]string{"A": "1", "B": "two\nlines", "C": ""}}))
	require.Equal(t, int64(3), change(a, token, models.ChangeSecretsInput{Set: map[string]string{"A": "changed"}, Delete: []string{"C"}}))
	values, version = open(a, key.Key)
	require.Equal(t, map[string]string{"A": "changed", "B": "two\nlines"}, values)
	require.Equal(t, int64(3), version)

	var names, withValues api.List[models.Secret]
	a.Call(token, http.MethodGet, prod+"/secrets", nil).Into(http.StatusOK, &names)
	require.Len(t, names.Items, 2)
	require.Equal(t, "A", names.Items[0].Name)
	require.Nil(t, names.Items[0].Value, "names only, unless asked")
	a.Call(token, http.MethodGet, prod+"/secrets?values=true", nil).Into(http.StatusOK, &withValues)
	require.Equal(t, "changed", *withValues.Items[0].Value)
}

func TestAWriteHappensWhollyOrNotAtAll(t *testing.T) {
	a, token := newProd(t)
	key := newKey(a, token)
	change(a, token, models.ChangeSecretsInput{Set: map[string]string{"A": "1"}})

	a.Call(token, http.MethodPatch, prod+"/secrets", models.ChangeSecretsInput{
		Set: map[string]string{"A": "2", "B": "2"}, Delete: []string{"MISSING"},
	}).Problem(http.StatusNotFound, "not-found")

	for name, body := range map[string]models.ChangeSecretsInput{
		"nothing":        {},
		"bad name":       {Set: map[string]string{"A": "2", "not-a-name": "x"}},
		"starts w/digit": {Set: map[string]string{"1A": "x"}},
		"WSPR_KEY":       {Set: map[string]string{"WSPR_KEY": "x"}},
		"zero byte":      {Set: map[string]string{"A": "a\x00b"}},
		"too big":        {Set: map[string]string{"A": strings.Repeat("x", 64<<10+1)}},
		"set and delete": {Set: map[string]string{"A": "2"}, Delete: []string{"A"}},
		"deleted twice":  {Delete: []string{"A", "A"}},
	} {
		answer := a.Call(token, http.MethodPatch, prod+"/secrets", body)
		require.Equal(t, http.StatusBadRequest, answer.Status, name)
	}

	values, version := open(a, key.Key)
	require.Equal(t, map[string]string{"A": "1"}, values)
	require.Equal(t, int64(2), version, "a refused write takes no version")
}

func TestOnlyTheLookupValueGetsABundle(t *testing.T) {
	a, token := newProd(t)
	key := newKey(a, token)
	derived, err := servicekey.Derive(key.Key)
	require.NoError(t, err)

	bundle(a, "").Problem(http.StatusUnauthorized, "unauthenticated")
	bundle(a, "made-up").Problem(http.StatusUnauthorized, "invalid-api-key")
	bundle(a, key.Key).Problem(http.StatusUnauthorized, "invalid-api-key")
	bundle(a, string(secrets.HashLookup(derived.Lookup))).Problem(http.StatusUnauthorized, "invalid-api-key")
	a.Call(token, http.MethodGet, "/bundle", nil).Problem(http.StatusUnauthorized, "unauthenticated")
	a.Call(derived.Lookup, http.MethodGet, prod+"/secrets", nil).Problem(http.StatusUnauthorized, "invalid-token")
}

func TestARevokedKeyStopsForGood(t *testing.T) {
	a, token := newProd(t)
	revoked, kept := newKey(a, token), newKey(a, token)
	derived, err := servicekey.Derive(revoked.Key)
	require.NoError(t, err)

	for range 2 { // revoking twice is fine
		require.Equal(t, http.StatusNoContent, a.Call(token, http.MethodDelete, prod+"/keys/"+revoked.ID.String(), nil).Status)
	}
	bundle(a, derived.Lookup).Problem(http.StatusUnauthorized, "invalid-api-key")
	change(a, token, models.ChangeSecretsInput{Set: map[string]string{"A": "1"}})
	bundle(a, derived.Lookup).Problem(http.StatusUnauthorized, "invalid-api-key")
	values, _ := open(a, kept.Key)
	require.Equal(t, map[string]string{"A": "1"}, values)

	var all api.List[models.ServiceKey]
	answer := a.Call(token, http.MethodGet, prod+"/keys", nil)
	answer.Into(http.StatusOK, &all)
	require.Len(t, all.Items, 2)
	require.NotContains(t, string(answer.Body), kept.Key)

	a.Call(token, http.MethodDelete, prod+"/keys/"+uuid.New().String(), nil).Problem(http.StatusNotFound, "not-found")
	// A key can't be revoked through another environment.
	a.Call(token, http.MethodPost, "/projects/sophia/shop/environments", models.CreateEnvironmentInput{Slug: "dev"}).
		Into(http.StatusCreated, new(models.Environment))
	a.Call(token, http.MethodDelete, "/projects/sophia/shop/environments/dev/keys/"+kept.ID.String(), nil).
		Problem(http.StatusNotFound, "not-found")
	open(a, kept.Key)
}

func TestOnlyRevokedKeysAreDeleted(t *testing.T) {
	a, token := newProd(t)
	revoked, kept := newKey(a, token), newKey(a, token)
	remove := func(environment string, id uuid.UUID) api.Answer {
		return a.Call(token, http.MethodDelete, "/projects/sophia/shop/environments/"+environment+"/revoked-keys/"+id.String(), nil)
	}
	remove("prod", revoked.ID).Problem(http.StatusNotFound, "not-found") // it still works
	require.Equal(t, http.StatusNoContent, a.Call(token, http.MethodDelete, prod+"/keys/"+revoked.ID.String(), nil).Status)

	a.Call(token, http.MethodPost, "/projects/sophia/shop/environments", models.CreateEnvironmentInput{Slug: "dev"}).
		Into(http.StatusCreated, new(models.Environment))
	remove("dev", revoked.ID).Problem(http.StatusNotFound, "not-found") // not through another environment
	a.Call("", http.MethodDelete, prod+"/revoked-keys/"+revoked.ID.String(), nil).Problem(http.StatusUnauthorized, "unauthenticated")

	require.Equal(t, http.StatusNoContent, remove("prod", revoked.ID).Status)
	remove("prod", revoked.ID).Problem(http.StatusNotFound, "not-found")
	remove("prod", kept.ID).Problem(http.StatusNotFound, "not-found")

	var all api.List[models.ServiceKey]
	a.Call(token, http.MethodGet, prod+"/keys", nil).Into(http.StatusOK, &all)
	require.Len(t, all.Items, 1)
	require.Equal(t, kept.ID, all.Items[0].ID)
	open(a, kept.Key)
	derived, err := servicekey.Derive(revoked.Key)
	require.NoError(t, err)
	bundle(a, derived.Lookup).Problem(http.StatusUnauthorized, "invalid-api-key")
}

// Every bundle read while writes are going on must hold exactly the secrets
// of the version it says it is. Readers keep going until the last writer is
// done, and a read that starts after a write answered sees that write.
func TestConcurrentWritesAndReads(t *testing.T) {
	a, token := newProd(t)
	key := newKey(a, token)
	const writers, writes = 4, 10

	var (
		mu       sync.Mutex
		versions = map[int64]string{} // what each version set MARK to
		writing  sync.WaitGroup
		reading  sync.WaitGroup
		done     = make(chan struct{})
	)
	type read struct {
		version int64
		mark    string
	}
	var reads []read
	for w := range writers {
		writing.Go(func() {
			for i := range writes {
				mark := fmt.Sprintf("%d-%d", w, i)
				v := change(a, token, models.ChangeSecretsInput{Set: map[string]string{"MARK": mark}})
				mu.Lock()
				_, taken := versions[v]
				versions[v] = mark
				mu.Unlock()
				assert.False(t, taken, "two writes got version %d", v)

				_, seen := open(a, key.Key)
				assert.GreaterOrEqual(t, seen, v, "a read after the write misses it")
			}
		})
	}
	for range 3 {
		reading.Go(func() {
			last := int64(0)
			for {
				select {
				case <-done:
					return
				default:
				}
				values, v := open(a, key.Key)
				assert.GreaterOrEqual(t, v, last, "versions went back")
				last = v
				mu.Lock()
				reads = append(reads, read{v, values["MARK"]})
				mu.Unlock()
			}
		})
	}
	writing.Wait()
	close(done)
	reading.Wait()

	require.Len(t, versions, writers*writes)
	require.Equal(t, int64(1+writers*writes), slices.Max(slices.Collect(keysOf(versions))))
	require.NotEmpty(t, reads)
	for _, r := range reads {
		require.Equal(t, versions[r.version], r.mark, "version %d came with another version's secrets", r.version)
	}
}

func keysOf(m map[int64]string) func(func(int64) bool) {
	return func(yield func(int64) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func TestTheDatabaseHoldsNothingReadable(t *testing.T) {
	a, token := newProd(t)
	key := newKey(a, token)
	derived, err := servicekey.Derive(key.Key)
	require.NoError(t, err)
	change(a, token, models.ChangeSecretsInput{Set: map[string]string{"A": "very-secret-value"}})

	var dump string
	require.NoError(t, a.Pool.QueryRow(t.Context(),
		"SELECT (SELECT string_agg(s::text, '') FROM secrets s) || (SELECT string_agg(k::text, '') FROM service_keys k)").Scan(&dump))
	for _, hidden := range []string{"very-secret-value", key.Key, derived.Lookup, string(derived.BundleKey)} {
		require.NotContains(t, dump, hidden)
		require.NotContains(t, dump, fmt.Sprintf("%x", hidden))
	}
	require.Contains(t, dump, api.Vault.RootKeyID())
}

func TestAnotherRootKeyStopsTheBoot(t *testing.T) {
	a, token := newProd(t)
	queries := db.NewDB(a.Pool)
	other := secrets.NewVault(bytes.Repeat([]byte{8}, 32))
	require.NoError(t, other.Check(t.Context(), queries), "an empty database takes any")

	newKey(a, token)
	require.NoError(t, api.Vault.Check(t.Context(), queries))
	require.ErrorContains(t, other.Check(t.Context(), queries), api.Vault.RootKeyID())
}

func TestAnotherOwnerCantTouchSecretsOrKeys(t *testing.T) {
	a, token := newProd(t)
	key := newKey(a, token)
	change(a, token, models.ChangeSecretsInput{Set: map[string]string{"A": "1"}})

	queries := db.NewDB(a.Pool)
	az := authz.New(queries)
	writer := secrets.Writer{DB: queries}
	secretOps := secrets.New(secrets.Deps{DB: queries, Authz: az, Writer: writer, Vault: api.Vault})
	keyOps := keys.New(keys.Deps{DB: queries, Authz: az, Writer: writer, Vault: api.Vault})
	var other uuid.UUID
	require.NoError(t, a.Pool.QueryRow(t.Context(), "INSERT INTO owners (handle, kind) VALUES ('other', 'user') RETURNING id").Scan(&other))
	ctx, caller := t.Context(), authz.Caller{OwnerID: other, Handle: "other"}

	_, err := secretOps.ListSecrets(ctx, caller, "sophia", "shop", "prod", nil)
	require.ErrorIs(t, err, errs.ErrEnvironmentNotFound)
	_, err = secretOps.ChangeSecrets(ctx, caller, "sophia", "shop", "prod", models.ChangeSecretsInput{Set: map[string]string{"A": "2"}})
	require.ErrorIs(t, err, errs.ErrEnvironmentNotFound)
	_, err = keyOps.ListServiceKeys(ctx, caller, "sophia", "shop", "prod")
	require.ErrorIs(t, err, errs.ErrEnvironmentNotFound)
	_, err = keyOps.CreateServiceKey(ctx, caller, "sophia", "shop", "prod", models.CreateServiceKeyInput{Name: "x"})
	require.ErrorIs(t, err, errs.ErrEnvironmentNotFound)
	require.ErrorIs(t, keyOps.RevokeServiceKey(ctx, caller, "sophia", "shop", "prod", key.ID), errs.ErrEnvironmentNotFound)

	values, version := open(a, key.Key)
	require.Equal(t, map[string]string{"A": "1"}, values)
	require.Equal(t, int64(2), version)
}
