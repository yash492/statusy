package collector

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLocalAddressesAreRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the local server was reached")
	}))
	defer server.Close()
	_, err := PublicOnly(NewClient().SetRetryCount(0)).R().Get(server.URL)
	require.ErrorContains(t, err, "not an allowed address")
}

func TestHugeResponsesAreRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"x":"`))
		_, _ = w.Write(bytes.Repeat([]byte("a"), maxResponseBytes))
		_, _ = w.Write([]byte(`"}`))
	}))
	defer server.Close()
	var out map[string]any
	_, err := NewClient().SetRetryCount(0).R().SetResult(&out).Get(server.URL)
	require.ErrorContains(t, err, "exceeds the threshold limit")
}
