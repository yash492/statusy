package notifications

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

// Validate rejects a channel that could never deliver an alert.
func (vn ViewNotification) Validate() error {
	if strings.TrimSpace(vn.Name) == "" {
		return errors.New("notification name cannot be empty")
	}

	var cfg struct {
		WebhookURL string `json:"webhook_url"`
		URL        string `json:"url"`
		RoutingKey string `json:"routing_key"`
	}
	if err := json.Unmarshal(vn.Config, &cfg); err != nil {
		return errors.New("notification config is not valid")
	}

	switch vn.Type {
	case NotificationTypePagerDuty:
		if strings.TrimSpace(cfg.RoutingKey) == "" {
			return errors.New("routing key cannot be empty")
		}
		return nil
	case NotificationTypeWebhook:
		return validateURL(cfg.URL)
	case NotificationTypeSlack, NotificationTypeDiscord, NotificationTypeMsTeams, NotificationTypeSolarwindsIncidentResponse:
		return validateURL(cfg.WebhookURL)
	default:
		return errors.New("unknown notification type")
	}
}

func validateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("webhook URL must start with http:// or https://")
	}
	return nil
}
