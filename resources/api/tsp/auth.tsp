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

model SessionList {
  sessions: Session[];
}

model AuthStatus {
  setup_required: boolean;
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
op login(@body body: LoginRequest): Me | StandardErrors | TooManyRequestsResponse;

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
