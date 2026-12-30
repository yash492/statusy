# Statusy

Self-hosted aggregator for third-party status pages. Statusy scrapes 244 providers into PostgreSQL, tracks 90-day uptime and incident history, groups services into custom views, and sends alerts through [PGMQ](https://github.com/tembo-io/pgmq).

Ships as a single Go binary with the SvelteKit UI embedded — PostgreSQL (with `pgmq`) is the only external dependency.

![View overview](docs/screenshots/view-overview.png)

## Features

- **Views & uptime tracking** — Group any mix of providers and components into custom views, with live status, active incidents, upcoming maintenance, and 90-day uptime history.
- **Notifications** — Per-view alerts for Slack, Discord, Microsoft Teams, PagerDuty, SolarWinds Incident Response, and generic webhooks, queued reliably in Postgres via PGMQ.
- **Auth & RBAC** — First-run setup, email/password sign-in, session management, custom roles and permissions, OIDC SSO, TOTP two-factor, WebAuthn passkeys, and Bearer-token API users.
- **API & feeds** — OpenAPI-generated REST API (defined in TypeSpec) plus per-service RSS/Atom feeds.
- **244 status pages** — Atlassian Statuspage, incident.io, and AWS Health Dashboard collectors (see [internal/adapter/collector](internal/adapter/collector)).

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

For hot-reload development (requires [air](https://github.com/air-verse/air) and [just](https://github.com/casey/just)):

```bash
just air
```

## Tech stack

Go 1.26 · PostgreSQL 18 + PGMQ · chi · pgx/v5 · TypeSpec + oapi-codegen · goose · SvelteKit + Bun + Tailwind CSS

## License

[AGPL-3.0](./LICENSE)
