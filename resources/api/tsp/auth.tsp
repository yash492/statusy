import "@typespec/http";

using Http;

namespace Statuspage;

model RoleRef {
  id: integer;
  name: string;
}

@doc("The signed-in user")
model Me {
  id: integer;
  name: string;
  email: string;
  role: RoleRef;

  @doc("Every permission the user holds")
  permissions: string[];

  has_password: boolean;
  totp_enabled: boolean;

  @doc("How this session signed in")
  method: "password" | "oidc" | "passkey";
}

model User {
  id: integer;
  name: string;

  @doc("Absent for API users")
  email?: string;

  type: "user" | "api";
  status: "enabled" | "disabled";
  role: RoleRef;
  totp_enabled: boolean;
  passkey_count: integer;
  loggedin_at?: utcDateTime;
  created_at: utcDateTime;
  has_password: boolean;
}

model Session {
  @doc("SHA-256 of the session ID")
  id: string;

  ip: string;
  os: string;
  browser: string;
  method: string;
  created_at: utcDateTime;
  last_active?: utcDateTime;
  is_current: boolean;
}

model Role {
  id: integer;
  name: string;
  permissions: string[];
  is_super_admin: boolean;
  user_count: integer;
}

model UserList {
  users: User[];
}

model SessionList {
  sessions: Session[];
}

model RoleList {
  roles: Role[];
}

model AuthStatus {
  setup_required: boolean;
  password_login_enabled: boolean;
  passkeys_enabled: boolean;
  oidc: OIDCStatus;
}

model OIDCStatus {
  enabled: boolean;
  provider_name: string;
}

model SetupRequest {
  name: string;
  email: string;
  password: string;
}

model LoginRequest {
  email: string;
  password: string;
}

model UpdateProfileRequest {
  name: string;
}

model ChangePasswordRequest {
  current_password: string;
  new_password: string;
}

model CreateUserRequest {
  @doc("Defaults to user")
  type?: "user" | "api";

  name: string;

  @doc("Required unless type is api")
  email?: string;

  @doc("Required unless type is api or SSO is enabled")
  password?: string;
  role_id: integer;
  status: "enabled" | "disabled";
}

model UpdateUserRequest {
  name: string;

  @doc("Required for users, ignored for API users")
  email?: string;
  role_id: integer;
  status: "enabled" | "disabled";

  @doc("Set to reset the password, which ends the user's sessions")
  password?: string;
}

model RoleRequest {
  name: string;
  permissions: string[];
}

// Which routes are public and what permission each needs is declared in
// internal/port/httphandler/auth.go: OpenAPI cannot carry permission names on a
// cookie scheme.

@doc("Whether first-run setup is needed")
@get
@route("/auth/status")
op getAuthStatus(): AuthStatus | StandardErrors;

@doc("Create the first user and sign in")
@post
@route("/auth/setup")
op setup(@body body: SetupRequest): Me | StandardErrors;

@doc("Sign in with email and password")
@post
@route("/auth/login")
op login(@body body: LoginRequest): Me | TwoFactorRequiredResponse | StandardErrors | TooManyRequestsResponse;

@doc("Sign out")
@post
@route("/auth/logout")
op logout(): void | StandardErrors;

@doc("Get your own profile")
@get
@route("/profile")
op getProfile(): Me | StandardErrors;

@doc("Edit your own profile")
@put
@route("/profile")
op updateProfile(@body body: UpdateProfileRequest): Me | StandardErrors;

@doc("Change your password, ending your other sessions")
@put
@route("/profile/password")
op changePassword(@body body: ChangePasswordRequest): void | StandardErrors | TooManyRequestsResponse;

@doc("List your sessions")
@get
@route("/profile/sessions")
op listProfileSessions(): SessionList | StandardErrors;

@doc("End one of your sessions")
@delete
@route("/profile/sessions/{sessionHash}")
op deleteProfileSession(@path sessionHash: string): void | StandardErrors;

@get
@route("/users")
op listUsers(): UserList | StandardErrors;

@post
@route("/users")
op createUser(@body body: CreateUserRequest): CreatedUser | StandardErrors;

@get
@route("/users/{userId}")
op getUser(@path userId: integer): User | StandardErrors;

@put
@route("/users/{userId}")
op updateUser(@path userId: integer, @body body: UpdateUserRequest): User | StandardErrors;

@delete
@route("/users/{userId}")
op deleteUser(@path userId: integer): void | StandardErrors;

@get
@route("/users/{userId}/sessions")
op listUserSessions(@path userId: integer): SessionList | StandardErrors;

@delete
@route("/users/{userId}/sessions")
op deleteUserSessions(@path userId: integer): void | StandardErrors;

@get
@route("/roles")
op listRoles(): RoleList | StandardErrors;

@post
@route("/roles")
op createRole(@body body: RoleRequest): Role | StandardErrors;

@put
@route("/roles/{roleId}")
op updateRole(@path roleId: integer, @body body: RoleRequest): Role | StandardErrors;

@delete
@route("/roles/{roleId}")
op deleteRole(@path roleId: integer): void | StandardErrors;

model TwoFactorRequiredResponse {
  @statusCode statusCode: 202;
  two_factor_required: boolean;
}

model CreatedUser {
  ...User;

  @doc("Only for API users, and only in this response")
  token?: string;
}

model APIToken {
  token: string;
}

model RedirectResponse {
  @statusCode statusCode: 302;
  @header("Location") location: string;
}

model TOTPCodeRequest {
  code: string;
}

model CurrentPasswordRequest {
  current_password: string;
}

model TOTPSetup {
  secret: string;
  otpauth_url: string;
}

model Passkey {
  id: integer;
  name: string;
  created_at: utcDateTime;
  last_used_at?: utcDateTime;
}

model PasskeyBeginRequest {
  @doc("Required if you have a password")
  current_password?: string;
}

model PasskeyFinishRequest {
  name: string;

  @doc("The PublicKeyCredential as JSON")
  credential: Record<unknown>;
}

model OIDCSettings {
  enabled: boolean;
  provider_name: string;
  provider_url: string;
  client_id: string;
  client_secret_set: boolean;
  redirect_url: string;
  disable_password_login: boolean;
  auto_create_users: boolean;

  @doc("Absent if there is no role to give")
  default_role_id?: integer;

  allowed_domains: string[];
}

model OIDCSettingsRequest {
  enabled: boolean;
  provider_name: string;
  provider_url: string;
  client_id: string;

  @doc("Absent or blank keeps the current one")
  client_secret?: string;

  redirect_url: string;
  disable_password_login: boolean;
  auto_create_users: boolean;
  default_role_id?: integer;
  allowed_domains: string[];
}

@doc("Start an SSO sign-in")
@get
@route("/auth/oidc/login")
op oidcLogin(@query next?: string): RedirectResponse | StandardErrors;

@doc("Where the provider sends the browser back")
@get
@route("/auth/oidc/callback")
op oidcCallback(@query code?: string, @query state?: string, @query error?: string): RedirectResponse | StandardErrors;

@doc("Finish a password sign-in with a TOTP code")
@post
@route("/auth/login/totp")
op loginTotp(@body body: TOTPCodeRequest): Me | StandardErrors | TooManyRequestsResponse;

@post
@route("/auth/passkey/begin")
op beginPasskeyLogin(): Record<unknown> | StandardErrors;

@post
@route("/auth/passkey/finish")
op finishPasskeyLogin(@body body: Record<unknown>): Me | StandardErrors;

@post
@route("/profile/totp")
op setupTotp(@body body: CurrentPasswordRequest): TOTPSetup | StandardErrors | TooManyRequestsResponse;

@post
@route("/profile/totp/confirm")
op confirmTotp(@body body: TOTPCodeRequest): void | StandardErrors | TooManyRequestsResponse;

@delete
@route("/profile/totp")
op disableTotp(@body body: CurrentPasswordRequest): void | StandardErrors | TooManyRequestsResponse;

@get
@route("/profile/passkeys")
op listPasskeys(): Passkey[] | StandardErrors;

@post
@route("/profile/passkeys/begin")
op beginPasskeyRegistration(@body body: PasskeyBeginRequest): Record<unknown> | StandardErrors | TooManyRequestsResponse;

@post
@route("/profile/passkeys/finish")
op finishPasskeyRegistration(@body body: PasskeyFinishRequest): Passkey | StandardErrors;

@delete
@route("/profile/passkeys/{passkeyId}")
op deletePasskey(@path passkeyId: integer): void | StandardErrors;

@get
@route("/settings/oidc")
op getOidcSettings(): OIDCSettings | StandardErrors;

@put
@route("/settings/oidc")
op updateOidcSettings(@body body: OIDCSettingsRequest): OIDCSettings | StandardErrors;

@post
@route("/users/{userId}/token")
op regenerateUserToken(@path userId: integer): APIToken | StandardErrors;

@delete
@route("/users/{userId}/sign-in-methods")
op resetUserSignInMethods(@path userId: integer): void | StandardErrors;
