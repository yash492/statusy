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

## How to read the values (differences and choices)
- `status` in overview items is the latest update's status (maintenances: `scheduled`,
  `in_progress`, `verifying`, `completed`). A maintenance that is completed but whose `ends_at` is still
  ahead stays in `upcoming_maintenances`.
- Times carry the database's UTC offset, possibly with fractional seconds.
