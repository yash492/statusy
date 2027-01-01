# Statusy

Self-hosted aggregator for third-party status pages. Statusy scrapes 230+ providers into PostgreSQL, tracks 90-day uptime and incident history, groups services into custom views, and sends alerts through [PGMQ](https://github.com/tembo-io/pgmq).

Ships as a single Go binary with the SvelteKit UI embedded — PostgreSQL (with `pgmq`) is the only external dependency.

**[Website](https://statusy.app)** · **[Try the live demo](https://demo.statusy.app)** — view-only, no sign-up. The demo sleeps when idle, so the first load can take up to a minute.

![View overview](docs/screenshots/view-overview.png)

## Features

- **Views & uptime tracking** — Group any mix of providers and components into custom views, with live status, active incidents, upcoming maintenance, and 90-day uptime history.
- **Notifications** — Per-view alerts for Slack, Discord, Microsoft Teams, PagerDuty, SolarWinds Incident Response, and generic webhooks, queued reliably in Postgres via PGMQ.
- **Auth & RBAC** — First-run setup, email/password sign-in, session management, custom roles and permissions, and Bearer-token API users.
- **SSO, 2FA & passkeys** — OpenID Connect SSO (**Settings → SSO settings** on desktop, requires `settings:get` / Super Admin to edit), TOTP two-factor, and WebAuthn passkeys (**Settings → Profile**; passkeys require `auth.root_url`).
- **RSS & Atom feeds** — One feed per provider at `/api/statuspages/{slug}/feed.rss` and `feed.atom`, open without sign-in.
- **MCP server** — Ask Claude Code, Cursor or another AI assistant what is down. See [Connect an AI assistant](#connect-an-ai-assistant-mcp).
- **REST API** — OpenAPI-generated API defined in TypeSpec ([resources/api/tsp](resources/api/tsp)).
- **230+ status pages** — Atlassian Statuspage, incident.io, and AWS Health Dashboard collectors (see [internal/adapter/collector](internal/adapter/collector)).

## Screenshots

| Service history & 90-day uptime | Notifications |
| --- | --- |
| ![Service detail](docs/screenshots/service-detail.png) | ![Notifications](docs/screenshots/notifications.png) |

| Users, roles & API bots |
| --- |
| ![Users](docs/screenshots/users.png) |

## Connect an AI assistant (MCP)

Statusy has a built-in [Model Context Protocol](https://modelcontextprotocol.io) server at `/mcp`. Once connected, an assistant can answer questions from your own Statusy, such as:

- “Is anything we depend on down right now?”
- “What is GitHub's uptime over the last 90 days?”
- “Is any maintenance planned this week?”

To set it up, open **Settings → MCP** and create a token. Then copy the prompt there and paste it into your assistant, which connects itself. To do it by hand in Claude Code, run:

```bash
claude mcp add --transport http --scope user statusy https://status.example.com/mcp --header "Authorization: Bearer <token>"
```

- **Read-only.** It can read views, statuses, uptime, incidents and maintenance. It cannot change anything, and it never sees notification settings.
- **Tokens belong to API users.** Give the API user a role that can only see views (`views:get`). Disabling the user or regenerating its token ends access at once.
- **What can connect.** Any client that supports MCP over HTTP and can send a header. Claude on the web, desktop and mobile mostly needs an OAuth sign-in, which Statusy does not have.

## Install a release

Each [release](https://github.com/yash492/statusy/releases) has downloads for Linux and macOS with the UI built in. You need a PostgreSQL database with [PGMQ](https://github.com/pgmq/pgmq) 1.9.0 installed as plain SQL:

```bash
curl -fsSLO https://raw.githubusercontent.com/pgmq/pgmq/v1.9.0/pgmq-extension/sql/pgmq.sql
psql "postgres://statusy:password@localhost:5432/statusy" -v ON_ERROR_STOP=1 -f pgmq.sql
```

Unpack the download, set the database in `config/config.yaml`, and run `./statusy` from that folder. It creates its tables on first start.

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
