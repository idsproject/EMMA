// Package oidc is the OpenID Connect relying party that replaces the
// OmniAuth Shibboleth strategy (lib/ext/omniauth/lib/omniauth/strategies/
// shibboleth.rb) for campus sign-in: the authorization code flow with PKCE,
// state and nonce checks against the issuer in OIDC_ISSUER_URL (CILogon by
// default).
//
// The Shibboleth header strategy is not ported: identity comes only from
// the verified ID token. Campus sign-in ships disabled (OIDC_ENABLED=false).
//
// TODO(Q6): revisit CILogon versus a self-hosted SATOSA proxy once members
// ask for campus sign-in.
package oidc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Provider is the OmniAuth provider name recorded in users.provider.
const Provider = "oidc"

// Scopes are the requested scopes (CILogon: org.cilogon.userinfo releases
// eppn and affiliation).
var Scopes = []string{gooidc.ScopeOpenID, "email", "profile", "org.cilogon.userinfo"}

// ErrMissingEPPN is returned when the ID token has no eppn claim (the
// Shibboleth strategy's "Missing header EPPN").
var ErrMissingEPPN = errors.New("missing eppn claim")

// ErrNoIDToken is returned when the token response has no ID token.
var ErrNoIDToken = errors.New("oidc: no id_token in token response")

// ErrNonce is returned when the ID token nonce does not match.
var ErrNonce = errors.New("oidc: nonce mismatch")

// Config configures the relying party.
type Config struct {
	IssuerURL    string
	ClientID     string
	ClientSecret string
}

// Client performs the authorization code flow. Provider discovery happens
// on first use, so an unreachable issuer does not prevent startup.
type Client struct {
	cfg Config

	mu       sync.Mutex
	provider *gooidc.Provider
}

// New returns a client for cfg.
func New(cfg Config) *Client {
	return &Client{cfg: cfg}
}

func (c *Client) discover(ctx context.Context) (*gooidc.Provider, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.provider != nil {
		return c.provider, nil
	}
	p, err := gooidc.NewProvider(ctx, c.cfg.IssuerURL)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery: %w", err)
	}
	c.provider = p
	return p, nil
}

func (c *Client) oauth2Config(p *gooidc.Provider, redirectURL string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     c.cfg.ClientID,
		ClientSecret: c.cfg.ClientSecret,
		Endpoint:     p.Endpoint(),
		RedirectURL:  redirectURL,
		Scopes:       Scopes,
	}
}

// Start holds the per-attempt secrets to keep in the session.
type Start struct {
	URL      string
	State    string
	Nonce    string
	Verifier string
}

// AuthCodeURL begins a sign-in: it returns the issuer URL to redirect to and
// the state, nonce and PKCE verifier to remember.
func (c *Client) AuthCodeURL(ctx context.Context, redirectURL string) (*Start, error) {
	p, err := c.discover(ctx)
	if err != nil {
		return nil, err
	}
	state := oauth2.GenerateVerifier()
	nonce := oauth2.GenerateVerifier()
	verifier := oauth2.GenerateVerifier()
	u := c.oauth2Config(p, redirectURL).AuthCodeURL(state,
		gooidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))
	return &Start{URL: u, State: state, Nonce: nonce, Verifier: verifier}, nil
}

// Claims are the ID token claims EMMA uses.
type Claims struct {
	Subject     string `json:"sub"`
	EPPN        string `json:"eppn"`
	Email       string `json:"email"`
	GivenName   string `json:"given_name"`
	FamilyName  string `json:"family_name"`
	Affiliation string `json:"affiliation"`
	Nonce       string `json:"nonce"`
}

// Exchange finishes a sign-in: it redeems code with the PKCE verifier and
// verifies the ID token (issuer, audience, expiry, signature and nonce).
func (c *Client) Exchange(ctx context.Context, redirectURL, code, verifier, nonce string) (*Claims, error) {
	p, err := c.discover(ctx)
	if err != nil {
		return nil, err
	}
	tok, err := c.oauth2Config(p, redirectURL).Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, fmt.Errorf("oidc token exchange: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok || raw == "" {
		return nil, ErrNoIDToken
	}
	idt, err := p.Verifier(&gooidc.Config{ClientID: c.cfg.ClientID}).Verify(ctx, raw)
	if err != nil {
		return nil, fmt.Errorf("oidc: verify id_token: %w", err)
	}
	var claims Claims
	if err := idt.Claims(&claims); err != nil {
		return nil, fmt.Errorf("oidc: claims: %w", err)
	}
	if nonce == "" || claims.Nonce != nonce {
		return nil, ErrNonce
	}
	if strings.TrimSpace(claims.EPPN) == "" {
		return nil, ErrMissingEPPN
	}
	return &claims, nil
}

// UID is the account name: the lowercased eppn (User.from_omniauth matches
// it against users.email).
func (c *Claims) UID() string {
	return strings.ToLower(strings.TrimSpace(c.EPPN))
}

// Affiliations are eduPersonScopedAffiliation values from the affiliation
// claim (semicolon-separated), else inferred as "member@<eppn scope>" as the
// Shibboleth strategy did.
func (c *Claims) Affiliations() []string {
	var out []string
	for a := range strings.SplitSeq(c.Affiliation, ";") {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	if len(out) == 0 {
		if _, scope, ok := strings.Cut(c.UID(), "@"); ok && scope != "" {
			out = []string{"member@" + scope}
		}
	}
	return out
}
