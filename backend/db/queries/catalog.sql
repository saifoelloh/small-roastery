-- name: CreateProduct :one
INSERT INTO products (slug, name, description, type, series, origin, process, roast_level, tasting_notes,
                      brew_recipe, rest_days_hint, image_paths, is_archived, is_active, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $15)
RETURNING *;

-- name: UpdateProduct :one
UPDATE products SET slug = $2, name = $3, description = $4, type = $5, series = $6, origin = $7, process = $8,
                    roast_level = $9, tasting_notes = $10, brew_recipe = $11, rest_days_hint = $12,
                    image_paths = $13, is_archived = $14, is_active = $15, updated_at = $16
WHERE id = $1
RETURNING *;

-- name: GetProduct :one
SELECT * FROM products WHERE id = $1;

-- name: GetProductBySlug :one
SELECT * FROM products WHERE slug = $1;

-- name: ListProducts :many
SELECT * FROM products
WHERE (sqlc.narg('type')::text IS NULL OR type = sqlc.narg('type'))
  AND (sqlc.narg('series')::text IS NULL OR series = sqlc.narg('series'))
  AND (NOT sqlc.arg('only_active')::bool OR is_active)
ORDER BY created_at DESC, id;

-- name: CreateVariant :one
INSERT INTO product_variants (product_id, sku, weight_g, price_idr) VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetVariant :one
SELECT * FROM product_variants WHERE id = $1;

-- name: UpdateVariant :one
UPDATE product_variants
SET price_idr = COALESCE(sqlc.narg('price_idr'), price_idr), is_active = COALESCE(sqlc.narg('is_active'), is_active)
WHERE id = $1
RETURNING *;

-- name: ListVariantsByProducts :many
SELECT * FROM product_variants WHERE product_id = ANY($1::uuid[]) ORDER BY weight_g;

-- name: AdminSearchProducts :many
SELECT * FROM products p
WHERE (sqlc.arg('status')::text = 'all'
       OR (sqlc.arg('status')::text = 'active' AND p.is_active AND NOT p.is_archived)
       OR (sqlc.arg('status')::text = 'archived' AND p.is_archived)
       OR (sqlc.arg('status')::text = 'inactive' AND NOT p.is_active))
  AND (sqlc.arg('q')::text = ''
       OR strpos(lower(p.name), lower(sqlc.arg('q')::text)) > 0
       OR strpos(lower(p.slug), lower(sqlc.arg('q')::text)) > 0
       OR strpos(lower(p.origin), lower(sqlc.arg('q')::text)) > 0)
ORDER BY (CASE WHEN sqlc.arg('sort')::text = 'name' THEN p.name END), p.created_at DESC, p.id
LIMIT sqlc.arg('lim')::int OFFSET sqlc.arg('off')::int;

-- name: AdminCountProducts :one
SELECT count(*) FROM products p
WHERE (sqlc.arg('status')::text = 'all'
       OR (sqlc.arg('status')::text = 'active' AND p.is_active AND NOT p.is_archived)
       OR (sqlc.arg('status')::text = 'archived' AND p.is_archived)
       OR (sqlc.arg('status')::text = 'inactive' AND NOT p.is_active))
  AND (sqlc.arg('q')::text = ''
       OR strpos(lower(p.name), lower(sqlc.arg('q')::text)) > 0
       OR strpos(lower(p.slug), lower(sqlc.arg('q')::text)) > 0
       OR strpos(lower(p.origin), lower(sqlc.arg('q')::text)) > 0);

-- name: AdminProductSummary :one
SELECT count(*) AS all_count,
       count(*) FILTER (WHERE p.is_active AND NOT p.is_archived) AS active_count,
       count(*) FILTER (WHERE p.is_archived) AS archived_count,
       count(*) FILTER (WHERE NOT p.is_active) AS inactive_count,
       count(*) FILTER (WHERE p.is_active AND cardinality(p.image_paths) = 0) AS without_photo,
       count(*) FILTER (WHERE p.is_active AND NOT EXISTS (
           SELECT 1 FROM product_variants v WHERE v.product_id = p.id AND v.is_active)) AS without_active_variant
FROM products p;
