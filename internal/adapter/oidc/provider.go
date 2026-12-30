// Package oidc signs people in through an OpenID Connect provider.
package oidc

import (
	"context"
	"net/http"
	"sync"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"github.com/yash492/statusy/internal/domain/signin"
)

var _ signin.Provider = &Provider{}

type Provider struct {
	client *http.Client

	mu sync.Mutex
	// The last provider discovered, so the public login route does not fetch its
	// document on every visit.
	url    string
	cached *gooidc.Provider
}

func New() *Provider {
	return &Provider{client: &http.Client{Timeout: 10 * time.Second}}
}

// context carries the client. The library keeps it to refresh signing keys, so
// it must not be a request's.
func (p *Provider) context() context.Context {
	return gooidc.ClientContext(context.Background(), p.client)
}

// Check always fetches, and replaces what is cached.
func (p *Provider) Check(_ context.Context, providerURL string) error {
	_, err := p.fetch(providerURL)
	return err
}

func (p *Provider) fetch(providerURL string) (*gooidc.Provider, error) {
	provider, err := gooidc.NewProvider(p.context(), providerURL)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.url, p.cached = providerURL, provider
	return provider, nil
}
