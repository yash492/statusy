import type { NotificationType } from '#lib/api.js';

/** Each channel's name and the one setting it needs. */
export const notificationTypes: {
	value: NotificationType;
	label: string;
	key: 'webhook_url' | 'routing_key' | 'url';
	field: string;
}[] = [
	{ value: 'slack', label: 'Slack', key: 'webhook_url', field: 'Webhook URL' },
	{ value: 'discord', label: 'Discord', key: 'webhook_url', field: 'Webhook URL' },
	{ value: 'msteams', label: 'Microsoft Teams', key: 'webhook_url', field: 'Webhook URL' },
	{ value: 'pagerduty', label: 'PagerDuty', key: 'routing_key', field: 'Routing key' },
	{
		value: 'solarwinds_incident_response',
		label: 'SolarWinds Incident Response',
		key: 'webhook_url',
		field: 'Webhook URL'
	},
	{ value: 'webhook', label: 'Webhook', key: 'url', field: 'URL' }
];
