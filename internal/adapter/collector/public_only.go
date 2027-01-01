package collector

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"

	"resty.dev/v3"
)

// sharedAddresses is the carrier-grade NAT range, which netip does not count as private.
var sharedAddresses = netip.MustParsePrefix("100.64.0.0/10")

// PublicOnly keeps the client away from this machine and its network, so that a
// status page cannot send requests there by a redirect or its DNS records. A
// proxy set in the environment is still reached, and then decides what it allows.
func PublicOnly(client *resty.Client) *resty.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	direct := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	guarded := *direct
	guarded.Control = refusePrivate

	proxies := proxyAddresses()
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if proxies[addr] {
			return direct.DialContext(ctx, network, addr)
		}
		return guarded.DialContext(ctx, network, addr)
	}
	return client.SetTransport(transport)
}

// refusePrivate runs after the name is resolved, so it sees the address dialled.
func refusePrivate(_, address string, _ syscall.RawConn) error {
	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := addrPort.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || sharedAddresses.Contains(ip) {
		return fmt.Errorf("refusing to connect to %s, which is not a public address", ip)
	}
	return nil
}

// proxyAddresses returns the host:port of each proxy the environment names.
func proxyAddresses() map[string]bool {
	addresses := map[string]bool{}
	for _, scheme := range []string{"http", "https"} {
		req := &http.Request{URL: &url.URL{Scheme: scheme, Host: "status.example.com"}}
		proxy, err := http.ProxyFromEnvironment(req)
		if err != nil || proxy == nil {
			continue
		}
		port := proxy.Port()
		if port == "" {
			port = map[string]string{"http": "80", "https": "443", "socks5": "1080", "socks5h": "1080"}[proxy.Scheme]
		}
		addresses[net.JoinHostPort(proxy.Hostname(), port)] = true
	}
	return addresses
}
