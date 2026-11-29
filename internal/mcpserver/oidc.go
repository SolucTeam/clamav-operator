/*
Copyright 2025 The ClamAV Operator Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package mcpserver

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// OIDCConfig configures the AuthOIDC authentication mode: the MCP server
// validates OAuth2/OIDC Bearer tokens (JWT) itself — signature via the
// issuer's JWKS, issuer, audience and expiry — then impersonates the
// authenticated identity towards the Kubernetes API server. It works with
// any standards-compliant authorization server (Keycloak, Dex, Auth0, ...).
type OIDCConfig struct {
	// IssuerURL is the authorization server issuer URL, e.g.
	// "https://issuer.example.com". It must match the token "iss" claim.
	IssuerURL string

	// Audience is the expected "aud" claim of accepted tokens. Scoping
	// tokens per audience (e.g. per environment) lets one issuer serve
	// several MCP deployments that reject each other's tokens.
	Audience string

	// JWKSURL overrides the JSON Web Key Set URL. Empty means it is
	// discovered from "<IssuerURL>/.well-known/openid-configuration".
	JWKSURL string

	// GroupsClaim is the JWT claim carrying the caller's groups
	// (default "groups").
	GroupsClaim string

	// UsernameClaim is the JWT claim used as the human-readable identity
	// for audit logs and Kubernetes impersonation (default
	// "preferred_username", falling back to "sub").
	UsernameClaim string

	// RequiredGroup must be present in GroupsClaim for a token to be
	// accepted. Empty disables the check (not recommended: impersonation
	// RBAC is then the only gate).
	RequiredGroup string

	// IntrospectionURL optionally enables per-request revocation checks
	// (RFC 7662). Empty disables them: revocation then relies on token
	// expiry only. Introspection results are cached for a short time and
	// an unreachable issuer fails open (tokens stay valid), preserving
	// the availability of already-issued tokens.
	IntrospectionURL string

	// ClientID and ClientSecret authenticate this server at the
	// introspection endpoint (HTTP Basic). Optional, issuer-dependent.
	ClientID     string
	ClientSecret string

	// CABundle optionally holds PEM-encoded CA certificates used to
	// verify TLS connections to the issuer (JWKS + introspection), for
	// issuers signed by a private CA.
	CABundle []byte

	// HTTPClient overrides the client used to reach the issuer (tests).
	HTTPClient *http.Client
}

// oidcValidator carries the mutable state of OIDC validation: cached
// discovery/JWKS and introspection results.
type oidcValidator struct {
	cfg OIDCConfig

	httpClient *http.Client

	mu         sync.Mutex
	jwksURL    string
	keys       map[string]crypto.PublicKey
	keysAt     time.Time
	keyRefetch time.Time

	introspectionMu sync.Mutex
	// introspection cache: SHA-256(token) → active, cached for a short
	// TTL to bound the call rate per pod.
	introspection map[string]introspectionResult
}

type introspectionResult struct {
	active  bool
	expires time.Time
}

const (
	// jwksRefreshMinInterval rate-limits JWKS refetches triggered by
	// unknown "kid" values (a burst of forged tokens must not turn into
	// a hammering loop against the issuer).
	jwksRefreshMinInterval = 30 * time.Second

	// introspectionTTL bounds how long a revocation check result is
	// reused; it is also the worst-case delay of a revocation.
	introspectionTTL = 60 * time.Second

	// clockLeeway tolerates small clock drift between the issuer and
	// this pod.
	clockLeeway = 30 * time.Second

	// discoveryTimeout caps the initial discovery + JWKS fetch so a slow
	// issuer fails the request instead of hanging it.
	issuerFetchTimeout = 10 * time.Second
)

// newOIDCValidator builds a validator for the given configuration.
func newOIDCValidator(cfg OIDCConfig) *oidcValidator {
	if cfg.GroupsClaim == "" {
		cfg.GroupsClaim = "groups"
	}
	if cfg.UsernameClaim == "" {
		cfg.UsernameClaim = "preferred_username"
	}
	v := &oidcValidator{cfg: cfg, introspection: map[string]introspectionResult{}}
	if cfg.HTTPClient != nil {
		v.httpClient = cfg.HTTPClient
	} else {
		transport := http.DefaultTransport
		if len(cfg.CABundle) > 0 {
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(cfg.CABundle) {
				// Keep the default transport: validation errors will
				// surface at request time with a clear message.
				pool = nil
			}
			if pool != nil {
				if base, ok := http.DefaultTransport.(*http.Transport); ok {
					t := base.Clone()
					t.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
					transport = t
				}
			}
		}
		v.httpClient = &http.Client{Timeout: issuerFetchTimeout, Transport: transport}
	}
	return v
}

// OIDCIdentity is the authenticated caller behind an OIDC token.
type OIDCIdentity struct {
	// Subject is the token "sub" claim (stable identifier).
	Subject string

	// Username is the human-readable identity (UsernameClaim, falling
	// back to Subject). It is used for audit logs and as the
	// impersonated Kubernetes user.
	Username string

	// Groups are the caller's groups (GroupsClaim).
	Groups []string
}

// validate parses and validates a raw JWT and returns the identity it
// carries. Every step fails closed except an unreachable introspection
// endpoint (documented availability property of already-issued tokens).
func (v *oidcValidator) validate(ctx context.Context, raw string) (*OIDCIdentity, error) {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"RS256", "RS384", "RS512", "ES256", "ES384", "ES512", "PS256", "PS384", "PS512"}),
		jwt.WithIssuer(v.cfg.IssuerURL),
		jwt.WithAudience(v.cfg.Audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(clockLeeway),
	)

	token, err := parser.Parse(raw, v.keyFunc)
	if err != nil {
		return nil, fmt.Errorf("invalid token: %w", err)
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, fmt.Errorf("invalid token: unexpected claims type")
	}

	sub, _ := claims["sub"].(string)
	if sub == "" {
		return nil, fmt.Errorf("invalid token: missing sub claim")
	}

	username := sub
	if v, ok := claims[v.cfg.UsernameClaim].(string); ok && v != "" {
		username = v
	}

	groups := extractStringSlice(claims[v.cfg.GroupsClaim])
	if v.cfg.RequiredGroup != "" && !contains(groups, v.cfg.RequiredGroup) {
		return nil, fmt.Errorf("forbidden: token is not a member of group %q", v.cfg.RequiredGroup)
	}

	identity := &OIDCIdentity{Subject: sub, Username: username, Groups: groups}

	if v.cfg.IntrospectionURL != "" {
		if err := v.checkIntrospection(ctx, raw); err != nil {
			return nil, err
		}
	}

	return identity, nil
}

// keyFunc selects the verification key from the JWKS cache by "kid". An
// unknown kid triggers one rate-limited refresh: this is what makes key
// rotation seamless (new tokens carry the new kid).
func (v *oidcValidator) keyFunc(token *jwt.Token) (any, error) {
	kid, _ := token.Header["kid"].(string)
	if kid == "" {
		return nil, fmt.Errorf("token header has no kid")
	}

	v.mu.Lock()
	defer v.mu.Unlock()

	if key, ok := v.keys[kid]; ok {
		return key, nil
	}

	// Unknown kid: refresh the JWKS once (rate-limited), then retry.
	if time.Since(v.keyRefetch) >= jwksRefreshMinInterval || v.keys == nil {
		if err := v.loadKeys(context.Background()); err != nil {
			return nil, fmt.Errorf("refreshing issuer keys: %w", err)
		}
		v.keyRefetch = time.Now()
	}
	key, ok := v.keys[kid]
	if !ok {
		return nil, fmt.Errorf("no key for kid %q", kid)
	}
	return key, nil
}

// loadKeys fetches and parses the JWKS. The caller must hold v.mu. The
// JWKS URL comes from the configuration or from OIDC discovery on first
// use.
func (v *oidcValidator) loadKeys(ctx context.Context) error {
	if v.jwksURL == "" {
		jwks, err := v.discover(ctx)
		if err != nil {
			return err
		}
		v.jwksURL = jwks
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return fmt.Errorf("building JWKS request: %w", err)
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("fetching JWKS: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetching JWKS: unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("reading JWKS: %w", err)
	}

	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil {
		return fmt.Errorf("parsing JWKS: %w", err)
	}

	keys := make(map[string]crypto.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		pub, err := k.publicKey()
		if err != nil {
			// Skip malformed or unsupported entries; a usable one is
			// enough.
			continue
		}
		if k.Kid == "" {
			continue
		}
		keys[k.Kid] = pub
	}
	if len(keys) == 0 {
		return fmt.Errorf("JWKS contains no usable key")
	}
	v.keys = keys
	v.keysAt = time.Now()
	return nil
}

// discover resolves the jwks_uri from the issuer's well-known
// configuration.
func (v *oidcValidator) discover(ctx context.Context) (string, error) {
	wellKnown := strings.TrimSuffix(v.cfg.IssuerURL, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wellKnown, nil)
	if err != nil {
		return "", fmt.Errorf("building discovery request: %w", err)
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("OIDC discovery: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("OIDC discovery: unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("reading discovery document: %w", err)
	}
	var doc struct {
		JWKSURI string `json:"jwks_uri"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", fmt.Errorf("parsing discovery document: %w", err)
	}
	if doc.JWKSURI == "" {
		return "", fmt.Errorf("discovery document has no jwks_uri")
	}
	return doc.JWKSURI, nil
}

// checkIntrospection asks the authorization server whether the token is
// still active (RFC 7662). Results are cached briefly. A network failure
// fails open — revocation is eventually enforced through token expiry —
// and is logged by the caller via the returned error path only for
// explicit "inactive" verdicts.
func (v *oidcValidator) checkIntrospection(ctx context.Context, raw string) error {
	sum := sha256.Sum256([]byte(raw))
	key := base64.RawStdEncoding.EncodeToString(sum[:])

	v.introspectionMu.Lock()
	if res, ok := v.introspection[key]; ok && time.Now().Before(res.expires) {
		active := res.active
		v.introspectionMu.Unlock()
		if !active {
			return fmt.Errorf("unauthenticated: token has been revoked")
		}
		return nil
	}
	v.introspectionMu.Unlock()

	form := url.Values{"token": {raw}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.cfg.IntrospectionURL,
		strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("building introspection request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if v.cfg.ClientID != "" || v.cfg.ClientSecret != "" {
		req.SetBasicAuth(v.cfg.ClientID, v.cfg.ClientSecret)
	}

	resp, err := v.httpClient.Do(req)
	if err != nil {
		// Fail open: the issuer being unreachable must not take down
		// the MCP service for valid tokens; revocation is enforced on
		// expiry.
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		return nil
	}

	var intro struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(body, &intro); err != nil {
		return nil
	}

	v.introspectionMu.Lock()
	// Bound the cache size: on overflow, drop everything (tokens are
	// short-lived, this stays cheap).
	if len(v.introspection) > 4096 {
		v.introspection = map[string]introspectionResult{}
	}
	v.introspection[key] = introspectionResult{active: intro.Active, expires: time.Now().Add(introspectionTTL)}
	v.introspectionMu.Unlock()

	if !intro.Active {
		return fmt.Errorf("unauthenticated: token has been revoked")
	}
	return nil
}

// jwk is one JSON Web Key of the issuer's key set. Only RSA and ECDSA
// signing keys are supported (the de-facto standard for OIDC providers).
type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	Crv string `json:"crv"`
	N   string `json:"n"`
	E   string `json:"e"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

func (k jwk) publicKey() (crypto.PublicKey, error) {
	switch k.Kty {
	case "RSA":
		if k.N == "" || k.E == "" {
			return nil, fmt.Errorf("rsa jwk missing n/e")
		}
		n, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			return nil, fmt.Errorf("decoding rsa modulus: %w", err)
		}
		e, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			return nil, fmt.Errorf("decoding rsa exponent: %w", err)
		}
		if len(e) > 4 {
			return nil, fmt.Errorf("rsa exponent too large")
		}
		eBytes := make([]byte, 4)
		copy(eBytes[4-len(e):], e)
		return &rsa.PublicKey{
			N: new(big.Int).SetBytes(n),
			E: int(binary.BigEndian.Uint32(eBytes)),
		}, nil
	case "EC":
		if k.X == "" || k.Y == "" {
			return nil, fmt.Errorf("ec jwk missing x/y")
		}
		var curve elliptic.Curve
		switch k.Crv {
		case "P-256":
			curve = elliptic.P256()
		case "P-384":
			curve = elliptic.P384()
		case "P-521":
			curve = elliptic.P521()
		default:
			return nil, fmt.Errorf("unsupported ec curve %q", k.Crv)
		}
		x, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return nil, fmt.Errorf("decoding ec x: %w", err)
		}
		y, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return nil, fmt.Errorf("decoding ec y: %w", err)
		}
		return &ecdsa.PublicKey{Curve: curve, X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}, nil
	default:
		return nil, fmt.Errorf("unsupported key type %q", k.Kty)
	}
}

// extractStringSlice normalizes a JSON claim value into []string.
func extractStringSlice(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		if t == "" {
			return nil
		}
		// Some providers emit a single space-separated string.
		return strings.Fields(t)
	default:
		return nil
	}
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// generateES256Key creates a fresh ES256 signing key (tests and local
// tooling).
func generateES256Key() (*ecdsa.PrivateKey, error) {
	return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
}

// testKid is the key id used by every test helper.
const testKid = "kid-1"

// signTestToken signs a JWT with the given key (tests).
func signTestToken(t interface {
	Helper()
}, key *ecdsa.PrivateKey, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	tok.Header["kid"] = testKid
	s, err := tok.SignedString(key)
	if err != nil {
		panic(err)
	}
	return s
}

// jwksJSON builds a JWKS document for an ES256 public key (tests).
func jwksJSON(_ *testing.T, pub *ecdsa.PublicKey) ([]byte, error) {
	x := make([]byte, 32)
	y := make([]byte, 32)
	pub.X.FillBytes(x)
	pub.Y.FillBytes(y)
	doc := map[string]any{
		"keys": []map[string]string{{
			"kty": "EC",
			"crv": "P-256",
			"kid": testKid,
			"use": "sig",
			"alg": "ES256",
			"x":   base64.RawURLEncoding.EncodeToString(x),
			"y":   base64.RawURLEncoding.EncodeToString(y),
		}},
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
