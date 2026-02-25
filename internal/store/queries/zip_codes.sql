-- name: UpsertZipCode :exec
INSERT INTO zip_codes (zip_code, city, state, latitude, longitude)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(zip_code) DO UPDATE SET
  city = CASE WHEN excluded.city = '' THEN zip_codes.city ELSE excluded.city END,
  state = CASE WHEN excluded.state = '' THEN zip_codes.state ELSE excluded.state END,
  latitude = CASE WHEN excluded.latitude = 0 THEN zip_codes.latitude ELSE excluded.latitude END,
  longitude = CASE WHEN excluded.longitude = 0 THEN zip_codes.longitude ELSE excluded.longitude END,
  updated_at = strftime('%Y-%m-%dT%H:%M:%fZ','now');
