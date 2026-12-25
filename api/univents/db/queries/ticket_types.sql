-- @not_found ErrTicketTypeNotFound

-- name: CreateTicketType :one
INSERT INTO ticket_types (edition_id, name, description, access_level, price, max_quantity)
VALUES (@edition_id, @name, @description, @access_level, @price, @max_quantity)
RETURNING *;

-- name: GetTicketTypeByID :one
SELECT *
FROM ticket_types
WHERE id = @id
  AND deleted_at IS NULL;

-- name: GetTicketTypesByIDsForUpdate :many
-- Row locks for the checkout tx (split 7): serializes concurrent checkouts on
-- the same ticket types before availability is checked — no oversell on the
-- last unit — in deterministic id order.
SELECT *
FROM ticket_types
WHERE id = ANY(@ids::uuid[])
  AND deleted_at IS NULL
ORDER BY id
FOR UPDATE;

-- name: ListTicketTypesByEdition :many
SELECT *
FROM ticket_types
WHERE edition_id = @edition_id
  AND deleted_at IS NULL
ORDER BY created_at;

-- name: PatchTicketType :one
UPDATE ticket_types
SET
    name         = COALESCE(sqlc.narg('name'), name),
    description  = CASE WHEN @set_description::bool THEN sqlc.narg('description')::text ELSE description END,
    access_level = COALESCE(sqlc.narg('access_level'), access_level),
    price        = COALESCE(sqlc.narg('price'), price),
    max_quantity = CASE WHEN @set_max_quantity::bool THEN sqlc.narg('max_quantity')::int ELSE max_quantity END,
    updated_at   = now()
WHERE id = @id
  AND deleted_at IS NULL
RETURNING *;
