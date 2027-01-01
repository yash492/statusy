export type Permission =
	| 'views:get'
	| 'views:manage'
	| 'notifications:get'
	| 'notifications:manage'
	| 'users:get'
	| 'users:manage'
	| 'roles:get'
	| 'roles:manage'
	| 'settings:get';

export type RoleRef = { id: number; name: string };

export type Me = {
	id: number;
	name: string;
	email: string;
	role: RoleRef;
	permissions: Permission[];
	has_password: boolean;
	totp_enabled: boolean;
	method: 'password' | 'oidc' | 'passkey';
};

export type AuthStatus = {
	setup_required: boolean;
	password_login_enabled: boolean;
	passkeys_enabled: boolean;
	oidc: { enabled: boolean; provider_name: string };
};

/** A password login either finishes, or asks for a code from an authenticator app. */
export type LoginResult = Me | { two_factor_required: true };

export type Passkey = { id: number; name: string; created_at: string; last_used_at?: string };

export type OidcSettings = {
	enabled: boolean;
	provider_name: string;
	provider_url: string;
	client_id: string;
	client_secret_set: boolean;
	redirect_url: string;
	disable_password_login: boolean;
	auto_create_users: boolean;
	default_role_id?: number;
	allowed_domains: string[];
};

/** A blank secret keeps the current one. */
export type OidcSettingsInput = Omit<OidcSettings, 'client_secret_set'> & { client_secret: string };

export type UserType = 'user' | 'api';

export type UserStatus = 'enabled' | 'disabled';

export type User = {
	id: number;
	name: string;
	/** API users have none. */
	email?: string;
	type: UserType;
	status: UserStatus;
	role: RoleRef;
	loggedin_at?: string;
	created_at: string;
	has_password: boolean;
	totp_enabled: boolean;
	passkey_count: number;
};

export type UserInput = {
	name: string;
	email?: string;
	role_id: number;
	status: UserStatus;
	password?: string;
};

export type Session = {
	id: string;
	ip: string;
	os: string;
	browser: string;
	method: string;
	created_at: string;
	last_active?: string;
	is_current: boolean;
};

export type Role = {
	id: number;
	name: string;
	permissions: Permission[];
	is_super_admin: boolean;
	user_count: number;
};

export type View = { name: string; public_id: string; description: string; is_default: boolean };
export type ViewInput = { name: string; description: string };

export type ServiceRef = { id: number; name: string; slug: string };

export type ViewIncident = {
	id: number;
	title: string;
	status: string;
	started_at: string;
	service: ServiceRef;
	service_status: 'partial' | 'down';
};

export type ViewMaintenance = {
	id: number;
	title: string;
	status: string;
	starts_at: string;
	ends_at: string;
	service: ServiceRef;
};

export type ViewOverview = {
	total_count: number;
	up_count: number;
	partial_count: number;
	down_count: number;
	active_incidents: ViewIncident[];
	upcoming_maintenances: ViewMaintenance[];
};

export type ViewServiceConfig = {
	include_all_components: boolean;
	monitor_incidents: boolean;
	monitor_scheduled_maintenances: boolean;
	component_ids?: number[];
	component_group_ids?: number[];
};

export type ViewServiceRow = ViewServiceConfig &
	ServiceRef & {
		status: 'up' | 'partial' | 'down' | 'no_data';
		last_incident: string;
		upcoming_maintenance: string;
		uptime_90d: number;
		/** How many days the uptime covers. */
		uptime_days: number;
		last_incident_id?: number;
		upcoming_maintenance_id?: number;
		last_incident_started_at?: string;
	};

export type ViewServicePage = {
	services: ViewServiceRow[];
	total_count: number;
	up_count: number;
	partial_count: number;
	down_count: number;
};

export type Day = {
	date: string;
	status: 'up' | 'partial' | 'down' | 'no_data';
	/** Those that started on this day. */
	incidents: { id: number; title: string }[];
};

export type ServiceStatus = {
	service: ServiceRef;
	status: 'up' | 'partial' | 'down' | 'no_data';
	uptime_90d: number;
	/** How many days the uptime covers. */
	uptime_days: number;
	days: Day[];
};

export type IncidentSummary = {
	id: number;
	title: string;
	status: string;
	incident_url: string;
	provider_created_at: string;
	resolved_at?: string;
};

export type MaintenanceSummary = {
	id: number;
	title: string;
	status: string;
	scheduled_maintenance_url: string;
	starts_at: string;
	ends_at: string;
};

export type EventDetail = {
	id: number;
	title: string;
	status: string;
	impact?: string;
	provider_created_at: string;
	service: ServiceRef;
	updates: { status: string; provider_status: string; description: string; status_time: string }[];
	components: { id: number; name: string; group_name?: string; recovered: boolean }[];
};

export type IncidentDetail = EventDetail & { incident_url: string; resolved_at?: string };
export type MaintenanceDetail = EventDetail & {
	scheduled_maintenance_url: string;
	starts_at: string;
	ends_at: string;
};

export type Statuspage = ServiceRef & { url: string };
export type Component = { id: number; name: string; provider_id: string };
export type ServiceComponents = {
	service_id: number;
	grouped_components: { id: number; name: string; components: Component[] }[];
	ungrouped_components: Component[];
};

export type NotificationType =
	'slack' | 'discord' | 'msteams' | 'pagerduty' | 'solarwinds_incident_response' | 'webhook';

export type NotificationInput = {
	name: string;
	type: NotificationType;
	config: Record<string, unknown>;
};
export type Notification = NotificationInput & { id: number; created_at: string };

export class ApiError extends Error {
	constructor(
		readonly status: number,
		readonly code: string,
		message: string
	) {
		super(message);
	}
}

type Handlers = { unauthorized: () => void; forbidden: () => void };

let handlers: Handlers = { unauthorized: () => {}, forbidden: () => {} };

export function setApiHandlers(next: Handlers) {
	handlers = next;
}

type Options = {
	body?: unknown;
	/** The caller deals with a 401 itself instead of being sent to the login page. */
	allow401?: boolean;
};

const fallbackMessages: Record<number, string> = {
	401: 'You are signed out.',
	403: "You don't have permission to do that.",
	429: 'Too many attempts. Wait a minute and try again.'
};

function query(params: Record<string, string | number | number[] | undefined>): string {
	const search = new URLSearchParams();
	for (const [key, value] of Object.entries(params)) {
		for (const item of [value].flat()) {
			if (item !== undefined && item !== '') search.append(key, String(item));
		}
	}
	return search.size ? `?${search}` : '';
}

const view = (id: string) => `/views/${encodeURIComponent(id)}`;

async function request<T>(method: string, path: string, options: Options = {}): Promise<T> {
	let res: Response;
	try {
		res = await fetch(`/api${path}`, {
			method,
			credentials: 'same-origin',
			headers: options.body === undefined ? undefined : { 'Content-Type': 'application/json' },
			body: options.body === undefined ? undefined : JSON.stringify(options.body)
		});
	} catch {
		throw new ApiError(0, 'NETWORK', 'Could not reach the server. Check your connection.');
	}

	if (!res.ok) {
		const data = await res.json().catch(() => null);
		const error = new ApiError(
			res.status,
			data?.code ?? 'INTERNAL',
			data?.message || fallbackMessages[res.status] || `Request failed (${res.status}).`
		);
		if (res.status === 401 && !options.allow401) handlers.unauthorized();
		if (res.status === 403) handlers.forbidden();
		throw error;
	}

	if (res.status === 204) return undefined as T;
	return (await res.json()) as T;
}

export const api = {
	authStatus: () => request<AuthStatus>('GET', '/auth/status', { allow401: true }),
	setup: (body: { name: string; email: string; password: string }) =>
		request<Me>('POST', '/auth/setup', { body, allow401: true }),
	login: (body: { email: string; password: string }) =>
		request<LoginResult>('POST', '/auth/login', { body, allow401: true }),
	loginCode: (code: string) =>
		request<Me>('POST', '/auth/login/totp', { body: { code }, allow401: true }),
	beginPasskeyLogin: () =>
		request<{ publicKey: PublicKeyCredentialRequestOptionsJSON }>('POST', '/auth/passkey/begin', {
			allow401: true
		}),
	finishPasskeyLogin: (credential: unknown) =>
		request<Me>('POST', '/auth/passkey/finish', { body: credential, allow401: true }),
	logout: () => request<void>('POST', '/auth/logout', { allow401: true }),

	profile: () => request<Me>('GET', '/profile', { allow401: true }),
	updateProfile: (name: string) => request<Me>('PUT', '/profile', { body: { name } }),
	// A 401 here may mean "wrong current password", so the caller checks the session itself.
	changePassword: (body: { current_password: string; new_password: string }) =>
		request<void>('PUT', '/profile/password', { body, allow401: true }),
	mySessions: () => request<{ sessions: Session[] }>('GET', '/profile/sessions'),
	endMySession: (id: string) =>
		request<void>('DELETE', `/profile/sessions/${encodeURIComponent(id)}`),

	beginTotp: (current_password: string) =>
		request<{ secret: string; otpauth_url: string }>('POST', '/profile/totp', {
			body: { current_password },
			allow401: true
		}),
	confirmTotp: (code: string) =>
		request<void>('POST', '/profile/totp/confirm', { body: { code }, allow401: true }),
	disableTotp: (current_password: string) =>
		request<void>('DELETE', '/profile/totp', { body: { current_password }, allow401: true }),
	passkeys: () => request<Passkey[]>('GET', '/profile/passkeys'),
	beginPasskey: (current_password?: string) =>
		request<{ publicKey: PublicKeyCredentialCreationOptionsJSON }>(
			'POST',
			'/profile/passkeys/begin',
			{ body: { current_password }, allow401: true }
		),
	finishPasskey: (body: { name: string; credential: unknown }) =>
		request<Passkey>('POST', '/profile/passkeys/finish', { body }),
	deletePasskey: (id: number) => request<void>('DELETE', `/profile/passkeys/${id}`),

	oidcSettings: () => request<OidcSettings>('GET', '/settings/oidc'),
	saveOidcSettings: (body: OidcSettingsInput) =>
		request<OidcSettings>('PUT', '/settings/oidc', { body }),

	users: () => request<{ users: User[] }>('GET', '/users'),
	createUser: (body: UserInput & { type: UserType }) =>
		request<User & { token?: string }>('POST', '/users', { body }),
	regenerateToken: (id: number) => request<{ token: string }>('POST', `/users/${id}/token`),
	resetSignIn: (id: number) => request<void>('DELETE', `/users/${id}/sign-in-methods`),
	updateUser: (id: number, body: UserInput) => request<User>('PUT', `/users/${id}`, { body }),
	deleteUser: (id: number) => request<void>('DELETE', `/users/${id}`),
	userSessions: (id: number) => request<{ sessions: Session[] }>('GET', `/users/${id}/sessions`),
	endUserSessions: (id: number) => request<void>('DELETE', `/users/${id}/sessions`),

	roles: () => request<{ roles: Role[] }>('GET', '/roles'),
	createRole: (body: { name: string; permissions: Permission[] }) =>
		request<Role>('POST', '/roles', { body }),
	updateRole: (id: number, body: { name: string; permissions: Permission[] }) =>
		request<Role>('PUT', `/roles/${id}`, { body }),
	deleteRole: (id: number) => request<void>('DELETE', `/roles/${id}`),

	views: () => request<{ views: View[] }>('GET', '/views'),
	defaultView: () => request<View>('POST', '/views/default'),
	createView: (body: ViewInput) => request<View>('POST', '/views', { body }),
	updateView: (id: string, body: ViewInput & { is_default: boolean }) =>
		request<View>('PUT', view(id), { body }),
	deleteView: (id: string) => request<void>('DELETE', view(id)),

	overview: (id: string) => request<ViewOverview>('GET', `${view(id)}/overview`),
	viewServices: (id: string, params: { page_number?: number; search?: string } = {}) =>
		request<ViewServicePage>('GET', `${view(id)}/view-services${query(params)}`),
	unconfiguredServices: (id: string, search: string) =>
		request<Statuspage[]>('GET', `${view(id)}/unconfigured-services${query({ search })}`),
	viewService: (id: string, serviceId: number) =>
		request<ViewServiceConfig>('GET', `${view(id)}/services/${serviceId}`),
	addViewService: (id: string, body: ViewServiceConfig & { service_id: number }) =>
		request<unknown>('POST', `${view(id)}/services`, { body }),
	updateViewService: (id: string, serviceId: number, body: ViewServiceConfig) =>
		request<unknown>('PUT', `${view(id)}/services/${serviceId}`, { body }),
	removeViewService: (id: string, serviceId: number) =>
		request<void>('DELETE', `${view(id)}/services/${serviceId}`),
	serviceStatus: (id: string, serviceId: number) =>
		request<ServiceStatus>('GET', `${view(id)}/services/${serviceId}/status`),
	components: (slug: string) =>
		request<ServiceComponents>('GET', `/services/${encodeURIComponent(slug)}/components`),

	incidents: (
		slug: string,
		params: { page_number: number; component_ids?: number[]; component_group_ids?: number[] }
	) =>
		request<{ incidents: IncidentSummary[]; total_count: number }>(
			'GET',
			`/statuspages/${encodeURIComponent(slug)}/incidents${query(params)}`
		),
	maintenances: (
		slug: string,
		params: { page_number: number; component_ids?: number[]; component_group_ids?: number[] }
	) =>
		request<{ scheduled_maintenances: MaintenanceSummary[]; total_count: number }>(
			'GET',
			`/statuspages/${encodeURIComponent(slug)}/schedule-maintenances${query(params)}`
		),
	incident: (id: number) => request<IncidentDetail>('GET', `/incidents/${id}`),
	maintenance: (id: number) => request<MaintenanceDetail>('GET', `/scheduled-maintenances/${id}`),

	notifications: (id: string) =>
		request<{ notifications: Notification[]; total_count: number }>(
			'GET',
			`${view(id)}/notifications${query({ page_size: 100 })}`
		),
	addNotification: (id: string, body: NotificationInput) =>
		request<Notification>('POST', `${view(id)}/notifications`, { body }),
	updateNotification: (id: string, notificationId: number, body: NotificationInput) =>
		request<Notification>('PUT', `${view(id)}/notifications/${notificationId}`, { body }),
	deleteNotification: (id: string, notificationId: number) =>
		request<void>('DELETE', `${view(id)}/notifications/${notificationId}`)
};

export function errorMessage(error: unknown): string {
	return error instanceof Error ? error.message : 'Something went wrong.';
}
