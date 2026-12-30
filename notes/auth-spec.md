# Statusy — authentication and authorization spec

Status: built.

Follows the auth design of [listmonk](https://github.com/knadh/listmonk) (read at commit `f1ab9b3`, 2026-12-29).

## Scope

Single tenant: one install per company. Postgres stays the only dependency.

Delivered as two pull requests:

| PR | Contains |
|---|---|
| 1. Password auth | email + password, sessions, first-run setup, user management, roles and permissions |
| 2. SSO and other sign-in methods | OIDC, TOTP 2FA, passkeys, API users and tokens |

PR 2 builds on PR 1: every method ends in the same session (API tokens are checked by the same middleware), so permissions do not change.

Later, not in either: MCP, audit log, emailed password reset, per-view roles (listmonk's list roles).

## Authentication

| Flow | Steps |
|---|---|
| First-run setup | With no users, the login page is a setup form. It creates the `Super Admin` role (all permissions, ID 1) and the first user, then signs them in. |
| Login | Email + password → new session. Same error for unknown email, wrong password and disabled user. |
| Logout | Destroys the session row and cookie. |
| Add a user | A user with `users:manage` creates the account with an initial password and a role, and passes the password on. |
| Forgotten password | A user with `users:manage` sets a new one. This ends that user's sessions. |
| Change password | From the profile page. Ends the user's other sessions. |
| Sessions | Users see their own sessions (browser, OS, IP, last active) and can end them. `users:manage` can do it for anyone. |

- Passwords: bcrypt computed in Postgres (`pgcrypto`: `CRYPT($1, GEN_SALT('bf', 12))`); 8–72 characters (bcrypt ignores anything past 72 bytes).
- Login throttle: 10 attempts per email per minute, in memory.
- Disabled users are rejected on their next request.

### Sessions

- `zerodha/simplesessions` v3 with its Postgres store, on a `*sql.DB` from `stdlib.OpenDBFromPool(writeDB)`.
- 64-character session ID. Cookie: `HttpOnly`, `SameSite=Lax`, `Path=/`.
- Data: `user_id`, `method`, `ip`, `user_agent`, `os`, `browser`, `last_active` (updated at most once a minute).
- Expires 7 days after login, however active. Configurable. Expired rows are pruned every 12 hours.
- The session list returns SHA-256 hashes of session IDs, never the IDs.
- Ending a user's sessions: `DELETE FROM sessions WHERE data->>'user_id' = $1`.

### CSRF and CORS

`SameSite=Lax`, as listmonk does. CORS is off unless trusted origins are configured, which replaces the current allow-all `http://*`. The Vite dev server proxies `/api`.

Beyond listmonk, changes sent by another origin are refused (`http.CrossOriginProtection`), because `Lax` lets sibling subdomains through. Requests without browser headers, such as API clients, are not affected.

## PR 2: SSO and other sign-in methods

As listmonk does them.

| Method | Outline |
|---|---|
| SSO (OIDC) | Detailed below. |
| TOTP 2FA | Users turn it on from their profile; password login then asks for a code. |
| Passkeys | `go-webauthn`; added from the profile; usable instead of a password. |
| API users | A user of type `api` with a role. The token is shown once, stored as SHA-256, sent in the `Authorization` header. |

SAML is not covered. Removing someone at the SSO provider does not end their Statusy session; disable the user for that.

### TOTP 2FA

- Turned on from the profile, by users who have a password: enter the current password, scan the code, confirm with one code. Turning it off needs the current password.
- Password login with TOTP on returns `202 {two_factor_required: true}` and a short-lived `HttpOnly` cookie holding a random token. No session exists until `POST /api/auth/login/totp` succeeds. The pending login is kept in memory (bounded), lasts 5 minutes and allows 5 attempts. Code attempts are also throttled per user, so restarting the login does not reset the limit.
- A code works once: the last accepted time step is stored, and that step or an earlier one is refused.
- SSO and passkey logins do not ask for a code.
- The secret is never returned after setup. It is stored unencrypted, like the OIDC secret.
- No recovery codes. A user manager resets it, or `statusy reset-sign-in <email>` on the server.

### Passkeys

- `go-webauthn`, discoverable credentials, user verification required. Challenges are single-use, kept on the server and expire after 5 minutes.
- Needs `auth.root_url` in the config (for example `https://status.example.com`), which fixes the allowed origin. Never taken from the `Host` header. Unset → passkeys are hidden and their routes return 404.
- Added, named and removed from the profile. Adding one needs the current password if the user has one.
- Disabled users are refused. A sign counter that goes backwards is refused.
- Still work when password login is turned off.

### API users

- A user with `type: api`: a name and a role, no email or password. Cannot log in, and cannot use the profile, 2FA or passkey routes.
- The token is random (32 bytes), returned once when the user is created or the token is regenerated, and stored as SHA-256. Sent as `Authorization: Bearer <token>`. A request with that header never falls back to the cookie.
- Permissions, disabling and the escalation rules work as for other users.
- An API user does not count as the last Super Admin.

### Resetting someone's sign-in

`DELETE /api/users/{id}/sign-in-methods` (`users:manage`, same escalation rules) removes the user's TOTP and passkeys and ends their sessions.

### API (PR 2)

| Method and path | Needs |
|---|---|
| `GET /api/auth/status` adds `password_login_enabled`, `passkeys_enabled`, `oidc: {enabled, provider_name}` | public |
| `GET /api/auth/oidc/login?next=`, `GET /api/auth/oidc/callback` | public, redirects; `next` must be a local path; failure → `/login?error=sso` |
| `POST /api/auth/login/totp` `{code}` | public |
| `POST /api/auth/passkey/begin`, `POST /api/auth/passkey/finish` | public |
| `POST /api/profile/totp` `{current_password}` → `{secret, otpauth_url}`; `POST /api/profile/totp/confirm` `{code}`; `DELETE /api/profile/totp` `{current_password}` | signed in |
| `GET /api/profile/passkeys` → `[{id, name, created_at, last_used_at?}]`; `POST .../begin` `{current_password?}`; `POST .../finish` `{name, credential}`; `DELETE .../{id}` | signed in |
| `GET /api/settings/oidc` | `settings:get` |
| `PUT /api/settings/oidc` | Super Admin |
| `POST /api/users` accepts `type`; for `api` the response has `token` once. `POST /api/users/{id}/token` → `{token}`. `DELETE /api/users/{id}/sign-in-methods` | `users:manage` |

`Me` adds `totp_enabled` and `method`. `User` adds `type`, `totp_enabled` and `passkey_count`; `email` is absent for API users. The WebAuthn payloads are the library's JSON, passed through.

### SSO (OIDC)

One provider at a time, using `go-oidc` and `golang.org/x/oauth2`.

**Login flow**

1. The login page shows "Sign in with <provider name>" when SSO is enabled.
2. `GET /api/auth/oidc/login` sets short-lived `HttpOnly`, `Secure`, `SameSite=Lax` cookies for the nonce and PKCE verifier, then redirects to the provider.
3. `GET /api/auth/oidc/callback` checks state and nonce, exchanges the code, verifies the ID token and requires a verified email (from UserInfo if the token lacks it).
4. The user with that email (lower-cased) gets a normal session with `method: oidc`.

**Rules**

- No account for that email → created, if `auto_create_users` is on (the default); otherwise rejected. Disabled user → rejected.
- A created user has no password, the default role, and the name from the provider (falling back to the part of the email before `@`).
- `allowed_domains` limits which email domains can be auto-created. Empty (the default) allows **any account the provider accepts**, including any Google account if the Google app is open to external users. Existing users are not affected.
- The default role is a setting. It starts as `Viewer`. `Super Admin` cannot be chosen.
- Deleting a user does not keep them out while auto-creation is on; disable them instead.
- Roles are set in Statusy. Provider groups are ignored.
- Creating a user while SSO is enabled allows leaving the password empty.
- Failures go back to the login page with a general message; details go to the server log.
- Logging out ends the Statusy session only, not the provider's.

**Turning off password login**

- A setting, off by default (both methods work).
- It can only be turned on by someone signed in through SSO, which proves SSO works.
- While on, password login and password changes are refused.
- If the provider breaks: `statusy enable-password-login` on the server turns it back on. An admin with a password (such as the one created at setup) can then sign in and set passwords for others.

**Settings (stored in the app)**

`settings` table (`key TEXT PK, value JSONB, updated_at`), key `security.oidc`:

```
enabled, provider_name, provider_url, client_id, client_secret,
redirect_url, disable_password_login,
auto_create_users (default true), default_role_id, allowed_domains
```

- `GET /api/settings/oidc` needs `settings:get`, a new permission. `PUT` needs a Super Admin: whoever controls the provider can sign in as any user, so a lesser permission would allow taking over a Super Admin.
- The client secret is never returned; leaving it blank on save keeps the current one.
- Saving with SSO enabled first fetches the provider's discovery document and fails if it cannot.
- Changes apply without a restart.
- The secret is stored unencrypted, as in listmonk.

**Screens:** SSO settings (shows the redirect URL to copy into the provider, pre-filled from the current address), the login button, and the no-password option on the user form.

**Known limit:** users are matched by email, not the provider's user ID. If the provider reassigns an address, the new owner gets the old account.

**Done when**

- Against a test provider: an existing user signs in; disabled and unverified emails are rejected.
- Unknown email: created with the default role when auto-creation is on; rejected when it is off or the domain is not allowed.
- A wrong or missing state, nonce or PKCE verifier is rejected.
- A pending TOTP login cannot reach any signed-in route; a used code is refused; attempts are limited.
- A passkey can be added and used in Chrome (virtual authenticator), and is refused for a disabled user or another origin.
- An API token works, stops working at once when regenerated or the user is disabled, and is never shown again.
- The secret never appears in a response or log.
- With password login off, password login is refused, and the server command restores it.

## Authorization

Each user has one role. A role is a list of permission strings. Each route names the permission it needs.

| Permission | Allows |
|---|---|
| `views:get` | read views and their services |
| `views:manage` | create, edit, delete views and view services |
| `notifications:get` | read notifications, **including webhook URLs and keys** |
| `notifications:manage` | create, edit, delete, send test |
| `users:get` / `users:manage` | read / manage users and their sessions |
| `roles:get` / `roles:manage` | read / manage roles |
| `settings:get` | read SSO settings (PR 2). Only a Super Admin can change them |

- Any signed-in user can read statuspages, services, incidents and maintenances, and edit their own profile.
- Three roles are created at setup: `Super Admin`, `Member` (`views:*`, `notifications:*`) and `Viewer` (`views:get`). Member and Viewer are ordinary roles that can be edited or deleted.
- The `Super Admin` role passes every check and cannot be edited or deleted.
- The last enabled Super Admin cannot be deleted, disabled or demoted. Enforced in SQL.
- A role in use cannot be deleted.
- Only a Super Admin can create, change or delete a Super Admin user, or assign that role.
- Nobody else can grant a permission they do not hold, whether by assigning a role or editing one.
- You cannot delete or disable yourself.
- **Existing bug to fix:** editing or deleting a notification uses only the notification ID and ignores the view in the URL. Both must match.

### Request path

```
request → Auth middleware: cookie → session row → user + role → user in context
        → route group: no user → 401
        → Perm("views:manage"): missing → 403
        → handler → command
```

## Data model (migration `00025`)

```
CREATE EXTENSION IF NOT EXISTS pgcrypto
roles     id, name UNIQUE, permissions TEXT[], created_at, updated_at
users     id, email UNIQUE, name, password NULL, role_id FK roles ON DELETE RESTRICT,  -- NULL: no password login
          status (enabled|disabled), loggedin_at, created_at, updated_at
sessions  id TEXT PK, data JSONB, created_at      -- shape required by the store
```

## API

| Method and path | Needs |
|---|---|
| `GET /api/auth/status`, `POST /api/auth/setup`, `POST /api/auth/login` | public |
| `POST /api/auth/logout` | signed in |
| `GET`, `PUT /api/profile`; `GET /api/profile/sessions`; `DELETE /api/profile/sessions/{hash}` | signed in |
| `GET /api/users`, `GET /api/users/{id}` | `users:get` |
| `POST /api/users`, `PUT`/`DELETE /api/users/{id}`, `.../{id}/sessions` | `users:manage` |
| `GET /api/roles` | `roles:get` |
| `POST /api/roles`, `PUT`/`DELETE /api/roles/{id}` | `roles:manage` |

Route permissions are declared as `security` entries in the API spec, default "signed in", and enforced by one middleware on the generated router. To confirm first: that TypeSpec can emit permission names on a cookie scheme. Fallback: a table in Go, with a test that fails on any missing route.

## Code layout (per AGENTS.md)

- `internal/domain/users`, `internal/domain/roles`: models, permissions, repository interfaces
- `internal/command`: one use case per flow
- `internal/adapter/pgx/usersdb`, `rolesdb`: SQL in `queries/`
- `internal/adapter/session`: `simplesessions` setup and cookie hooks
- `internal/port/httphandler`: `Auth` and `Perm` middleware
- `resources/api/tsp/auth.tsp`: API definitions

## Where this differs from listmonk

- Session cookie is `Secure` unless `auth.secure_cookies: false`. listmonk does not set it on the session cookie.
- Login by email; listmonk logs in by username.
- No emailed password reset, because Statusy has no system email settings.
- One role per user; listmonk also has list roles.
- The three escalation rules under Authorization, and the `Member` and `Viewer` roles.

## Known limits carried over from listmonk

- Whoever reaches a fresh install first becomes Super Admin. Set it up before exposing it.
- Session IDs are stored unhashed, so read access to the database allows taking over a session.

## Screens (not in `design/` yet)

Setup, login, profile (password, sessions), users, user form, roles, role form, account menu.

## Done when

- A test walks every API route without a session and gets `401` for all but the public ones.
- A test per permission: a role without it gets `403`.
- Disabling a user, or resetting their password, ends their access at once.
- Setup cannot run twice, including two requests at the same moment.
- The last Super Admin cannot be removed, disabled or demoted.
- Setup → add user → log in as them → log out works in the browser against the single binary.
