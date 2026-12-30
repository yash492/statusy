package passkey

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewNormalizesDefaultPort(t *testing.T) {
	for _, tc := range []struct {
		rootURL string
		rpID    string
		origin  string
	}{
		{"https://status.example.com:443", "status.example.com", "https://status.example.com"},
		{"http://status.example.com:80", "status.example.com", "http://status.example.com"},
		{"https://status.example.com:8443", "status.example.com", "https://status.example.com:8443"},
		{"http://localhost:8095", "localhost", "http://localhost:8095"},
	} {
		t.Run(tc.rootURL, func(t *testing.T) {
			p, err := New(tc.rootURL)
			require.NoError(t, err)
			assert.Equal(t, tc.rpID, p.web.Config.RPID)
			assert.Equal(t, []string{tc.origin}, p.web.Config.RPOrigins)
		})
	}

	// go-webauthn rejects IP addresses as RPID, so check IPv6 handling directly.
	for _, tc := range []struct {
		rootURL string
		origin  string
	}{
		{"https://[::1]:443", "https://[::1]"},
		{"http://[::1]:80", "http://[::1]"},
		{"https://[::1]:8443", "https://[::1]:8443"},
		{"http://[::1]", "http://[::1]"},
	} {
		t.Run("origin/"+tc.rootURL, func(t *testing.T) {
			u, err := url.Parse(tc.rootURL)
			require.NoError(t, err)
			assert.Equal(t, tc.origin, rpOrigin(u))
		})
	}
}
