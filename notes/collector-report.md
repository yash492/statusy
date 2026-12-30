# Statusy collector test report

Tested 2026-12-30 at commit `0669299` (main), against a throwaway database. No collector code was changed.
The UI described here is the **old UI** at that commit; the new UI has no service or incident screens yet.

## Summary

- **All 244 registered providers were tested**: 206 Atlassian Statuspage, 37 incident.io, 1 AWS.
- **Parsing is sound for pages that respond properly.** Stored component sets matched each page's own summary, and the latest status matched for every Atlassian and incident.io incident and maintenance checked (about 15,200).
- **Repeated scrapes are clean.** Three identical scrapes gave the same row counts and queued no notifications.
- **15 providers do not work**, and all of them show as "Up" in the UI: six Datadog regions, New Relic (incidents only), npm, Onfido, n8n, PlanetScale, Brave, Elastic Email, SoFi and Robinhood.
- **The biggest risk is silence.** HTTP errors are never logged, and a provider with no data looks healthy.

| Result | Providers | Meaning |
|---|--:|---|
| OK | 198 | Data matches the page |
| OK* | 15 | Works, with a caveat in the notes |
| PARTIAL | 9 | Some current information is missing |
| WRONG | 2 | Shows the wrong state (AWS, Ledger) |
| CHECK | 2 | Works, but may not be the company you meant (Circle, Crisp) |
| STALE | 2 | Page responds but has published nothing for over two years |
| LIMITED | 1 | Atlassian's hub page, which has no components |
| FAIL | 15 | No useful data, or incidents never collected |

## Problems, most severe first

### Critical

**1. HTTP failures are silent and look healthy.**
- Evidence: I made GitHub return 500, 403, 404, 429, an HTML page and unrelated JSON. Each gave no error, no log line and no data. Only truncated JSON was logged. Live, the six Datadog regions return 403 on every request and show "Up / No recent incidents".
- Cause: every collector checks only `err`. Resty does not treat an HTTP error status as an error, and it skips parsing when the response is not JSON.

**2. One provider that stops responding blocks all of them.**
- Evidence: with one GitHub request never answering, a three-provider scrape was still blocked after 20 s (when I stopped it) and had saved nothing.
- Cause: the HTTP client has no overall timeout (`client.Timeout()` is 0) in `internal/applications/scrapper.go`. `Execute` waits for every provider before saving anything, and the next cycle cannot start until it finishes.

**3. A provider that recovers after a failed first scrape floods notifications with old history.**
- Evidence, live: 166 providers failed the startup scrape because of a local network problem on the test machine (see "Test conditions"). When they recovered 15 minutes later, 35,972 updates were queued. 22,412 of the 22,748 incident updates were more than a week old, the oldest from 2015. A controlled GitHub test queued 453. Nothing was sent, because no notification channel was configured.
- Cause: only the startup scrape skips the queue. Any row that is new to the database counts as news afterwards, whatever its age.

**4. Incident titles are not escaped in the old UI.**
- Evidence: markup in a title is treated as HTML on the events page. A real Zuora title that contains a web address in angle brackets displays with the address missing.
- Cause: `IncidentsTable.svelte` and `ScheduledMaintenancesTable.svelte` insert the title as raw HTML. Titles come from third parties and should be shown as text.

### High

**5. New Relic incidents are never collected.** `ScrapIncidents` in `atlassian/newrelic/newrelic.go` requests `scheduledMaintenanceUrl`. The correct URL returns 50 incidents. No other package has this mistake.

**6. Long-running incidents disappear, or stay open for ever.**
- Evidence: six open incidents on five pages are missing (Cloudflare, Elastic, Ledger ×2, Scaleway, Twilio). Ledger shows "Up" while its page shows two open incidents. In a simulation, an open incident that left the list stayed unresolved in Statusy.
- Cause: `incidents.json` returns only the newest 50. Older open incidents appear in `summary.json` and `incidents/unresolved.json`, which are not read.

**7. AWS shows four finished incidents as ongoing.**
- Evidence: AWS lists 2 open issues; Statusy has 6. The extra four are titled `[RESOLVED]` by AWS (API Gateway us-west-2, EC2 us-east-1, and two for sa-east-1 connectivity), but their only or last log entry never reaches status 0. Statusy also strips the `[RESOLVED]` prefix, which hides the clue.
- Cause: this is the rule written in `AGENTS.md` (use the last log entry, not the prefix). Real data contradicts it. AWS's `currentevents` feed listed exactly the two open events.

**8. Eight providers point at a dead or wrong page.**

| Provider | Problem | Working page found |
|---|---|---|
| npm | Different page with 2 components | `status.npmjs.org` |
| Onfido | API redirects to Atlassian marketing | `status.onfido.com` (now Entrust IDV) |
| PlanetScale | Abandoned 2023 | `www.planetscalestatus.com` |
| Brave | Abandoned Feb 2024 | `status.brave.app` (Better Stack, needs a new collector type) |
| Elastic Email | Abandoned 2021 | `status.elasticemail.com` (not Statuspage) |
| n8n | Empty since 2021 | `status.n8n.cloud` (not Statuspage) |
| SoFi | `status.sofi.com` leads to an "inactive" page | none found |
| Robinhood | Page says it has been retired | none |

**9. The six Datadog regions need a new source.** Their pages work in a browser, but `/api/v2/*` returns 403. Datadog has moved to its own status site. There is also no collector for Datadog's main US1 region.

**10. One bad row stops saving for every provider.**
- Evidence: a NUL character in one GitHub update made the save fail for GitHub, Twilio and OpenAI together. No updates or maintenances were stored for any of them. (Simulated; no live page did this.)
- Cause: all providers are saved in one batch, and the first error ends the cycle.

### Medium

**11. Provider corrections are ignored.** After I changed the source data, Statusy kept the old maintenance window, the old update text and the old component group. Components removed by the provider are never removed. The upsert SQL updates only names, titles, links and impact.

**12. "Down" does not mean the same as on the provider's page.** Any unresolved incident means Down. Nine providers were Down while their page said all systems operational, including Akamai (a security advisory) and Hootsuite (help-centre translations). In the other direction, Bitpanda and Imgur show Up while their pages report a component outage with no incident, because component status is not collected.

**13. Impact is not standardised.** The database holds 12 different values across provider types (`minor`, `partial_outage`, `disrupted`, ...). All 42 incident.io maintenances have no impact, because `under_maintenance` is not recognised.

**14. Census (Fivetran) component groups have no names.** All 14 show as blank rows in the component picker. The redirected feed refers to groups that it does not define.

**15. Some AWS incidents lose affected components.** Fourteen impacted-service links are dropped because the service is not in `services.json` under that key (for example `apigateway` in the CloudFront incident).

**16. Backdated updates have the wrong time.** 1,350 incident updates and 208 maintenance updates differ by more than 5 minutes from the time shown on the page. The collector uses `created_at`; the page shows `display_at`. The order changes in 6 incidents.

### Low

- `/api/statuspages` returns an empty `url` for all 244 services. `list_statuspage.go` drops the field.
- The Atom and RSS feed endpoints return 200 with an empty body.
- "No recent incidents" really means "no open incidents"; it appears on services with incidents that day.
- In the events table, "investigating" is yellow while "identified" and "monitoring" are red.
- Maintenances are sorted by announcement date, so upcoming ones are mixed with completed ones.
- `[Resolved]` in mixed case is not stripped from AWS titles.
- Preset lists one scheduled maintenance (dated April 2026) that its incidents feed omits.

## What was checked

| Area | Result |
|---|---|
| Fetching | 244 of 244 reached; second live cycle had no request errors (HTTP error statuses are not logged, see problem 1) |
| Volume | 19,197 components, 1,302 groups, 10,005 incidents, 33,719 updates, 5,280 maintenances, 20,390 maintenance updates |
| Status mapping | No unknown status values; latest status matched the page for all Atlassian and incident.io entries checked |
| Duplicates | None, within or across providers |
| Repeated scrapes | Identical counts over three cached runs; no duplicate incidents after two live cycles |
| Speed | 137 s for a full live cycle, against the default 5-minute interval |
| API lists | Incident and maintenance totals matched the collected data for every provider |
| UI against provider pages | 231 of the 236 providers with a readable summary agreed on open incidents and component problems; the other five are Ledger, Bitpanda, Imgur, MoonPay and Sinch. Current maintenance agreed for all but Preset |

## How it looks in the old UI

- The view list, search, paging, service events, maintenance tab and component picker all worked with all 244 services loaded.
- The AWS picker handles 5,980 components, grouped by region, without trouble.
- Providers with no data look the same as healthy ones (problem 1).
- Impact, update text and affected components are collected but not shown anywhere. Rows link out to the provider.

## What the new designs need that the data cannot supply

| Design element | Gap |
|---|---|
| Uptime 90d and the daily bar | No component status or history is stored. Estimating it from incidents fails for 12 busy providers whose 50 newest incidents cover less than 90 days (Mercado covers one week). |
| "Up" with amber text for minor incidents | Needs one impact scale. Today any open incident means Down; 17 open incidents were minor and 7 had impact "none". |
| Impact label (e.g. "Major") | 12 raw values, and none for incident.io maintenances |
| Incident duration | No start or resolved time is stored. It can be worked out from updates, with the errors in problem 16. |
| Affected components "by region" | Only AWS groups are consistently regions. 1,929 incidents (19%) and 856 maintenances (16%) list no components. |
| Maintenance "Expected impact" text | No provider field for this is collected |
| Maintenance progress | Wrong after a reschedule (problem 11) |
| "Synced 32s ago" | No last-success time per provider. The default scrape interval is 5 minutes, while the design says updates every 30 s. |
| Update text | 706 updates contain HTML, which needs safe rendering |
| Service picker examples | Google Cloud and Microsoft Azure have no collector |

The incident and maintenance detail pages also need new API endpoints; the current lists return only title, status, times and link.

## What I could not test

- **Visual comparison of every page.** Only AWS, Ledger, Datadog EU and Cursor were compared by eye. The rest were compared with the page's own summary API, which is the same vendor's data.
- **AWS history.** Only open events were checked against AWS's own dashboard and feed.
- **Live status changes.** No incident was followed from start to finish; changes were simulated.
- **Cursor maintenances.** The endpoint returned 403 from Cloudflare to scripts, and might behave differently from another network.
- **Real notification delivery**, by instruction. Only the queue was checked.
- **`internal/command` test**, by instruction. The other collector and status tests passed.
- **Whether Velocity and Telekom are the intended companies.** Neither page links to an official domain.

## Test conditions

- During the first live cycle the test machine ran out of local network ports. That caused 497 request failures across 166 providers. They were **not** provider faults and are not counted as such.
- Squarespace's maintenance request timed out once and worked on retry, so the table shows 0 maintenances for it. The page has 37.
- UI checks used the real server and UI with the cached data, without the scraper running.

## Results by provider

"Old UI" is the status shown in the view. Atlassian feeds return at most 50 incidents and 50 maintenances, so 50 usually means "more exist".

| Provider | Type | Groups | Components | Incidents | Inc. updates | Maint. | Maint. updates | Old UI | Result | Notes |
|---|---|--:|--:|--:|--:|--:|--:|---|---|---|
| 1password | atlassian | 4 | 84 | 50 | 213 | 50 | 245 | up | OK |  |
| acquia | atlassian | 2 | 46 | 50 | 363 | 6 | 31 | down | OK* | 3 incidents reference a component the page no longer lists |
| affirm | atlassian | 15 | 45 | 50 | 234 | 50 | 191 | up | OK |  |
| afterpay | incidentio | 0 | 7 | 2 | 4 | 0 | 0 | up | OK |  |
| airbrake | atlassian | 0 | 8 | 50 | 135 | 5 | 18 | up | OK |  |
| aircall | atlassian | 9 | 43 | 50 | 199 | 50 | 155 | up | OK |  |
| airtable | atlassian | 0 | 1 | 50 | 168 | 7 | 29 | up | OK |  |
| aiven | incidentio | 0 | 2 | 11 | 38 | 0 | 0 | up | OK |  |
| akamai | atlassian | 6 | 46 | 50 | 222 | 0 | 0 | down | OK* | shown Down for an open incident with impact "none" |
| alchemy | atlassian | 0 | 84 | 50 | 121 | 50 | 159 | up | OK |  |
| amplitude | atlassian | 4 | 25 | 50 | 172 | 50 | 222 | up | OK |  |
| apache | atlassian | 2 | 24 | 50 | 163 | 50 | 179 | up | OK |  |
| asana | atlassian | 5 | 35 | 50 | 194 | 24 | 95 | up | OK |  |
| ashby | atlassian | 6 | 31 | 50 | 154 | 38 | 163 | down | OK |  |
| assemblyai | atlassian | 2 | 10 | 50 | 181 | 7 | 35 | up | OK |  |
| atlan | incidentio | 1 | 4 | 4 | 15 | 0 | 0 | up | OK |  |
| atlassian | atlassian | 0 | 0 | 34 | 109 | 7 | 25 | up | LIMITED | hub page with no components; products have their own pages |
| aws | aws | 38 | 5980 | 31 | 190 | 0 | 0 | down | WRONG | 6 incidents open vs 2 on the AWS page; 14 impacted-service links dropped |
| bitbucket | atlassian | 0 | 13 | 50 | 229 | 50 | 234 | up | OK |  |
| bitgo | atlassian | 3 | 63 | 50 | 145 | 50 | 205 | down | OK |  |
| bitpanda | atlassian | 12 | 431 | 50 | 116 | 50 | 201 | up | PARTIAL | component outage without an incident is not captured; shown Up |
| bitrise | atlassian | 3 | 29 | 50 | 201 | 45 | 189 | up | OK |  |
| bitso | atlassian | 8 | 96 | 50 | 144 | 50 | 183 | up | OK |  |
| blackboard | atlassian | 6 | 61 | 50 | 244 | 50 | 199 | down | OK |  |
| blockchain | incidentio | 5 | 44 | 1 | 2 | 1 | 3 | up | OK |  |
| boomi | atlassian | 20 | 121 | 50 | 235 | 50 | 225 | up | OK |  |
| box | atlassian | 8 | 85 | 50 | 252 | 41 | 141 | up | OK |  |
| brave | atlassian | 0 | 6 | 4 | 10 | 0 | 0 | up | FAIL | abandoned page (Feb 2024). status.brave.com now goes to status.brave.app |
| brex | atlassian | 0 | 13 | 50 | 142 | 1 | 5 | up | OK |  |
| browserstack | atlassian | 6 | 30 | 50 | 98 | 8 | 33 | up | OK |  |
| bubble | incidentio | 6 | 30 | 10 | 37 | 1 | 3 | up | OK |  |
| buffer | incidentio | 3 | 19 | 15 | 48 | 0 | 0 | down | OK |  |
| buildkite | atlassian | 7 | 32 | 50 | 163 | 39 | 212 | up | OK |  |
| calendly | incidentio | 3 | 17 | 1 | 6 | 1 | 4 | up | OK |  |
| calm | atlassian | 0 | 5 | 50 | 103 | 14 | 52 | up | OK |  |
| canva | atlassian | 5 | 35 | 50 | 155 | 1 | 4 | up | OK |  |
| cashapp | atlassian | 0 | 19 | 50 | 133 | 0 | 0 | up | OK |  |
| census | atlassian | 14 | 799 | 25 | 98 | 0 | 0 | up | PARTIAL | redirects to Fivetran; 14 component groups have no name; maintenance endpoint 404 |
| chime | atlassian | 1 | 22 | 39 | 112 | 0 | 0 | up | OK |  |
| circle | atlassian | 0 | 3 | 50 | 189 | 9 | 41 | up | CHECK | this is CircleBot (status.circlebot.xyz), listed only as "Circle" |
| circleci | atlassian | 2 | 40 | 50 | 265 | 50 | 203 | up | OK |  |
| claude | atlassian | 1 | 9 | 50 | 174 | 2 | 8 | up | OK |  |
| clerk | incidentio | 8 | 18 | 8 | 28 | 0 | 0 | up | OK |  |
| clickup | incidentio | 0 | 22 | 0 | 0 | 0 | 0 | up | OK |  |
| close | atlassian | 3 | 20 | 50 | 198 | 50 | 233 | up | OK |  |
| cloudflare | atlassian | 8 | 481 | 50 | 117 | 50 | 176 | down | PARTIAL | 1 older open incident missing (50-item limit) |
| cloudinary | atlassian | 6 | 41 | 50 | 147 | 7 | 21 | up | OK |  |
| cloudways | atlassian | 2 | 15 | 50 | 144 | 50 | 193 | up | OK |  |
| clover | atlassian | 7 | 94 | 50 | 155 | 49 | 182 | up | OK |  |
| cockroachdb | atlassian | 4 | 15 | 50 | 154 | 13 | 44 | up | OK |  |
| cohere | incidentio | 2 | 32 | 0 | 0 | 0 | 0 | up | OK |  |
| coinbase | atlassian | 5 | 170 | 50 | 156 | 50 | 192 | down | OK* | shown Down for an open incident with impact "none" |
| confluent | atlassian | 0 | 1 | 50 | 213 | 13 | 53 | down | OK |  |
| contentsquare | atlassian | 0 | 20 | 50 | 127 | 0 | 0 | up | OK |  |
| copper | atlassian | 0 | 15 | 50 | 139 | 50 | 195 | up | OK |  |
| courier | atlassian | 0 | 5 | 50 | 186 | 0 | 0 | up | OK |  |
| coursera | atlassian | 1 | 1 | 50 | 92 | 0 | 0 | up | OK |  |
| crisp | atlassian | 3 | 41 | 39 | 132 | 2 | 8 | up | CHECK | this is gocrisp.com (retail data), not the crisp.chat messaging product |
| criteo | atlassian | 4 | 38 | 50 | 134 | 7 | 29 | up | OK |  |
| cursor | atlassian | 0 | 11 | 50 | 135 | 0 | 0 | up | PARTIAL | redirects to status.x.ai; maintenance endpoint 403 (blocked) |
| dailymotion | atlassian | 5 | 15 | 45 | 165 | 0 | 0 | up | OK |  |
| datadog-ap1 | atlassian | 0 | 0 | 0 | 0 | 0 | 0 | up | FAIL | every endpoint returns 403; no data, shown Up; real page works |
| datadog-ap2 | atlassian | 0 | 0 | 0 | 0 | 0 | 0 | up | FAIL | every endpoint returns 403; no data, shown Up; real page works |
| datadog-eu | atlassian | 0 | 0 | 0 | 0 | 0 | 0 | up | FAIL | every endpoint returns 403; no data, shown Up; real page works |
| datadog-gov | atlassian | 0 | 0 | 0 | 0 | 0 | 0 | up | FAIL | every endpoint returns 403; no data, shown Up; real page works |
| datadog-us3 | atlassian | 0 | 0 | 0 | 0 | 0 | 0 | up | FAIL | every endpoint returns 403; no data, shown Up; real page works |
| datadog-us5 | atlassian | 0 | 0 | 0 | 0 | 0 | 0 | up | FAIL | every endpoint returns 403; no data, shown Up; real page works |
| dbt | incidentio | 0 | 135 | 32 | 109 | 1 | 3 | up | OK |  |
| digicert | atlassian | 11 | 95 | 50 | 161 | 50 | 139 | down | OK* | shown Down while page banner says all operational (incident is open) |
| digitalocean | atlassian | 20 | 277 | 50 | 164 | 50 | 203 | up | OK |  |
| discord | atlassian | 3 | 32 | 50 | 170 | 6 | 20 | up | OK |  |
| docker | incidentio | 4 | 21 | 5 | 16 | 2 | 7 | up | OK |  |
| dropbox | atlassian | 0 | 11 | 50 | 122 | 50 | 154 | up | OK |  |
| duolingo | atlassian | 0 | 3 | 50 | 112 | 9 | 34 | up | OK |  |
| elastic | atlassian | 91 | 555 | 50 | 184 | 50 | 202 | down | PARTIAL | 1 older open incident missing (50-item limit) |
| elasticemail | atlassian | 0 | 4 | 0 | 0 | 0 | 0 | up | FAIL | empty old page (2021). Live page: status.elasticemail.com |
| elevenlabs | incidentio | 4 | 14 | 24 | 84 | 0 | 0 | up | OK |  |
| epic | atlassian | 13 | 79 | 50 | 112 | 50 | 195 | up | OK |  |
| etsy | incidentio | 0 | 1 | 4 | 12 | 0 | 0 | up | OK |  |
| expo | atlassian | 2 | 35 | 50 | 140 | 27 | 102 | up | OK |  |
| factorial | atlassian | 4 | 10 | 50 | 126 | 17 | 65 | up | OK |  |
| figma | atlassian | 0 | 17 | 50 | 149 | 21 | 79 | up | OK |  |
| fin | incidentio | 4 | 17 | 7 | 22 | 0 | 0 | up | OK |  |
| fireworksai | incidentio | 1 | 31 | 188 | 387 | 1 | 3 | up | OK |  |
| flickr | atlassian | 0 | 13 | 50 | 161 | 1 | 15 | up | OK |  |
| flyio | incidentio | 5 | 53 | 40 | 135 | 6 | 18 | up | OK |  |
| frontegg | atlassian | 5 | 15 | 50 | 184 | 50 | 171 | up | OK |  |
| gandi | atlassian | 5 | 30 | 50 | 173 | 50 | 134 | down | OK |  |
| gemini | atlassian | 1 | 152 | 50 | 125 | 50 | 189 | up | OK |  |
| ghost | incidentio | 0 | 7 | 4 | 13 | 0 | 0 | up | OK |  |
| giphy | atlassian | 2 | 9 | 12 | 40 | 6 | 36 | up | OK |  |
| github | atlassian | 0 | 12 | 50 | 326 | 34 | 127 | up | OK |  |
| godaddy | atlassian | 14 | 71 | 50 | 109 | 1 | 3 | up | OK |  |
| grafana | atlassian | 15 | 581 | 50 | 185 | 50 | 166 | up | OK |  |
| grammarly | atlassian | 0 | 25 | 50 | 164 | 1 | 3 | up | OK |  |
| greenhouse | atlassian | 8 | 111 | 50 | 162 | 50 | 209 | up | OK |  |
| gusto | atlassian | 2 | 36 | 50 | 152 | 12 | 44 | up | OK |  |
| harness | atlassian | 15 | 207 | 50 | 251 | 50 | 205 | up | OK |  |
| hashicorp | incidentio | 4 | 62 | 23 | 98 | 5 | 16 | down | OK |  |
| heap | atlassian | 3 | 28 | 50 | 168 | 50 | 211 | up | OK |  |
| hex | atlassian | 0 | 5 | 50 | 162 | 38 | 133 | up | OK |  |
| highnote | atlassian | 1 | 7 | 38 | 81 | 1 | 6 | up | OK |  |
| hightouch | atlassian | 7 | 33 | 50 | 116 | 6 | 21 | up | OK |  |
| honeycomb | atlassian | 0 | 15 | 50 | 177 | 9 | 44 | up | OK |  |
| hootsuite | atlassian | 0 | 4 | 50 | 116 | 26 | 100 | down | OK* | shown Down while page banner says all operational (incident is open) |
| hopper | atlassian | 0 | 2 | 47 | 146 | 0 | 0 | up | OK |  |
| hubspot | atlassian | 0 | 11 | 50 | 159 | 7 | 28 | up | OK |  |
| hypixel | atlassian | 2 | 36 | 50 | 142 | 50 | 217 | up | OK |  |
| imgix | atlassian | 3 | 85 | 50 | 156 | 24 | 85 | up | OK |  |
| imgur | atlassian | 1 | 31 | 50 | 175 | 4 | 15 | up | PARTIAL | component outage without an incident is not captured; shown Up |
| incidentio | incidentio | 3 | 42 | 7 | 26 | 0 | 0 | up | OK |  |
| instructure | atlassian | 6 | 31 | 50 | 207 | 0 | 0 | up | OK |  |
| iterable | atlassian | 68 | 488 | 50 | 218 | 28 | 115 | up | OK |  |
| jfrog | atlassian | 41 | 412 | 50 | 150 | 50 | 177 | up | OK |  |
| jira | atlassian | 0 | 12 | 50 | 256 | 23 | 82 | up | OK |  |
| khan | atlassian | 4 | 20 | 50 | 129 | 0 | 0 | up | OK |  |
| kinsta | atlassian | 0 | 58 | 50 | 255 | 50 | 198 | up | OK |  |
| klarna | atlassian | 14 | 39 | 50 | 167 | 50 | 189 | up | OK |  |
| klaviyo | atlassian | 10 | 40 | 50 | 217 | 50 | 206 | up | OK |  |
| knock | incidentio | 0 | 11 | 6 | 26 | 0 | 0 | up | OK |  |
| kong | atlassian | 0 | 3 | 50 | 170 | 20 | 82 | up | OK |  |
| kraken | atlassian | 0 | 7 | 45 | 140 | 11 | 47 | up | OK |  |
| lattice | atlassian | 0 | 2 | 50 | 130 | 26 | 92 | up | OK |  |
| launchdarkly | atlassian | 12 | 39 | 50 | 168 | 50 | 145 | up | OK |  |
| ledger | atlassian | 4 | 105 | 50 | 104 | 33 | 115 | up | WRONG | shown Up; page has 2 open incidents older than the newest 50 |
| lever | atlassian | 8 | 34 | 50 | 190 | 50 | 204 | up | OK |  |
| lightspeed | atlassian | 13 | 87 | 50 | 162 | 50 | 172 | down | OK |  |
| linear | incidentio | 0 | 6 | 12 | 28 | 0 | 0 | up | OK |  |
| linkedin | atlassian | 0 | 0 | 50 | 125 | 2 | 6 | up | OK* | page publishes no components |
| linode | atlassian | 9 | 243 | 50 | 205 | 50 | 194 | down | OK* | shown Down for an open incident with impact "none" |
| lithic | atlassian | 0 | 6 | 50 | 127 | 8 | 29 | up | OK |  |
| livechat | atlassian | 1 | 6 | 50 | 217 | 50 | 199 | up | OK |  |
| loops | atlassian | 1 | 8 | 15 | 60 | 5 | 21 | up | OK |  |
| mailersend | incidentio | 2 | 10 | 1 | 1 | 1 | 3 | up | OK |  |
| mailgun | atlassian | 3 | 11 | 50 | 254 | 13 | 75 | up | OK |  |
| matillion | atlassian | 4 | 29 | 50 | 162 | 23 | 97 | up | OK |  |
| medium | atlassian | 0 | 0 | 50 | 107 | 0 | 0 | up | OK* | page publishes no components, last incident Aug 2025; a different page exists at status.medium.com |
| meraki | atlassian | 7 | 53 | 50 | 177 | 1 | 7 | up | OK |  |
| mercado | atlassian | 6 | 42 | 50 | 100 | 17 | 55 | up | OK |  |
| mercari | atlassian | 0 | 10 | 50 | 118 | 29 | 107 | up | OK |  |
| mercury | incidentio | 0 | 11 | 11 | 44 | 2 | 7 | up | OK |  |
| metabase | atlassian | 0 | 2 | 22 | 48 | 1 | 4 | up | OK |  |
| miro | incidentio | 0 | 6 | 0 | 0 | 1 | 4 | up | OK |  |
| monday | atlassian | 4 | 70 | 50 | 182 | 50 | 194 | up | OK |  |
| mongodb | atlassian | 0 | 10 | 50 | 184 | 44 | 173 | down | OK* | shown Down while page banner says all operational (incident is open) |
| moonpay | atlassian | 5 | 201 | 50 | 153 | 50 | 187 | up | OK* | components under maintenance not captured |
| mozilla | atlassian | 23 | 238 | 50 | 51 | 50 | 193 | up | OK |  |
| mux | atlassian | 0 | 8 | 50 | 206 | 23 | 99 | up | OK |  |
| myfitnesspal | atlassian | 0 | 5 | 50 | 168 | 4 | 18 | up | OK |  |
| n8n | atlassian | 0 | 0 | 0 | 0 | 0 | 0 | up | FAIL | abandoned empty page (last touched 2021). Live page: status.n8n.cloud |
| namely | atlassian | 0 | 1 | 50 | 145 | 50 | 154 | up | OK |  |
| netlify | atlassian | 1 | 42 | 50 | 151 | 12 | 43 | up | OK |  |
| newrelic | atlassian | 9 | 106 | 0 | 0 | 45 | 191 | up | FAIL | incidents never collected (wrong URL constant) |
| ngrok | atlassian | 2 | 22 | 50 | 174 | 2 | 8 | up | OK |  |
| notion | incidentio | 3 | 19 | 24 | 58 | 0 | 0 | up | OK |  |
| npm | atlassian | 0 | 2 | 0 | 0 | 0 | 0 | up | FAIL | wrong page: npm.statuspage.io is a 2-component page; the real one is status.npmjs.org (6 components, different page ID) |
| octopus | atlassian | 0 | 6 | 50 | 179 | 6 | 29 | up | OK |  |
| olark | atlassian | 0 | 25 | 50 | 219 | 50 | 184 | up | OK |  |
| onesignal | incidentio | 1 | 10 | 4 | 10 | 1 | 3 | up | OK |  |
| onfido | atlassian | 0 | 0 | 0 | 0 | 0 | 0 | up | FAIL | API redirects to Atlassian marketing page; no data, shown Up. Live page: status.onfido.com (Entrust IDV) |
| openai | incidentio | 5 | 36 | 91 | 306 | 0 | 0 | up | OK |  |
| oura | atlassian | 0 | 3 | 7 | 18 | 4 | 16 | up | OK |  |
| pantheon | atlassian | 0 | 16 | 50 | 305 | 50 | 207 | up | OK |  |
| patreon | atlassian | 5 | 19 | 50 | 114 | 16 | 66 | up | OK |  |
| paxos | atlassian | 4 | 34 | 50 | 167 | 50 | 203 | up | OK |  |
| perplexity | incidentio | 0 | 4 | 3 | 15 | 1 | 2 | up | OK |  |
| personio | atlassian | 4 | 28 | 50 | 169 | 50 | 150 | up | OK |  |
| pinecone | atlassian | 2 | 26 | 50 | 150 | 5 | 15 | up | OK |  |
| ping | atlassian | 17 | 166 | 50 | 188 | 50 | 210 | up | OK |  |
| pinterest2 | atlassian | 7 | 34 | 50 | 135 | 0 | 0 | up | OK |  |
| plaid | incidentio | 0 | 4 | 15 | 38 | 3 | 9 | up | OK |  |
| planetscale | atlassian | 1 | 11 | 49 | 144 | 0 | 0 | up | FAIL | abandoned page (2023). Live page: www.planetscalestatus.com |
| pleo | incidentio | 2 | 34 | 7 | 26 | 1 | 3 | down | OK |  |
| plivo | atlassian | 6 | 46 | 50 | 125 | 50 | 194 | up | OK |  |
| poshmark | atlassian | 4 | 12 | 50 | 123 | 0 | 0 | up | OK |  |
| postman | atlassian | 2 | 31 | 50 | 181 | 50 | 256 | up | OK |  |
| preset | incidentio | 0 | 6 | 2 | 4 | 0 | 0 | up | PARTIAL | page lists a scheduled maintenance that the incidents feed omits |
| productboard | atlassian | 1 | 16 | 50 | 163 | 31 | 138 | up | OK |  |
| pubnub | atlassian | 4 | 22 | 50 | 217 | 8 | 37 | up | OK |  |
| pulumi | atlassian | 1 | 18 | 50 | 155 | 5 | 27 | up | OK |  |
| pusher | atlassian | 0 | 11 | 50 | 166 | 35 | 144 | up | OK |  |
| quicknode | atlassian | 78 | 151 | 50 | 157 | 50 | 122 | up | OK |  |
| reddit | atlassian | 1 | 9 | 50 | 179 | 42 | 148 | up | OK |  |
| render | atlassian | 5 | 57 | 50 | 185 | 35 | 141 | up | OK |  |
| resend | incidentio | 1 | 14 | 6 | 15 | 0 | 0 | up | OK |  |
| retool | atlassian | 0 | 14 | 50 | 176 | 43 | 175 | up | OK |  |
| ring | atlassian | 3 | 17 | 50 | 133 | 4 | 17 | up | OK |  |
| rippling | atlassian | 8 | 20 | 50 | 141 | 2 | 8 | down | OK* | shown Down while page banner says all operational (incident is open) |
| robinhood | atlassian | 0 | 0 | 50 | 124 | 11 | 38 | up | FAIL | page says "Our status page has been retired"; last incident 2022 |
| rollbar | incidentio | 3 | 12 | 3 | 10 | 4 | 12 | up | OK |  |
| rudderstack | atlassian | 3 | 16 | 50 | 145 | 20 | 78 | up | OK |  |
| sailpoint | atlassian | 27 | 216 | 50 | 201 | 50 | 196 | up | OK |  |
| saucelabs | atlassian | 19 | 61 | 50 | 146 | 50 | 162 | up | OK |  |
| scaleway | atlassian | 6 | 74 | 50 | 137 | 50 | 205 | down | PARTIAL | 1 older open incident missing (50-item limit) |
| segment | atlassian | 16 | 36 | 50 | 159 | 50 | 207 | up | OK |  |
| semaphore | atlassian | 1 | 7 | 50 | 289 | 49 | 189 | up | OK |  |
| sentry | atlassian | 6 | 41 | 50 | 247 | 50 | 187 | up | OK |  |
| sezzle | atlassian | 0 | 4 | 50 | 191 | 11 | 34 | up | OK |  |
| sift | atlassian | 0 | 7 | 40 | 159 | 0 | 0 | up | OK |  |
| sigma | atlassian | 3 | 13 | 50 | 183 | 1 | 4 | up | OK |  |
| signalfx | atlassian | 9 | 56 | 50 | 226 | 29 | 114 | up | OK |  |
| signifyd | atlassian | 4 | 13 | 50 | 103 | 7 | 23 | up | OK |  |
| sinch | atlassian | 19 | 163 | 50 | 177 | 50 | 145 | up | OK* | components under maintenance not captured |
| sisense | atlassian | 0 | 4 | 50 | 182 | 39 | 174 | down | OK |  |
| smartcar | atlassian | 0 | 3 | 50 | 147 | 9 | 36 | up | OK |  |
| smartlook | atlassian | 1 | 15 | 50 | 122 | 0 | 0 | up | OK |  |
| smartsheet | atlassian | 13 | 68 | 50 | 300 | 50 | 212 | up | OK |  |
| smtp2go | atlassian | 0 | 5 | 50 | 143 | 10 | 35 | up | OK |  |
| snowflake | atlassian | 54 | 688 | 50 | 296 | 45 | 144 | up | OK |  |
| snyk | atlassian | 6 | 38 | 50 | 156 | 38 | 222 | up | OK |  |
| sofi | atlassian | 0 | 4 | 0 | 0 | 0 | 0 | up | FAIL | old page; status.sofi.com now redirects to an "inactive" page |
| solarwinds-observability | atlassian | 0 | 12 | 50 | 237 | 50 | 195 | up | OK |  |
| sonos | atlassian | 0 | 127 | 50 | 123 | 25 | 90 | up | OK |  |
| sproutsocial | atlassian | 0 | 2 | 50 | 137 | 15 | 50 | down | OK |  |
| squarespace | atlassian | 0 | 13 | 50 | 201 | 0 | 0 | up | OK* | maintenance request timed out at 25 s once; fine on retry |
| stitch | atlassian | 0 | 11 | 50 | 162 | 49 | 180 | up | OK |  |
| strava | atlassian | 0 | 6 | 50 | 152 | 50 | 164 | up | OK |  |
| stream | atlassian | 5 | 33 | 50 | 112 | 15 | 56 | up | OK |  |
| sumologic | atlassian | 11 | 218 | 50 | 159 | 9 | 27 | up | OK |  |
| sumsub | atlassian | 3 | 10 | 50 | 135 | 0 | 0 | down | OK* | shown Down while page banner says all operational (incident is open) |
| supabase | incidentio | 11 | 189 | 49 | 191 | 7 | 15 | up | OK |  |
| sync | atlassian | 2 | 10 | 50 | 181 | 50 | 190 | up | OK |  |
| tailscale | incidentio | 1 | 18 | 14 | 43 | 1 | 3 | up | OK |  |
| telekom | atlassian | 2 | 4 | 1 | 5 | 0 | 0 | up | STALE | nothing published since Sep 2024 |
| travisci | atlassian | 3 | 22 | 50 | 162 | 50 | 239 | up | OK |  |
| tray | atlassian | 5 | 21 | 50 | 131 | 50 | 239 | up | OK |  |
| trello | atlassian | 0 | 5 | 50 | 231 | 21 | 77 | up | OK |  |
| twilio | atlassian | 28 | 232 | 50 | 339 | 50 | 159 | down | PARTIAL | 1 older open incident missing (50-item limit) |
| typeform | atlassian | 9 | 27 | 50 | 163 | 50 | 172 | up | OK |  |
| udemy | atlassian | 0 | 2 | 50 | 164 | 5 | 21 | down | OK |  |
| upstash | atlassian | 4 | 32 | 50 | 139 | 4 | 17 | up | OK |  |
| velocity | atlassian | 0 | 3 | 3 | 6 | 1 | 4 | up | STALE | nothing published since Feb 2023 |
| vercel | atlassian | 8 | 59 | 50 | 161 | 1 | 3 | up | OK |  |
| vimeo | atlassian | 0 | 16 | 50 | 215 | 22 | 85 | up | OK |  |
| wasabi | atlassian | 0 | 28 | 50 | 177 | 50 | 199 | up | OK |  |
| whoop | atlassian | 2 | 13 | 50 | 188 | 41 | 169 | up | OK |  |
| wise | atlassian | 0 | 7 | 50 | 136 | 40 | 142 | down | OK* | shown Down while page banner says all operational (incident is open) |
| wix | atlassian | 29 | 90 | 50 | 232 | 0 | 0 | up | OK |  |
| workable | atlassian | 2 | 22 | 50 | 120 | 50 | 172 | up | OK |  |
| workos | atlassian | 2 | 7 | 50 | 175 | 5 | 18 | up | OK |  |
| yubico | atlassian | 0 | 4 | 49 | 58 | 15 | 57 | up | OK |  |
| zapier | incidentio | 3 | 18 | 26 | 86 | 2 | 6 | up | OK |  |
| zoom | atlassian | 34 | 309 | 50 | 196 | 50 | 179 | up | OK |  |
| zuora | atlassian | 8 | 56 | 50 | 152 | 50 | 229 | up | OK |  |