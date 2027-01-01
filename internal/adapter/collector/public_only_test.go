package collector

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnlyPublicAddressesAreDialled(t *testing.T) {
	for _, address := range []string{"127.0.0.1:80", "10.0.0.1:443", "192.168.1.1:80", "169.254.169.254:80", "100.64.0.1:80", "0.0.0.0:80", "[::1]:80", "[fd00::1]:80", "[fe80::1]:80", "[::ffff:127.0.0.1]:80"} {
		assert.Error(t, refusePrivate("tcp", address, nil), address)
	}
	for _, address := range []string{"93.184.216.34:443", "[2606:4700::1111]:443"} {
		assert.NoError(t, refusePrivate("tcp", address, nil), address)
	}

	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the local server was reached")
	}))
	defer server.Close()
	_, err := PublicOnly(NewClient().SetRetryCount(0)).R().Get(server.URL)
	require.ErrorContains(t, err, "not a public address")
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
