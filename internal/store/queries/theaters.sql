-- name: UpsertTheater :one
INSERT INTO theaters (id, fandango_id, name, chain_code, chain_name, address, city, state, zip_code, latitude, longitude, is_open, url)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(fandango_id) DO UPDATE SET
  name = excluded.name,
  chain_code = excluded.chain_code,
  chain_name = excluded.chain_name,
  address = CASE WHEN excluded.address = '' THEN theaters.address ELSE excluded.address END,
  city = CASE WHEN excluded.city = '' THEN theaters.city ELSE excluded.city END,
  state = CASE WHEN excluded.state = '' THEN theaters.state ELSE excluded.state END,
  zip_code = CASE WHEN excluded.zip_code = '' THEN theaters.zip_code ELSE excluded.zip_code END,
  latitude = excluded.latitude,
  longitude = excluded.longitude,
  is_open = excluded.is_open,
  url = CASE WHEN excluded.url = '' THEN theaters.url ELSE excluded.url END,
  updated_at = strftime('%Y-%m-%dT%H:%M:%fZ','now')
RETURNING id;

-- name: GetTheaterByFandangoID :one
SELECT id, fandango_id, name, chain_code, chain_name, address, city, state, zip_code, latitude, longitude, is_open, url, created_at, updated_at
FROM theaters WHERE fandango_id = ?;

-- name: ListTheaters :many
SELECT id, fandango_id, name, chain_code, chain_name, address, city, state, zip_code, latitude, longitude, is_open, url, created_at, updated_at
FROM theaters ORDER BY name;

-- name: CountTheaters :one
SELECT COUNT(*) FROM theaters;
