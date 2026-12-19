-- +goose Up

-- 1. Rename actor_profiles -> profiles and its indexes.
ALTER TABLE actor_profiles RENAME TO profiles;
ALTER INDEX uniq_actor_profiles_handle RENAME TO uniq_profiles_handle;
ALTER INDEX idx_actor_profiles_profile_gin RENAME TO idx_profiles_profile_gin;

-- 2. Add surrogate UUIDv7 primary key, replacing the actor_id primary key.
ALTER TABLE profiles ADD COLUMN id UUID NOT NULL DEFAULT uuidv7();
ALTER TABLE profiles DROP CONSTRAINT actor_profiles_pkey;
ALTER TABLE profiles ADD CONSTRAINT profiles_pkey PRIMARY KEY (id);

-- 3. Make actor_id nullable with ON DELETE CASCADE and a partial unique index.
ALTER TABLE profiles ALTER COLUMN actor_id DROP NOT NULL;
ALTER TABLE profiles DROP CONSTRAINT actor_profiles_actor_id_fkey;
ALTER TABLE profiles ADD CONSTRAINT profiles_actor_id_fkey
    FOREIGN KEY (actor_id) REFERENCES actors(id) ON DELETE CASCADE;
CREATE UNIQUE INDEX uniq_profiles_actor_id
    ON profiles (actor_id) WHERE actor_id IS NOT NULL;

-- 4. Add organization_id with ON DELETE CASCADE and a partial unique index.
ALTER TABLE profiles ADD COLUMN organization_id UUID
    REFERENCES organizations(id) ON DELETE CASCADE;
CREATE UNIQUE INDEX uniq_profiles_organization_id
    ON profiles (organization_id) WHERE organization_id IS NOT NULL;

-- 5. Exclusive-arc owner check: a profile belongs to exactly one actor or one organization.
ALTER TABLE profiles ADD CONSTRAINT chk_profiles_owner
    CHECK ((actor_id IS NOT NULL)::int + (organization_id IS NOT NULL)::int = 1);

-- 6. Add visibility, backfill existing actor rows ('private' for platform actors,
-- 'public' for project actors), then enforce NOT NULL and check constraint.
ALTER TABLE profiles ADD COLUMN visibility TEXT;
UPDATE profiles p
SET visibility = CASE
    WHEN a.project_id IS NULL THEN 'private'
    ELSE 'public'
END
FROM actors a
WHERE a.id = p.actor_id;
ALTER TABLE profiles ALTER COLUMN visibility SET NOT NULL;
ALTER TABLE profiles ADD CONSTRAINT chk_profiles_visibility
    CHECK (visibility IN ('public', 'private'));

-- 7. Drop uniq_profiles_handle temporarily while normalizing handles and backfilling orgs.
DROP INDEX uniq_profiles_handle;

-- Normalize existing actor handles to ASCII [a-z0-9_-], 2-39 chars, starting
-- and ending with [a-z0-9]. Strip Latin accents with pure Postgres translate(),
-- take local part before '@' when present, collapse invalid runs to '-', trim
-- leading/trailing '-' and '_', clamp to 39 chars, and fall back when < 2 chars.
WITH normalized AS (
    SELECT
        id,
        actor_id,
        rtrim(
            left(
                trim(
                    both '-_' from regexp_replace(
                        lower(
                            translate(
                                split_part(handle, '@', 1),
                                'áàâãäåāăąéèêëēĕėęěíìîïĩīĭįıóòôõöøōŏőúùûüũūŭůűųçćĉċčñńņňýÿŷžźżšśŝşđďłĺļľřŕŗťţğĝġģÁÀÂÃÄÅĀĂĄÉÈÊËĒĔĖĘĚÍÌÎÏĨĪĬĮİÓÒÔÕÖØŌŎŐÚÙÛÜŨŪŬŮŰŲÇĆĈĊČÑŃŅŇÝŸŶŽŹŻŠŚŜŞĐĎŁĹĻĽŘŔŖŤŢĞĜĠĢ',
                                'aaaaaaaaaeeeeeeeeeiiiiiiiiiooooooooouuuuuuuuuucccccnnnnyyyzzzssssddllllrrrttggggaaaaaaaaaeeeeeeeeeiiiiiiiiiooooooooouuuuuuuuuucccccnnnnyyyzzzssssddllllrrrttgggg'
                            )
                        ),
                        '[^a-z0-9_-]+',
                        '-',
                        'g'
                    )
                ),
                39
            ),
            '-_'
        ) AS norm
    FROM profiles
    WHERE handle IS NOT NULL
)
UPDATE profiles p
SET handle = CASE
    WHEN length(n.norm) >= 2 THEN n.norm
    ELSE 'u_' || substr(replace(n.actor_id::text, '-', ''), 1, 6)
END
FROM normalized n
WHERE p.id = n.id;

-- 8. Backfill a private profile row for every existing organization using its normalized slug.
WITH org_norm AS (
    SELECT
        o.id,
        o.created_at,
        rtrim(
            left(
                trim(
                    both '-_' from regexp_replace(
                        lower(
                            translate(
                                split_part(o.slug, '@', 1),
                                'áàâãäåāăąéèêëēĕėęěíìîïĩīĭįıóòôõöøōŏőúùûüũūŭůűųçćĉċčñńņňýÿŷžźżšśŝşđďłĺļľřŕŗťţğĝġģÁÀÂÃÄÅĀĂĄÉÈÊËĒĔĖĘĚÍÌÎÏĨĪĬĮİÓÒÔÕÖØŌŎŐÚÙÛÜŨŪŬŮŰŲÇĆĈĊČÑŃŅŇÝŸŶŽŹŻŠŚŜŞĐĎŁĹĻĽŘŔŖŤŢĞĜĠĢ',
                                'aaaaaaaaaeeeeeeeeeiiiiiiiiiooooooooouuuuuuuuuucccccnnnnyyyzzzssssddllllrrrttggggaaaaaaaaaeeeeeeeeeiiiiiiiiiooooooooouuuuuuuuuucccccnnnnyyyzzzssssddllllrrrttgggg'
                            )
                        ),
                        '[^a-z0-9_-]+',
                        '-',
                        'g'
                    )
                ),
                39
            ),
            '-_'
        ) AS norm
    FROM organizations o
)
INSERT INTO profiles (organization_id, handle, visibility, profile, schema_version, outdated, updated_at)
SELECT
    n.id,
    CASE
        WHEN length(n.norm) >= 2 THEN n.norm
        ELSE 'o_' || substr(replace(n.id::text, '-', ''), 1, 6)
    END,
    'private',
    '{}'::jsonb,
    1,
    false,
    n.created_at
FROM org_norm n;

-- Deduplicate any colliding handles deterministically across all profiles.
-- Existing actor profiles win rank 1 over backfilled org profiles; within each
-- group, oldest updated_at then owner UUID wins.
WITH ranked AS (
    SELECT
        id,
        handle AS norm,
        ROW_NUMBER() OVER (
            PARTITION BY handle
            ORDER BY (actor_id IS NULL) ASC, updated_at ASC, COALESCE(actor_id, organization_id) ASC
        ) AS rn
    FROM profiles
    WHERE handle IS NOT NULL
)
UPDATE profiles p
SET handle = rtrim(left(r.norm, 39 - length('-' || r.rn::text)), '-_') || '-' || r.rn::text
FROM ranked r
WHERE p.id = r.id
  AND r.rn >= 2;

-- 9. Recreate unique index on profiles.handle.
CREATE UNIQUE INDEX uniq_profiles_handle
    ON profiles (handle) WHERE handle IS NOT NULL;

-- 10. Enforce ASCII handle format constraint.
ALTER TABLE profiles ADD CONSTRAINT chk_profiles_handle_format
    CHECK (handle IS NULL OR handle ~ '^[a-z0-9][a-z0-9_-]{0,37}[a-z0-9]$');

-- 11. Drop organizations.slug so profiles.handle is the single source of truth.
ALTER TABLE organizations DROP COLUMN slug;

-- +goose Down

-- Restore organizations.slug from profiles.handle.
ALTER TABLE organizations ADD COLUMN slug TEXT;
UPDATE organizations o
SET slug = p.handle
FROM profiles p
WHERE p.organization_id = o.id;
UPDATE organizations
SET slug = 'o_' || substr(replace(id::text, '-', ''), 1, 6)
WHERE slug IS NULL;
ALTER TABLE organizations ALTER COLUMN slug SET NOT NULL;
ALTER TABLE organizations ADD CONSTRAINT uniq_organizations_slug UNIQUE (slug);

-- Remove organization profile rows before restoring actor_profiles.
DELETE FROM profiles WHERE organization_id IS NOT NULL;

-- Drop new constraints, indexes, and columns.
ALTER TABLE profiles DROP CONSTRAINT chk_profiles_handle_format;
ALTER TABLE profiles DROP CONSTRAINT chk_profiles_visibility;
ALTER TABLE profiles DROP CONSTRAINT chk_profiles_owner;
DROP INDEX uniq_profiles_organization_id;
DROP INDEX uniq_profiles_actor_id;
ALTER TABLE profiles DROP COLUMN organization_id;
ALTER TABLE profiles DROP COLUMN visibility;

-- Restore actor_id as primary key and original FK.
ALTER TABLE profiles DROP CONSTRAINT profiles_pkey;
ALTER TABLE profiles DROP COLUMN id;
ALTER TABLE profiles ALTER COLUMN actor_id SET NOT NULL;
ALTER TABLE profiles ADD CONSTRAINT actor_profiles_pkey PRIMARY KEY (actor_id);
ALTER TABLE profiles DROP CONSTRAINT profiles_actor_id_fkey;
ALTER TABLE profiles ADD CONSTRAINT actor_profiles_actor_id_fkey
    FOREIGN KEY (actor_id) REFERENCES actors(id);

-- Restore table and index names.
ALTER INDEX uniq_profiles_handle RENAME TO uniq_actor_profiles_handle;
ALTER INDEX idx_profiles_profile_gin RENAME TO idx_actor_profiles_profile_gin;
ALTER TABLE profiles RENAME TO actor_profiles;
