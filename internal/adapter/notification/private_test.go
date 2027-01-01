package notification

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/common/statusnormalizer"
	"github.com/yash492/statusy/internal/domain/notifications"
)

func TestNotificationsStayOffThePrivateNetworkUnlessAllowed(t *testing.T) {
	var reached int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached++
		_, _ = w.Write([]byte(`{"id":"1"}`))
	}))
	defer server.Close()
	config, _ := json.Marshal(map[string]string{"url": server.URL, "webhook_url": server.URL})
	types := []notifications.NotificationType{
		notifications.NotificationTypeSlack,
		notifications.NotificationTypeDiscord,
		notifications.NotificationTypeWebhook,
		notifications.NotificationTypeSolarwindsIncidentResponse,
	}
	send := func(allowPrivate bool, kind notifications.NotificationType) error {
		notifier := NewHttpNotifier(slog.New(slog.DiscardHandler), allowPrivate)
		notifier.client.SetRetryCount(0)
		_, err := notifier.send(t.Context(), notifications.ViewNotification{Type: kind, Config: config}, AlertData{Status: statusnormalizer.IncidentStatusResolved, Title: "t", ServiceName: "s"}, "")
		return err
	}
	for _, kind := range types {
		assert.ErrorContains(t, send(false, kind), "not an allowed address", kind)
	}
	assert.Zero(t, reached)
	for _, kind := range types {
		require.NoError(t, send(true, kind), kind)
	}
	assert.Equal(t, len(types), reached)
}
