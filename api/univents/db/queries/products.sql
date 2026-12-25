-- @not_found ErrProductNotFound

-- name: CreateProductPurchases :many
INSERT INTO product_purchases (edition_id, variant_id, purchaser_id, registration_id, quantity, status)
SELECT
    @edition_id,
    unnest(@variant_ids::uuid[]),
    @purchaser_id,
    @registration_id,
    unnest(@quantities::int[]),
    @status
RETURNING *;

-- name: UpdateProductPurchaseStatuses :many
UPDATE product_purchases
SET
    status        = @status,
    status_reason = @status_reason,
    updated_at    = now()
WHERE id = ANY(@ids::uuid[])
RETURNING *;

-- name: CreateProduct :one
INSERT INTO products (edition_id, vendor_code, requires_registration)
VALUES (@edition_id, @vendor_code, @requires_registration)
RETURNING *;

-- name: CreateProductVariant :one
INSERT INTO product_variants (edition_id, product_id, vendor_code, name, description, price, stock)
VALUES (@edition_id, @product_id, @vendor_code, @name, @description, @price, @stock)
RETURNING *;

-- name: GetProductByID :one
SELECT *
FROM products
WHERE id = @id
  AND deleted_at IS NULL;

-- name: GetProductByVendorCode :one
SELECT *
FROM products
WHERE edition_id = @edition_id
  AND vendor_code = @vendor_code
  AND deleted_at IS NULL;

-- name: ListProductsByEdition :many
SELECT *
FROM products
WHERE edition_id = @edition_id
  AND deleted_at IS NULL
ORDER BY created_at;

-- name: GetProductVariantByID :one
SELECT *
FROM product_variants
WHERE id = @id
  AND deleted_at IS NULL;

-- name: GetProductVariantsByIDsForUpdate :many
-- Row locks for the checkout tx (split 7): serializes concurrent checkouts on
-- the same variants before availability is checked, in deterministic id order.
SELECT *
FROM product_variants
WHERE id = ANY(@ids::uuid[])
  AND deleted_at IS NULL
ORDER BY id
FOR UPDATE;

-- name: GetProductVariantByVendorCode :one
SELECT *
FROM product_variants
WHERE edition_id = @edition_id
  AND vendor_code = @vendor_code
  AND deleted_at IS NULL;

-- name: ListProductVariantsByProduct :many
SELECT *
FROM product_variants
WHERE product_id = @product_id
  AND deleted_at IS NULL
ORDER BY created_at;

-- name: PatchProduct :one
UPDATE products
SET
    vendor_code           = COALESCE(sqlc.narg('vendor_code'), vendor_code),
    requires_registration = COALESCE(sqlc.narg('requires_registration'), requires_registration),
    updated_at            = now()
WHERE id = @id
  AND deleted_at IS NULL
RETURNING *;

-- name: PatchProductVariant :one
UPDATE product_variants
SET
    vendor_code  = COALESCE(sqlc.narg('vendor_code'), vendor_code),
    name         = COALESCE(sqlc.narg('name'), name),
    description  = CASE WHEN @set_description::bool THEN sqlc.narg('description')::text ELSE description END,
    price        = COALESCE(sqlc.narg('price'), price),
    stock        = CASE WHEN @set_stock::bool THEN sqlc.narg('stock')::int ELSE stock END,
    gallery_urls = @gallery_urls,
    updated_at   = now()
WHERE id = @id
  AND deleted_at IS NULL
RETURNING *;

-- name: DeleteProduct :exec
WITH deleted_variants AS (
    UPDATE product_variants
    SET deleted_at = now(), updated_at = now()
    WHERE product_id = @id AND deleted_at IS NULL
)
UPDATE products
SET deleted_at = now(), updated_at = now()
WHERE products.id = @id AND products.deleted_at IS NULL;

-- name: DeleteProductVariant :exec
UPDATE product_variants
SET
    deleted_at = now(),
    updated_at = now()
WHERE id = @id
  AND deleted_at IS NULL;
