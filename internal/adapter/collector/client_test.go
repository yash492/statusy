package collector

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestClientOnlyAcceptsJSON(t *testing.T) {
	tests := map[string]struct {
		status      int
		contentType string
		wantErr     bool
	}{
		"json":                {200, "application/json; charset=utf-8", false},
		"html page":           {200, "text/html", true},
		"forbidden":           {403, "application/xml", true},
		"not found with json": {404, "application/problem+json", true},
		"rate limited":        {429, "application/json", true},
		"server error":        {500, "application/json", true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tt.contentType)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(`{"name":"ok"}`))
			}))
			defer server.Close()

			var result struct{ Name string }
			client := NewClient().SetRetryCount(0)
			_, err := client.R().SetResult(&result).Get(server.URL)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "ok", result.Name)
		})
	}
}

func TestClientRetriesServerErrors(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			w.WriteHeader(http.StatusInternalServerError)
		}
		_, _ = w.Write([]byte(`{"name":"ok"}`))
	}))
	defer server.Close()

	var result struct{ Name string }
	client := NewClient().SetRetryWaitTime(time.Millisecond).SetRetryMaxWaitTime(time.Millisecond)
	_, err := client.R().SetResult(&result).Get(server.URL)
	require.NoError(t, err)
	require.Equal(t, "ok", result.Name)
	require.Equal(t, 2, calls)
}

func TestClientGivesUpOnSilentServer(t *testing.T) {
	require.Positive(t, NewClient().Timeout())

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)

	client := NewClient().SetTimeout(50 * time.Millisecond).SetRetryCount(1).
		SetRetryWaitTime(time.Millisecond).SetRetryMaxWaitTime(time.Millisecond)
	start := time.Now()
	_, err := client.R().Get(server.URL)
	require.Error(t, err)
	require.Less(t, time.Since(start), 5*time.Second)
}
