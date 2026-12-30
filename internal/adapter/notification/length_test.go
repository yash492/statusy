package notification

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/common/statusnormalizer"
	"resty.dev/v3"
)

func TestLongAlertsFitTheChannel(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = nil
		assert.NoError(t, json.Unmarshal(raw, &body))
		_, _ = w.Write([]byte(`{"id":"1"}`))
	}))
	defer server.Close()
	config, _ := json.Marshal(map[string]string{"webhook_url": server.URL})
	alert := AlertData{Status: statusnormalizer.IncidentStatusResolved, ServiceName: "AWS", Title: strings.Repeat("t", 300), Description: strings.Repeat("é", 5000), Link: "https://x/i"}

	discord := func(data AlertData) (title, description string) {
		_, err := newDiscordDispatcher(resty.New(), slog.New(slog.DiscardHandler)).Send(t.Context(), config, data, "")
		require.NoError(t, err)
		embed := body["embeds"].([]any)[0].(map[string]any)
		fields := embed["fields"].([]any)
		return embed["title"].(string), fields[len(fields)-1].(map[string]any)["value"].(string)
	}
	title, description := discord(alert)
	assert.Equal(t, 256, utf8.RuneCountInString(title))
	assert.Equal(t, 1024, utf8.RuneCountInString(description))
	assert.True(t, strings.HasSuffix(description, "é… [Read more](https://x/i)"), description[len(description)-40:])

	alert.Description = ""
	_, description = discord(alert)
	assert.NotEmpty(t, description)
	alert.Description = "short"
	_, description = discord(alert)
	assert.Equal(t, "short", description)

	alert.Description = strings.Repeat("d", 5000)
	_, err := newSlackDispatcher().Send(t.Context(), config, alert, "")
	require.NoError(t, err)
	blocks := body["blocks"].([]any)
	text := blocks[len(blocks)-1].(map[string]any)["text"].(map[string]any)["text"].(string)
	assert.Equal(t, 3000, utf8.RuneCountInString(text))
	assert.True(t, strings.HasSuffix(text, "d… <https://x/i|Read more>"))
}
