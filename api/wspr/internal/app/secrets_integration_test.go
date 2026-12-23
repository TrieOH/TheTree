package app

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

	"wspr/errs"
	"wspr/internal/authz"
	"wspr/internal/envwrite"
	"wspr/internal/features/keys"
	"wspr/internal/features/projects"
	"wspr/internal/features/secrets"
	"wspr/internal/seal"
	"wspr/internal/sqlc"
	"wspr/models"

	"trieoh.com/wspr/servicekey"

	"github.com/TrieOH/ts/kit/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const prod = "/projects/sophia/shop/environments/prod"

// newProd is an API with the admin logged in and sophia/shop's prod created.
func newProd(t *testing.T) (a *api, token string) {
	t.Helper()
	a = newAPI(t)
	token = a.login()
	a.call(token, http.MethodPost, "/projects", models.CreateProjectInput{Slug: "shop"}).into(http.StatusCreated, new(models.Project))
	a.call(token, http.MethodPost, "/projects/sophia/shop/environments", models.CreateEnvironmentInput{Slug: "prod"}).
		into(http.StatusCreated, new(models.Environment))
	return a, token
}

func (a *api) change(token string, body models.ChangeSecretsInput) (version int64) {
	a.t.Helper()
	var v models.EnvironmentVersion
	a.call(token, http.MethodPatch, prod+"/secrets", body).into(http.StatusOK, &v)
	return v.Version
}

func (a *api) newKey(token string) models.CreatedServiceKey {
	a.t.Helper()
	var key models.CreatedServiceKey
	a.call(token, http.MethodPost, prod+"/keys", models.CreateServiceKeyInput{Name: "shop"}).into(http.StatusCreated, &key)
	return key
}

// bundle asks for a bundle with this X-API-Key.
func (a *api) bundle(apiKey string) answer {
	a.t.Helper()
	req := httptest.NewRequestWithContext(a.t.Context(), http.MethodGet, "/bundle", http.NoBody)
	req.Header.Set("X-API-Key", apiKey)
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return answer{t: a.t, Status: rec.Code, Body: rec.Body.Bytes()}
}

// open does what wspr run does: fetch the bundle and decrypt it.
func (a *api) open(raw string) (values map[string]string, version int64) {
	a.t.Helper()
	key, err := servicekey.Derive(raw)
	require.NoError(a.t, err)
	var b models.Bundle
	a.bundle(key.Lookup).into(http.StatusOK, &b)
	values, err = servicekey.Open(key.BundleKey, b.KeyID, b.Version, b.Ciphertext)
	require.NoError(a.t, err)
	return values, b.Version
}

func TestSecretsReachTheService(t *testing.T) {
	a, token := newProd(t)
	key := a.newKey(token)

	values, version := a.open(key.Key)
	require.Empty(t, values)
	require.Equal(t, int64(1), version, "creating a key changes no secret")

	require.Equal(t, int64(2), a.change(token, models.ChangeSecretsInput{Set: map[string]string{"A": "1", "B": "two\nlines", "C": ""}}))
	require.Equal(t, int64(3), a.change(token, models.ChangeSecretsInput{Set: map[string]string{"A": "changed"}, Delete: []string{"C"}}))
	values, version = a.open(key.Key)
	require.Equal(t, map[string]string{"A": "changed", "B": "two\nlines"}, values)
	require.Equal(t, int64(3), version)

	var names, withValues list[models.Secret]
	a.call(token, http.MethodGet, prod+"/secrets", nil).into(http.StatusOK, &names)
	require.Len(t, names.Items, 2)
	require.Equal(t, "A", names.Items[0].Name)
	require.Nil(t, names.Items[0].Value, "names only, unless asked")
	a.call(token, http.MethodGet, prod+"/secrets?values=true", nil).into(http.StatusOK, &withValues)
	require.Equal(t, "changed", *withValues.Items[0].Value)
}

func TestAWriteHappensWhollyOrNotAtAll(t *testing.T) {
	a, token := newProd(t)
	key := a.newKey(token)
	a.change(token, models.ChangeSecretsInput{Set: map[string]string{"A": "1"}})

	a.call(token, http.MethodPatch, prod+"/secrets", models.ChangeSecretsInput{
		Set: map[string]string{"A": "2", "B": "2"}, Delete: []string{"MISSING"},
	}).problem(http.StatusNotFound, "not-found")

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
		answer := a.call(token, http.MethodPatch, prod+"/secrets", body)
		require.Equal(t, http.StatusBadRequest, answer.Status, name)
	}

	values, version := a.open(key.Key)
	require.Equal(t, map[string]string{"A": "1"}, values)
	require.Equal(t, int64(2), version, "a refused write takes no version")
}

func TestOnlyTheLookupValueGetsABundle(t *testing.T) {
	a, token := newProd(t)
	key := a.newKey(token)
	derived, err := servicekey.Derive(key.Key)
	require.NoError(t, err)

	a.bundle("").problem(http.StatusUnauthorized, "unauthenticated")
	a.bundle("made-up").problem(http.StatusUnauthorized, "invalid-api-key")
	a.bundle(key.Key).problem(http.StatusUnauthorized, "invalid-api-key")
	a.bundle(string(seal.HashLookup(derived.Lookup))).problem(http.StatusUnauthorized, "invalid-api-key")
	a.call(token, http.MethodGet, "/bundle", nil).problem(http.StatusUnauthorized, "unauthenticated")
	a.call(derived.Lookup, http.MethodGet, prod+"/secrets", nil).problem(http.StatusUnauthorized, "invalid-token")
}

func TestARevokedKeyStopsForGood(t *testing.T) {
	a, token := newProd(t)
	revoked, kept := a.newKey(token), a.newKey(token)
	derived, err := servicekey.Derive(revoked.Key)
	require.NoError(t, err)

	for range 2 { // revoking twice is fine
		require.Equal(t, http.StatusNoContent, a.call(token, http.MethodDelete, prod+"/keys/"+revoked.ID.String(), nil).Status)
	}
	a.bundle(derived.Lookup).problem(http.StatusUnauthorized, "invalid-api-key")
	a.change(token, models.ChangeSecretsInput{Set: map[string]string{"A": "1"}})
	a.bundle(derived.Lookup).problem(http.StatusUnauthorized, "invalid-api-key")
	values, _ := a.open(kept.Key)
	require.Equal(t, map[string]string{"A": "1"}, values)

	var all list[models.ServiceKey]
	answer := a.call(token, http.MethodGet, prod+"/keys", nil)
	answer.into(http.StatusOK, &all)
	require.Len(t, all.Items, 2)
	require.NotContains(t, string(answer.Body), kept.Key)

	a.call(token, http.MethodDelete, prod+"/keys/"+uuid.New().String(), nil).problem(http.StatusNotFound, "not-found")
	// A key can't be revoked through another environment.
	a.call(token, http.MethodPost, "/projects/sophia/shop/environments", models.CreateEnvironmentInput{Slug: "dev"}).
		into(http.StatusCreated, new(models.Environment))
	a.call(token, http.MethodDelete, "/projects/sophia/shop/environments/dev/keys/"+kept.ID.String(), nil).
		problem(http.StatusNotFound, "not-found")
	a.open(kept.Key)
}

func TestOnlyRevokedKeysAreDeleted(t *testing.T) {
	a, token := newProd(t)
	revoked, kept := a.newKey(token), a.newKey(token)
	remove := func(environment string, id uuid.UUID) answer {
		return a.call(token, http.MethodDelete, "/projects/sophia/shop/environments/"+environment+"/revoked-keys/"+id.String(), nil)
	}
	remove("prod", revoked.ID).problem(http.StatusNotFound, "not-found") // it still works
	require.Equal(t, http.StatusNoContent, a.call(token, http.MethodDelete, prod+"/keys/"+revoked.ID.String(), nil).Status)

	a.call(token, http.MethodPost, "/projects/sophia/shop/environments", models.CreateEnvironmentInput{Slug: "dev"}).
		into(http.StatusCreated, new(models.Environment))
	remove("dev", revoked.ID).problem(http.StatusNotFound, "not-found") // not through another environment
	a.call("", http.MethodDelete, prod+"/revoked-keys/"+revoked.ID.String(), nil).problem(http.StatusUnauthorized, "unauthenticated")

	require.Equal(t, http.StatusNoContent, remove("prod", revoked.ID).Status)
	remove("prod", revoked.ID).problem(http.StatusNotFound, "not-found")
	remove("prod", kept.ID).problem(http.StatusNotFound, "not-found")

	var all list[models.ServiceKey]
	a.call(token, http.MethodGet, prod+"/keys", nil).into(http.StatusOK, &all)
	require.Len(t, all.Items, 1)
	require.Equal(t, kept.ID, all.Items[0].ID)
	a.open(kept.Key)
	derived, err := servicekey.Derive(revoked.Key)
	require.NoError(t, err)
	a.bundle(derived.Lookup).problem(http.StatusUnauthorized, "invalid-api-key")
}

// Every bundle read while writes are going on must hold exactly the secrets
// of the version it says it is. Readers keep going until the last writer is
// done, and a read that starts after a write answered sees that write.
func TestConcurrentWritesAndReads(t *testing.T) {
	a, token := newProd(t)
	key := a.newKey(token)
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
				v := a.change(token, models.ChangeSecretsInput{Set: map[string]string{"MARK": mark}})
				mu.Lock()
				_, taken := versions[v]
				versions[v] = mark
				mu.Unlock()
				assert.False(t, taken, "two writes got version %d", v)

				_, seen := a.open(key.Key)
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
				values, v := a.open(key.Key)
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
	key := a.newKey(token)
	derived, err := servicekey.Derive(key.Key)
	require.NoError(t, err)
	a.change(token, models.ChangeSecretsInput{Set: map[string]string{"A": "very-secret-value"}})

	var dump string
	require.NoError(t, a.pool.QueryRow(t.Context(),
		"SELECT (SELECT string_agg(s::text, '') FROM secrets s) || (SELECT string_agg(k::text, '') FROM service_keys k)").Scan(&dump))
	for _, hidden := range []string{"very-secret-value", key.Key, derived.Lookup, string(derived.BundleKey)} {
		require.NotContains(t, dump, hidden)
		require.NotContains(t, dump, fmt.Sprintf("%x", hidden))
	}
	require.Contains(t, dump, testVault.RootKeyID())
}

func TestAnotherRootKeyStopsTheBoot(t *testing.T) {
	a, token := newProd(t)
	repo := secrets.NewRepo(sqlc.New(a.pool))
	other := seal.NewVault(bytes.Repeat([]byte{8}, 32))
	require.NoError(t, checkRootKey(t.Context(), repo, other), "an empty database takes any")

	a.newKey(token)
	require.NoError(t, checkRootKey(t.Context(), repo, testVault))
	require.ErrorContains(t, checkRootKey(t.Context(), repo, other), testVault.RootKeyID())
}

func TestAnotherOwnerCantTouchSecretsOrKeys(t *testing.T) {
	a, token := newProd(t)
	key := a.newKey(token)
	a.change(token, models.ChangeSecretsInput{Set: map[string]string{"A": "1"}})

	q := sqlc.New(a.pool)
	repo := projects.NewRepo(q)
	az := authz.New(repo)
	writer := envwrite.Writer{Projects: repo, Tx: database.NewPGXTxRunner(a.pool)}
	secretOps := secrets.New(secrets.Deps{Secrets: secrets.NewRepo(q), Authz: az, Writer: writer, Vault: testVault})
	keyOps := keys.New(keys.Deps{Keys: keys.NewRepo(q), Authz: az, Writer: writer, Vault: testVault})
	var other uuid.UUID
	require.NoError(t, a.pool.QueryRow(t.Context(), "INSERT INTO owners (handle, kind) VALUES ('other', 'user') RETURNING id").Scan(&other))
	ctx := authz.WithCaller(t.Context(), authz.Caller{OwnerID: other, Handle: "other"})

	_, err := secretOps.ListSecrets(ctx, "sophia", "shop", "prod", nil)
	require.ErrorIs(t, err, errs.ErrEnvironmentNotFound)
	_, err = secretOps.ChangeSecrets(ctx, "sophia", "shop", "prod", models.ChangeSecretsInput{Set: map[string]string{"A": "2"}})
	require.ErrorIs(t, err, errs.ErrEnvironmentNotFound)
	_, err = keyOps.ListServiceKeys(ctx, "sophia", "shop", "prod")
	require.ErrorIs(t, err, errs.ErrEnvironmentNotFound)
	_, err = keyOps.CreateServiceKey(ctx, "sophia", "shop", "prod", models.CreateServiceKeyInput{Name: "x"})
	require.ErrorIs(t, err, errs.ErrEnvironmentNotFound)
	require.ErrorIs(t, keyOps.RevokeServiceKey(ctx, "sophia", "shop", "prod", key.ID), errs.ErrEnvironmentNotFound)

	values, version := a.open(key.Key)
	require.Equal(t, map[string]string{"A": "1"}, values)
	require.Equal(t, int64(2), version)
}
