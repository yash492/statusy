INSERT INTO incident_components (incident_id, component_id, recovered_at)
VALUES (@incident_id, @component_id, @recovered_at)
ON CONFLICT (incident_id, component_id) DO UPDATE
SET
  -- Keep the time a recovery was first seen, and drop it if the component is affected again.
  recovered_at = CASE
    WHEN EXCLUDED.recovered_at IS NOT NULL
    THEN COALESCE(incident_components.recovered_at, EXCLUDED.recovered_at)
  END,
  updated_at = NOW()
RETURNING id, incident_id, component_id, created_at, updated_at, deleted_at
