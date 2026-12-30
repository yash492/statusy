# API for the view screens (design/screens)

The UI is built against this. Reuse or extend existing queries and routes; add only what is listed.
JSON is snake_case, errors are `{code, message}`, times are RFC3339. Every route needs an entry in
`routePermissions`. An incident is *resolved* when its latest update has status `resolved`
(follow whatever the existing list query treats as resolved).

"Respecting the view" means: only the view's services, only those with the matching `monitor_*` flag,
and the same component / component-group filtering as `get_view_services_paginated.sql`.

## 1. New: `GET /api/views/{publicId}/overview` (`views:get`)

```
{ total_count, up_count, down_count,
  active_incidents: [{id, title, status, started_at, service: {id, name, slug}}],
  upcoming_maintenances: [{id, title, status, starts_at, ends_at, service: {id, name, slug}}] }
```

- Active incidents: unresolved, respecting the view, newest first, at most 100.
- Maintenances: `ends_at > now` and `starts_at < now + 14 days`, respecting the view, soonest `starts_at`
  first (so in-progress ones lead), at most 100.
- Counts cover all services in the view, with the same up/down rule as the view-services list.

## 2. Extend: `GET /api/views/{publicId}/view-services`

Add to each service: `uptime_90d: number` (percent 0-100, two decimals), `last_incident_id?: integer`,
`upcoming_maintenance_id?: integer`, `last_incident_started_at?: string`.

## 3. New: `GET /api/views/{publicId}/services/{serviceId}/status` (`views:get`)

```
{ service: {id, name, slug}, status: "up"|"down", uptime_90d,
  days: [{date: "YYYY-MM-DD", status: "up"|"down"|"no_data"}] }   // 90 entries, oldest first, UTC
```

- A day is `down` if any incident (respecting the view) was open during it.
- `no_data`: before the service's `created_at` AND before its earliest stored incident.
- Uptime = 100 * (1 - time with an open incident / time covered) over those 90 days; overlapping
  incidents count once. Same definition for `uptime_90d` in (2). 404 if the service is not in the view.

## How to read the values (differences and choices)
- `last_incident_id`, `last_incident_started_at` and `upcoming_maintenance_id` describe the same record as
  the existing `last_incident` / `upcoming_maintenance` titles, which **ignore the `monitor_*` flags**.
  So a service with monitoring off can be `up`, 100% uptime, and still carry these. Overview, status, days
  and uptime do respect the flags.
- Uptime is measured from 00:00 UTC of the first covered day (at most 89 days ago) to now.
- An incident starts at `provider_created_at`. One resolved exactly at midnight does not mark the new day.
- `status` in overview items is the latest update's status (maintenances: `scheduled`,
  `in_progress`, `verifying`, `completed`). A maintenance that is completed but whose `ends_at` is still
  ahead stays in `upcoming_maintenances`.
- Times carry the database's UTC offset, possibly with fractional seconds.
