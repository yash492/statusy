# Status.io collector plan

Goal: parity with the Atlassian and incident.io collectors (components, incidents, scheduled maintenance).

## Findings

- Live Status.io pages found: `https://status.status.io` (page id `51f6f2088643809b7200000d`). Docker moved to incident.io, ~170 other candidate domains were not Status.io (BambooHR below is the exception).
- JSON API: `https://api.status.io/1.0/status/<page_id>` is public. It returns components (`status[]`), active incidents and active/upcoming maintenance. It has no resolved history. The per-incident endpoints need auth (403).
- History: `/pages/history/<page_id>` returns the whole history in one fetch (`?page=N` is ignored). It is the only keyless source of past incidents and maintenance.
- RSS: `https://status.io/pages/<page_id>/rss` exists but only holds ~10 items.
- Timestamps: a non-UTC page shows each time twice (local zone, then UTC after a `<br>`). The timeline header date has no UTC line on those pages.
- Component names in the history HTML have no IDs, they have to be resolved against the API.

- Second live page: `https://status.bamboohr.com` (page id `54f0de009d6f51e7140002b7`), 18 incidents and 2 maintenances in history, pages in MST/MDT. Found by fingerprinting ~100 candidate domains, it was the only hit besides Status.io itself.
- BambooHR confirms every time is followed by a UTC line (`... MDT<br>... UTC`), so parsing only the UTC line works for non-UTC pages.
- The time format is a per-page setting. Status.io's own and Docker's pages use 24-hour (`October 8, 2026 02:00 UTC`), BambooHR uses 12-hour without zero padding (`October 8, 2026 2:00AM UTC`). v1 used the 12-hour form too.
- Severity labels differ per page. BambooHR shows `Security Issue`, Status.io's docs and Docker's page use `Security Event`.

## Mapping

| Area | Source | Notes |
|---|---|---|
| Components | API `status[]` | All ungrouped, Status.io has no component groups. Locations (containers) are not tracked. |
| Incidents | History HTML | Update ids come from the message element id. Status comes from the INVESTIGATING/IDENTIFIED/MONITORING/RESOLVED label. Created-at is the first update. Impact is the worst severity seen, unset for Operational/Planned Maintenance. |
| Maintenance (active, upcoming) | API `maintenance` | The history page does not list them. Message state codes 100/200/300 map to scheduled/active/completed. |
| Maintenance (finished) | History HTML | Labels are all "UPDATE", so the state is derived: description is scheduled, later messages are active, the last one is completed. |
| Component ids on incidents | History names + API | Names split on `, `, longest known name wins since names can contain commas. |

## Design

- `statusio/`: shared types and helpers (`FetchComponentsHelper`, `FetchIncidentsHelper`, `FetchScheduledMaintenancesHelper`), like `atlassian/` and `incidentio/`.
- `statusio/<service>/`: one small provider per page (`pageID`, `statusPageUrl`), registered in `register_all.go`. First one is Status.io itself.
- HTML parsing with goquery. Only the UTC time line is parsed, zone abbreviations (IST, CST) are ambiguous. A layout change returns an error instead of an empty result.
- Maintenance update ids are positional (`<maintenance id>-<index>`) because the API has no message ids, so a maintenance keeps the same ids when it moves from the API to the history page.

## Timezones

- Only the line ending in `UTC` is parsed. Local zone abbreviations (PDT, MDT, IST, CST, BST) are ambiguous and are never parsed.
- A time with no UTC line is an error naming the text, not a guess. The timeline header date is the one place without a UTC line on non-UTC pages, it is not used.
- Optional fallback, not decided: a fixed-offset table for unambiguous abbreviations (PST, PDT, EST, EDT, MST, MDT, GMT, CET), still an error for ambiguous ones.

## Fixes needed from the BambooHR check

1. Time layout: try both `January 2, 2006 3:04PM` and `January 2, 2006 15:04`. Go's `3` accepts one or two digits. A failure on both stays an error. This applies to update times and to the maintenance schedule (including a schedule end that omits the date).
2. Severity: any label that is not Operational or Planned Maintenance counts as an impact. Known labels keep their rank from the map, unknown labels rank as the worst, so `Security Issue` is not silently dropped.
3. Add a BambooHR fixture (12-hour times, MST/MDT with UTC line, `Security Issue`, component names with parentheses) and a test for it. BambooHR is the best validation target because it has real history in a non-UTC zone.

## Known weak spots

- Maintenance state in history is inferred, not read.
- Positional maintenance update ids shift if a message is edited out.
- Active incidents are assumed to be on the history page, not tested (none were active).
- Only two live pages to validate against (Status.io, BambooHR), the PDT fixture comes from Docker's stale page.
- HTML scraping can break when the template changes. No JSON history endpoint exists.

## Steps

1. Apply the BambooHR fixes above.
2. Tests for the helpers against fixtures: UTC page, PDT page (24-hour), BambooHR (12-hour), API-only maintenance, component names containing commas.
3. Decide how customer pages are added (one provider file each).
4. Find more live Status.io customer pages to validate against (only two known so far).
