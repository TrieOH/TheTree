-- +goose Up
-- Who is in each active project: its members, and everyone in its organization.
CREATE VIEW project_people AS
SELECT pm.project_id, pm.actor_id
FROM project_members pm
JOIN projects pr ON pr.id = pm.project_id AND pr.deleted_at IS NULL AND pr.deactivated_at IS NULL
UNION ALL
SELECT pr.id, om.actor_id
FROM projects pr
JOIN organizations o ON o.id = pr.organization_id AND o.deleted_at IS NULL
JOIN org_members om ON om.organization_id = o.id
WHERE pr.deleted_at IS NULL AND pr.deactivated_at IS NULL;

-- The actors whose profile a caller may see. This is the only place with that
-- rule. A null caller is somebody who isn't signed in.
--
-- It returns a table, and not whether one profile can be seen, because Postgres
-- puts a function like this inside the query that calls it, with the query's own
-- conditions. It has to stay one plain SELECT, STABLE and not STRICT for that.
-- +goose StatementBegin
CREATE FUNCTION visible_actors(caller UUID, caller_project UUID, caller_type TEXT)
RETURNS TABLE (id UUID) LANGUAGE sql STABLE AS $$
    SELECT a.id
    FROM actors a
    JOIN profiles p ON p.actor_id = a.id
    WHERE a.deleted_at IS NULL
      AND a.deactivated_at IS NULL
      AND (
          p.visibility = 'public'
          OR (caller IS NOT NULL AND (
              a.id = caller
              -- A platform person: whoever shares an organization or a project
              -- with them, or was invited by them.
              OR (a.project_id IS NULL AND (
                  EXISTS (
                      SELECT 1
                      FROM org_members me
                      JOIN org_members them ON them.organization_id = me.organization_id
                      JOIN organizations o ON o.id = me.organization_id AND o.deleted_at IS NULL
                      WHERE me.actor_id = caller AND them.actor_id = a.id
                  )
                  OR EXISTS (
                      SELECT 1
                      FROM project_people me
                      JOIN project_people them ON them.project_id = me.project_id
                      WHERE me.actor_id = caller AND them.actor_id = a.id
                  )
                  OR EXISTS (
                      SELECT 1
                      FROM invitations i
                      JOIN actors ca ON ca.id = caller
                      WHERE i.invited_by = a.id
                        AND i.status = 'pending'
                        AND i.expires_at > NOW()
                        AND LOWER(i.email) = LOWER(ca.email)
                  )
              ))
              -- A project's user: the project's own services, and its people.
              OR (a.project_id = caller_project AND caller_type = 'service')
              OR EXISTS (
                  SELECT 1 FROM project_people me
                  WHERE me.project_id = a.project_id AND me.actor_id = caller
              )
          ))
      )
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION visible_actors(UUID, UUID, TEXT);
DROP VIEW project_people;
