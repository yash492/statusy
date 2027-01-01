package collector

import (
	"github.com/yash492/statusy/internal/common/netguard"
	"resty.dev/v3"
)

// PublicOnly keeps the client away from this machine and its network, so that a
// status page cannot send requests there by a redirect or its DNS records.
func PublicOnly(client *resty.Client) *resty.Client {
	return client.SetTransport(netguard.Transport(false))
}
