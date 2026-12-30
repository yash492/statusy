// Package oidc signs people in through an OpenID Connect provider.
package oidc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"github.com/yash492/statusy/internal/domain/signin"
	"golang.org/x/oauth2"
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

func (p *Provider) discover(providerURL string) (*gooidc.Provider, error) {
	p.mu.Lock()
	provider, url := p.cached, p.url
	p.mu.Unlock()
	if provider != nil && url == providerURL {
		return provider, nil
	}
	return p.fetch(providerURL)
}

func oauthConfig(s signin.OIDC, provider *gooidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     s.ClientID,
		ClientSecret: s.ClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  s.RedirectURL,
		Scopes:       []string{gooidc.ScopeOpenID, "email", "profile"},
	}
}

func (p *Provider) AuthURL(_ context.Context, s signin.OIDC, flow signin.Flow) (string, error) {
	provider, err := p.discover(s.ProviderURL)
	if err != nil {
		return "", err
	}
	return oauthConfig(s, provider).AuthCodeURL(flow.State,
		gooidc.Nonce(flow.Nonce), oauth2.S256ChallengeOption(flow.Verifier)), nil
}

type claims struct {
	Email string `json:"email"`
	// Some providers send "true" as a string.
	EmailVerified any    `json:"email_verified"`
	Name          string `json:"name"`
}

func (p *Provider) Exchange(ctx context.Context, s signin.OIDC, flow signin.Flow, code string) (signin.Identity, error) {
	var none signin.Identity
	provider, err := p.discover(s.ProviderURL)
	if err != nil {
		return none, err
	}
	ctx = gooidc.ClientContext(ctx, p.client)

	token, err := oauthConfig(s, provider).Exchange(ctx, code, oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		// The response body is left out: a provider may echo the client secret.
		if retrieve, ok := errors.AsType[*oauth2.RetrieveError](err); ok {
			return none, fmt.Errorf("code exchange refused: status %d", retrieve.Response.StatusCode)
		}
		return none, errors.New("code exchange failed")
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return none, errors.New("no id_token in the token response")
	}
	// Checks the signature, issuer, audience and expiry.
	idToken, err := provider.Verifier(&gooidc.Config{ClientID: s.ClientID}).Verify(ctx, raw)
	if err != nil {
		return none, fmt.Errorf("invalid id_token: %w", err)
	}
	if flow.Nonce == "" || idToken.Nonce != flow.Nonce {
		return none, errors.New("nonce does not match")
	}

	var c claims
	if err := idToken.Claims(&c); err != nil {
		return none, fmt.Errorf("invalid claims: %w", err)
	}
	if c.Email == "" || c.EmailVerified == nil {
		info, err := provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
		if err != nil {
			return none, errors.New("failed to get user info")
		}
		if info.Subject != idToken.Subject {
			return none, errors.New("user info is for someone else")
		}
		var more claims
		if err := info.Claims(&more); err != nil {
			return none, fmt.Errorf("invalid user info: %w", err)
		}
		// Email and its verification are taken together, from one place.
		c.Email, c.EmailVerified = more.Email, more.EmailVerified
		if c.Name == "" {
			c.Name = more.Name
		}
	}

	return signin.Identity{
		Email:         c.Email,
		EmailVerified: c.EmailVerified == true || c.EmailVerified == "true",
		Name:          c.Name,
	}, nil
}
