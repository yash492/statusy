// Package netguard keeps outgoing requests away from addresses they have no business at.
package netguard

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// sharedAddresses is the carrier-grade NAT range, which netip does not count as private.
var sharedAddresses = netip.MustParsePrefix("100.64.0.0/10")

// Transport connects only to public addresses. With allowPrivate it also
// connects to this machine and private networks, but never to link-local
// addresses, where cloud hosts serve their credentials. It checks the address
// dialled, so neither a redirect nor a DNS record gets around it. A proxy set in
// the environment is still reached, and then decides what it allows.
func Transport(allowPrivate bool) *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	direct := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	guarded := *direct
	guarded.Control = func(_, address string, _ syscall.RawConn) error {
		return check(address, allowPrivate)
	}

	proxies := proxyAddresses()
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if proxies[addr] {
			return direct.DialContext(ctx, network, addr)
		}
		return guarded.DialContext(ctx, network, addr)
	}
	return transport
}

// check runs on the resolved address.
func check(address string, allowPrivate bool) error {
	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := addrPort.Addr().Unmap()
	public := ip.IsGlobalUnicast() && !ip.IsPrivate() && !sharedAddresses.Contains(ip)
	private := ip.IsLoopback() || ip.IsPrivate() || sharedAddresses.Contains(ip)
	if public || allowPrivate && private {
		return nil
	}
	return fmt.Errorf("refusing to connect to %s, which is not an allowed address", ip)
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
