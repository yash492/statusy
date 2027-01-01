package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yash492/statusy/internal/common/netguard"
	"github.com/yash492/statusy/internal/common/statusnormalizer"
	"github.com/yash492/statusy/internal/domain/notifications"
	"resty.dev/v3"
)

// sendTimeout is per attempt, so that one silent receiver does not hold up the others.
const sendTimeout = 10 * time.Second

type ChannelDispatcher interface {
	Send(ctx context.Context, config json.RawMessage, data AlertData, prevExtID string) (string, error)
}

type HttpNotifier struct {
	client      *resty.Client
	lg          *slog.Logger
	dispatchers map[notifications.NotificationType]ChannelDispatcher
}

// NewHttpNotifier sends only to public addresses, unless allowPrivate is set,
// because anyone who can add a notification chooses where it goes.
func NewHttpNotifier(lg *slog.Logger, allowPrivate bool) *HttpNotifier {
	transport := netguard.Transport(allowPrivate)
	slackDispatcher := newSlackDispatcher()
	slackDispatcher.client.Transport = transport
	msTeamsDispatcher := newMsTeamsDispatcher(lg)
	msTeamsDispatcher.client = &http.Client{Transport: transport}

	client := resty.New()
	client.SetTransport(transport)
	client.SetTimeout(sendTimeout)
	client.SetRetryCount(3)
	client.SetRetryWaitTime(1 * time.Second)
	client.SetRetryMaxWaitTime(5 * time.Second)
	client.AddRetryConditions(func(resp *resty.Response, err error) bool {
		return err != nil || (resp != nil && resp.StatusCode() >= 500)
	})

	h := &HttpNotifier{
		client: client,
		lg:     lg,
	}

	h.dispatchers = map[notifications.NotificationType]ChannelDispatcher{
		notifications.NotificationTypeSlack:                      slackDispatcher,
		notifications.NotificationTypeDiscord:                    newDiscordDispatcher(client, lg),
		notifications.NotificationTypeMsTeams:                    msTeamsDispatcher,
		notifications.NotificationTypePagerDuty:                  newPagerDutyDispatcher(client),
		notifications.NotificationTypeSolarwindsIncidentResponse: newSolarwindsDispatcher(client),
		notifications.NotificationTypeWebhook:                    newWebhookDispatcher(client),
	}

	return h
}

// Ensure HttpNotifier implements notifications.Notifier interface
var _ notifications.Notifier = &HttpNotifier{}

type AlertData struct {
	AlertID     uint
	UpdateID    uint
	Title       string
	Status      statusnormalizer.NormalizedStatus
	Description string
	ServiceName string
	Components  []notifications.NotificationComponent
	Link        string
	UpdatedAt   time.Time
	StartTime   *time.Time
	EndTime     *time.Time
	AlertType   notifications.AlertType
}

func (h *HttpNotifier) SendIncident(
	ctx context.Context,
	ch notifications.ViewNotification,
	details notifications.IncidentNotificationDetails,
	prevExtID string,
) (string, error) {
	data := AlertData{
		AlertID:     details.IncidentID,
		UpdateID:    details.UpdateID,
		Title:       details.Title,
		Status:      statusnormalizer.ParseIncidentStatus(details.Status),
		Description: details.Description,
		ServiceName: details.ServiceName,
		Components:  details.Components,
		Link:        details.Link,
		UpdatedAt:   details.UpdatedAt,
		AlertType:   notifications.AlertTypeIncident,
	}
	return h.send(ctx, ch, data, prevExtID)
}

func (h *HttpNotifier) SendMaintenance(
	ctx context.Context,
	ch notifications.ViewNotification,
	details notifications.MaintenanceNotificationDetails,
	prevExtID string,
) (string, error) {
	data := AlertData{
		AlertID:     details.MaintenanceID,
		UpdateID:    details.UpdateID,
		Title:       details.Title,
		Status:      statusnormalizer.ParseMaintenanceStatus(details.Status),
		Description: details.Description,
		ServiceName: details.ServiceName,
		Components:  details.Components,
		Link:        details.Link,
		UpdatedAt:   details.UpdatedAt,
		StartTime:   &details.StartTime,
		EndTime:     &details.EndTime,
		AlertType:   notifications.AlertTypeScheduledMaintenance,
	}
	return h.send(ctx, ch, data, prevExtID)
}

func (h *HttpNotifier) send(
	ctx context.Context,
	ch notifications.ViewNotification,
	data AlertData,
	prevExtID string,
) (string, error) {
	dispatcher, ok := h.dispatchers[ch.Type]
	if !ok {
		return "", fmt.Errorf("unsupported notification channel type: %s", ch.Type)
	}

	return dispatcher.Send(ctx, ch.Config, data, prevExtID)
}

func getColor(status statusnormalizer.NormalizedStatus) (string, int) {
	if status.IsResolved() {
		return "#2EB886", 3061894
	}
	if status.IsInitial() {
		return "#E03E3E", 14696000
	}
	return "#FFA500", 16753920
}

// shorten cuts text to limit characters, ending with more when it had to.
func shorten(text string, limit int, more string) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	end := "…" + more
	keep := max(0, limit-utf8.RuneCountInString(end))
	return strings.TrimSpace(string([]rune(text)[:keep])) + end
}

func formatComponents(components []notifications.NotificationComponent) string {
	if len(components) == 0 {
		return "None"
	}
	var compStrings []string
	for _, c := range components {
		if c.GroupName != nil && *c.GroupName != "" {
			compStrings = append(compStrings, fmt.Sprintf("%s: %s", *c.GroupName, c.Name))
		} else {
			compStrings = append(compStrings, c.Name)
		}
	}
	if len(compStrings) <= 5 {
		return strings.Join(compStrings, ", ")
	}
	return fmt.Sprintf("%s, and %d more", strings.Join(compStrings[:5], ", "), len(compStrings)-5)
}
