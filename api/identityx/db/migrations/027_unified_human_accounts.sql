-- +goose Up
-- One human account per email per scope (ADR-0027). An actor's auth_method
-- becomes informative only (how the account was first created): the same
-- actor can hold a password and several linked OAuth identities, one per
-- provider.
--
-- The new unique index cannot be built while duplicate human accounts share
-- an email in one scope. This migration never merges or deletes accounts on
-- its own: it refuses to run until the duplicates are merged with
-- api/identityx/cmd/merge-duplicate-actors (see its README), so the deploy
-- is gated on that one-off having run first.
-- +goose StatementBegin
DO $$
DECLARE
    dup_pairs     BIGINT;
    dup_actors    BIGINT;
    dup_providers BIGINT;
BEGIN
    SELECT count(*), COALESCE(sum(n), 0)
      INTO dup_pairs, dup_actors
      FROM (
          SELECT count(*) AS n
            FROM actors
           WHERE type = 'human'
           GROUP BY LOWER(email), project_id
          HAVING count(*) > 1
      ) d;
    IF dup_pairs > 0 THEN
        RAISE EXCEPTION '027_unified_human_accounts: % duplicate human (LOWER(email), project_id) pairs across % actors; run api/identityx/cmd/merge-duplicate-actors with -apply before this migration', dup_pairs, dup_actors;
    END IF;

    SELECT count(*)
      INTO dup_providers
      FROM (
          SELECT 1
            FROM actor_external_identities
           GROUP BY actor_id, provider
          HAVING count(*) > 1
      ) p;
    IF dup_providers > 0 THEN
        RAISE EXCEPTION '027_unified_human_accounts: % actors hold more than one identity for the same provider; run api/identityx/cmd/merge-duplicate-actors with -apply before this migration', dup_providers;
    END IF;
END
$$;
-- +goose StatementEnd

DROP INDEX uniq_email_per_scope_per_method;
CREATE UNIQUE INDEX uniq_human_email_per_scope
    ON actors (LOWER(email), project_id) NULLS NOT DISTINCT
    WHERE type = 'human';

-- One linked identity per provider per actor: unlinking names the provider.
ALTER TABLE actor_external_identities
    ADD CONSTRAINT uniq_external_identity_actor_provider UNIQUE (actor_id, provider);

-- A connect started by a signed-in actor to link a provider to that actor
-- (NULL for a sign-in). The link callback only binds to this actor.
ALTER TABLE oauth_login_states
    ADD COLUMN link_actor_id UUID REFERENCES actors(id) ON DELETE CASCADE;
CREATE INDEX idx_oauth_login_states_link_actor_id
    ON oauth_login_states (link_actor_id) WHERE link_actor_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_oauth_login_states_link_actor_id;
ALTER TABLE oauth_login_states DROP COLUMN IF EXISTS link_actor_id;
ALTER TABLE actor_external_identities
    DROP CONSTRAINT IF EXISTS uniq_external_identity_actor_provider;
DROP INDEX IF EXISTS uniq_human_email_per_scope;
CREATE UNIQUE INDEX uniq_email_per_scope_per_method
    ON actors (LOWER(email), project_id, auth_method) NULLS NOT DISTINCT;
