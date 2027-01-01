# Statusy

Self-hosted aggregator for third-party status pages. Statusy scrapes 230+ providers into PostgreSQL, tracks 90-day uptime and incident history, groups services into custom views, and sends alerts through [PGMQ](https://github.com/tembo-io/pgmq).

Ships as a single Go binary with the SvelteKit UI embedded — PostgreSQL (with `pgmq`) is the only external dependency.

**[Website](https://statusy.app)** · **[Try the live demo](https://demo.statusy.app)** — view-only, no sign-up. The demo sleeps when idle, so the first load can take up to a minute.

![View overview](docs/screenshots/view-overview.png)

## Features

- **Views & uptime tracking** — Group any mix of providers and components into custom views, with live status, active incidents, upcoming maintenance, and 90-day uptime history.
- **Notifications** — Per-view alerts for Slack, Discord, Microsoft Teams, PagerDuty, SolarWinds Incident Response, and generic webhooks, queued reliably in Postgres via PGMQ.
- **Auth & RBAC** — First-run setup, email/password sign-in, session management, custom roles and permissions, and Bearer-token API users.
- **SSO, 2FA & passkeys** — OpenID Connect SSO (**Account menu → SSO settings** on desktop, requires `settings:get` / Super Admin to edit), TOTP two-factor, and WebAuthn passkeys (**Account menu → Profile**; passkeys require `auth.root_url`).
- **RSS & Atom feeds** — One feed per provider at `/api/statuspages/{slug}/feed.rss` and `feed.atom`, open without sign-in.
- **MCP server** — Lets AI assistants such as Claude Code and Cursor read your views, statuses and incidents at `/mcp`. Read-only, with an API user's token. **Account menu → MCP** has the setup steps.
- **REST API** — OpenAPI-generated API defined in TypeSpec ([resources/api/tsp](resources/api/tsp)).
- **230+ status pages** — Atlassian Statuspage, incident.io, and AWS Health Dashboard collectors (see [internal/adapter/collector](internal/adapter/collector)).

## Screenshots

| Service history & 90-day uptime | Notifications |
| --- | --- |
| ![Service detail](docs/screenshots/service-detail.png) | ![Notifications](docs/screenshots/notifications.png) |

| Users, roles & API bots |
| --- |
| ![Users](docs/screenshots/users.png) |

## Running locally

```bash
docker compose up --build
```

Statusy runs on `http://localhost:8081`. Note that `auth.secure_cookies` defaults to `true` — set it to `false` in `config/config.yaml` when serving over plain HTTP.

Notifications are sent only to public addresses. To reach a webhook receiver on your own machine or network, set `notifications.allow_private_addresses` to `true`.

For hot-reload development (requires [air](https://github.com/air-verse/air) and [just](https://github.com/casey/just)):

```bash
just air
```

## Tech stack

Go 1.26 · PostgreSQL 18 + PGMQ · chi · pgx/v5 · TypeSpec + oapi-codegen · goose · SvelteKit + Bun + Tailwind CSS

## License

[AGPL-3.0](./LICENSE)
