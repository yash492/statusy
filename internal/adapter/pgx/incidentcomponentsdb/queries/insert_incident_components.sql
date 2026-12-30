-- An insert that ends in ON CONFLICT still uses up an ID, and every scrape saves everything again.
-- So update first, and insert only what is new.
WITH updated AS (
  UPDATE incident_components
  SET
    -- Keep the time a recovery was first seen, and drop it if the component is affected again.
    recovered_at = CASE
      WHEN @recovered_at::timestamptz IS NOT NULL
      THEN COALESCE(recovered_at, @recovered_at::timestamptz)
    END,
    updated_at = NOW()
  WHERE incident_id = @incident_id::int AND component_id = @component_id::int
  RETURNING id, incident_id, component_id, created_at, updated_at, deleted_at
), inserted AS (
  INSERT INTO incident_components (incident_id, component_id, recovered_at)
  SELECT @incident_id::int, @component_id::int, @recovered_at::timestamptz
  WHERE NOT EXISTS (SELECT 1 FROM updated)
  ON CONFLICT (incident_id, component_id) DO UPDATE
  SET updated_at = NOW()
  RETURNING id, incident_id, component_id, created_at, updated_at, deleted_at
)
SELECT * FROM updated
UNION ALL
SELECT * FROM inserted;
