package netguard

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWhichAddressesAreDialled(t *testing.T) {
	private := []string{"127.0.0.1:80", "10.0.0.1:443", "192.168.1.1:80", "100.64.0.1:80", "[::1]:80", "[fd00::1]:80", "[::ffff:127.0.0.1]:80"}
	never := []string{"169.254.169.254:80", "[fe80::1]:80", "0.0.0.0:80", "224.0.0.1:80"}
	public := []string{"93.184.216.34:443", "[2606:4700::1111]:443"}
	for _, address := range private {
		assert.Error(t, check(address, false), address)
		assert.NoError(t, check(address, true), address)
	}
	for _, address := range never {
		assert.Error(t, check(address, false), address)
		assert.Error(t, check(address, true), address)
	}
	for _, address := range public {
		assert.NoError(t, check(address, false), address)
	}
}

func TestTransportGuardsRedirectsToo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", http.StatusFound)
	}))
	defer server.Close()

	_, err := (&http.Client{Transport: Transport(false)}).Get(server.URL)
	require.ErrorContains(t, err, "not an allowed address")
	_, err = (&http.Client{Transport: Transport(true)}).Get(server.URL)
	require.ErrorContains(t, err, "169.254.169.254, which is not an allowed address")
}
