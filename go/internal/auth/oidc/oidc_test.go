package oidc_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/idsproject/emma/internal/auth/oidc"
)

// provider is a minimal OpenID Connect issuer for tests.
type provider struct {
	srv     *httptest.Server
	key     *rsa.PrivateKey
	claims  map[string]any
	gotPKCE string
}

func newProvider(t *testing.T) *provider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &provider{key: key}
	mux := http.NewServeMux()
	p.srv = httptest.NewServer(mux)
	t.Cleanup(p.srv.Close)
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                p.srv.URL,
			"authorization_endpoint":                p.srv.URL + "/authorize",
			"token_endpoint":                        p.srv.URL + "/token",
			"jwks_uri":                              p.srv.URL + "/jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		p.gotPKCE = r.PostForm.Get("code_verifier")
		signer, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "k1"}}, nil)
		payload, _ := json.Marshal(p.claims)
		jws, _ := signer.Sign(payload)
		idt, _ := jws.CompactSerialize()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": idt, "expires_in": 300})
	})
	return p
}

func (p *provider) setClaims(nonce string, extra map[string]any) {
	p.claims = map[string]any{
		"iss": p.srv.URL, "aud": "emma", "sub": "s1", "nonce": nonce,
		"iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(),
	}
	for k, v := range extra {
		p.claims[k] = v
	}
}

func TestFlow(t *testing.T) {
	p := newProvider(t)
	c := oidc.New(oidc.Config{IssuerURL: p.srv.URL, ClientID: "emma", ClientSecret: "secret"})
	ctx := context.Background()
	start, err := c.AuthCodeURL(ctx, "https://emma.example/users/auth/oidc/callback")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(start.URL)
	q := u.Query()
	if q.Get("state") != start.State || q.Get("nonce") != start.Nonce || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		t.Errorf("authorization URL lacks state/nonce/PKCE: %s", start.URL)
	}
	if q.Get("scope") != "openid email profile org.cilogon.userinfo" {
		t.Errorf("scope = %q", q.Get("scope"))
	}

	p.setClaims(start.Nonce, map[string]any{"eppn": "Jane@Example.EDU", "given_name": "Jane", "family_name": "Doe"})
	claims, err := c.Exchange(ctx, "https://emma.example/users/auth/oidc/callback", "code", start.Verifier, start.Nonce)
	if err != nil {
		t.Fatal(err)
	}
	if p.gotPKCE != start.Verifier {
		t.Error("PKCE verifier not sent")
	}
	if claims.UID() != "jane@example.edu" {
		t.Errorf("UID = %q", claims.UID())
	}
	if a := claims.Affiliations(); len(a) != 1 || a[0] != "member@example.edu" {
		t.Errorf("inferred affiliations = %v", a)
	}

	// Wrong nonce.
	if _, err := c.Exchange(ctx, "https://emma.example/cb", "code", start.Verifier, "other"); err == nil {
		t.Error("nonce mismatch accepted")
	}
	// Missing eppn.
	p.setClaims(start.Nonce, nil)
	if _, err := c.Exchange(ctx, "https://emma.example/cb", "code", start.Verifier, start.Nonce); !errors.Is(err, oidc.ErrMissingEPPN) {
		t.Errorf("missing eppn: %v", err)
	}
}

func TestAffiliations(t *testing.T) {
	c := &oidc.Claims{EPPN: "a@b.edu", Affiliation: "staff@b.edu; member@b.edu;"}
	if got := c.Affiliations(); len(got) != 2 || got[0] != "staff@b.edu" || got[1] != "member@b.edu" {
		t.Errorf("Affiliations = %v", got)
	}
}
