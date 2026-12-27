-- name: InsertYoutubeIds :many
INSERT INTO youtube(id)
SELECT unnest(@ids::text[])
ON CONFLICT (id) DO NOTHING RETURNING id;

-- name: DeduplicateTwitterIds :many
INSERT INTO twitter(id)
SELECT unnest(@ids::text[])
ON CONFLICT (id) DO NOTHING RETURNING id;

-- name: InsertMangaDexIds :many
INSERT INTO mangadex(id)
SELECT unnest(@ids::text[])
ON CONFLICT (id) DO NOTHING
RETURNING id;

-- name: GetTwitterSinceIds :one
SELECT since_id FROM twitter
WHERE account_id = sqlc.arg('id')
ORDER BY since_id DESC NULLS LAST
LIMIT 1;

-- name: InsertTwitterIds :exec
INSERT INTO twitter (
    id,
    account_id,
    since_id
)
SELECT
    u.id,
    sqlc.arg('account_id'),
    sqlc.arg('since_id')
-- FIND DOCUMENTATION: https://questdb.com/docs/query/sql/unnest/
FROM unnest(sqlc.arg('ids')::text[]) AS u(id)
ON CONFLICT (id) DO UPDATE
SET since_id   = GREATEST(twitter.since_id, EXCLUDED.since_id),
    account_id = EXCLUDED.account_id;
