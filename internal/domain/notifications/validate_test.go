package notifications

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		typ    NotificationType
		config string
		ok     bool
	}{
		{"slack", NotificationTypeSlack, `{"webhook_url":"https://example.com/hook"}`, true},
		{"not a url", NotificationTypeSlack, `{"webhook_url":"not a url"}`, false},
		{"no host", NotificationTypeDiscord, `{"webhook_url":"https://"}`, false},
		{"other scheme", NotificationTypeWebhook, `{"url":"file:///etc/passwd"}`, false},
		{"wrong key", NotificationTypeWebhook, `{"webhook_url":"https://example.com"}`, false},
		{"webhook with headers", NotificationTypeWebhook, `{"url":"http://localhost:9000/x","headers":{"A":"b"}}`, true},
		{"pagerduty", NotificationTypePagerDuty, `{"routing_key":"abc"}`, true},
		{"empty routing key", NotificationTypePagerDuty, `{"routing_key":" "}`, false},
		{"unknown type", "email", `{}`, false},
		{"not json", NotificationTypeSlack, ``, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ViewNotification{Name: "n", Type: tt.typ, Config: json.RawMessage(tt.config)}.Validate()
			assert.Equal(t, tt.ok, err == nil, "%v", err)
		})
	}
}
