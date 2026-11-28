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
	"context"
	"crypto/ecdsa"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// oidcTestIssuer spins up an issuer stub: an OIDC discovery document and a
// JWKS endpoint serving the given ES256 key, plus an optional RFC 7662
// introspection endpoint. It returns the validator bound to it and the
// introspection recorder.
type oidcTestIssuer struct {
	server       *httptest.Server
	revoked      map[string]bool // raw token → inactive
	introspected []string        // raw tokens received by the introspection endpoint
}

func startOIDCTestIssuer(t *testing.T, key *ecdsa.PrivateKey, withIntrospection bool) (*oidcTestIssuer, error) {
	t.Helper()

	jwks, err := jwksJSON(t, &key.PublicKey)
	if err != nil {
		return nil, err
	}

	iss := &oidcTestIssuer{revoked: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"issuer":"` + iss.server.URL + `","jwks_uri":"` + iss.server.URL + `/jwks"}`))
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwks)
	})
	if withIntrospection {
		mux.HandleFunc("/introspect", func(w http.ResponseWriter, r *http.Request) {
			if err := r.ParseForm(); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			raw := r.FormValue("token")
			iss.introspected = append(iss.introspected, raw)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"active":` + boolJSON(!iss.revoked[raw]) + `}`))
		})
	}

	iss.server = httptest.NewServer(mux)
	t.Cleanup(iss.server.Close)
	return iss, nil
}

// revoke marks a raw token as inactive at the introspection endpoint.
func (iss *oidcTestIssuer) revoke(raw string) { iss.revoked[raw] = true }

func boolJSON(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// validClaims builds a fresh, well-formed token claim set.
func validClaims() jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{
		"iss":                "",            // filled by the caller (issuer URL)
		"aud":                "clamav-test", // filled by the caller if needed
		"sub":                "user-123",
		"preferred_username": "alice",
		"groups":             []any{"clamav-mcp-users", "other"},
		"exp":                now.Add(10 * time.Minute).Unix(),
		"iat":                now.Add(-time.Minute).Unix(),
	}
}

func TestOIDCValidateSuccess(t *testing.T) {
	key, err := generateES256Key()
	if err != nil {
		t.Fatal(err)
	}
	iss, err := startOIDCTestIssuer(t, key, false)
	if err != nil {
		t.Fatal(err)
	}
	claims := validClaims()
	claims["iss"] = iss.server.URL
	claims["aud"] = "clamav-test"
	token := signTestToken(t, key, claims)

	v := newOIDCValidator(OIDCConfig{IssuerURL: iss.server.URL, Audience: "clamav-test", RequiredGroup: "clamav-mcp-users"})
	identity, err := v.validate(context.Background(), token)
	if err != nil {
		t.Fatalf("validate() error = %v", err)
	}
	if identity.Subject != "user-123" {
		t.Errorf("Subject = %q, want user-123", identity.Subject)
	}
	if identity.Username != "alice" {
		t.Errorf("Username = %q, want alice", identity.Username)
	}
	if !contains(identity.Groups, "clamav-mcp-users") {
		t.Errorf("Groups = %v, want clamav-mcp-users", identity.Groups)
	}
}

func TestOIDCValidateWrongAudience(t *testing.T) {
	key, err := generateES256Key()
	if err != nil {
		t.Fatal(err)
	}
	iss, err := startOIDCTestIssuer(t, key, false)
	if err != nil {
		t.Fatal(err)
	}
	claims := validClaims()
	claims["iss"] = iss.server.URL
	claims["aud"] = "another-env"
	token := signTestToken(t, key, claims)

	v := newOIDCValidator(OIDCConfig{IssuerURL: iss.server.URL, Audience: "clamav-test"})
	if _, err := v.validate(context.Background(), token); err == nil {
		t.Fatal("validate() succeeded for a foreign-audience token, want error")
	}
}

func TestOIDCValidateExpired(t *testing.T) {
	key, err := generateES256Key()
	if err != nil {
		t.Fatal(err)
	}
	iss, err := startOIDCTestIssuer(t, key, false)
	if err != nil {
		t.Fatal(err)
	}
	claims := validClaims()
	claims["iss"] = iss.server.URL
	claims["aud"] = "clamav-test"
	claims["exp"] = time.Now().Add(-2 * clockLeeway).Unix() // beyond the leeway
	token := signTestToken(t, key, claims)

	v := newOIDCValidator(OIDCConfig{IssuerURL: iss.server.URL, Audience: "clamav-test"})
	if _, err := v.validate(context.Background(), token); err == nil {
		t.Fatal("validate() succeeded for an expired token, want error")
	}
}

func TestOIDCValidateMissingRequiredGroup(t *testing.T) {
	key, err := generateES256Key()
	if err != nil {
		t.Fatal(err)
	}
	iss, err := startOIDCTestIssuer(t, key, false)
	if err != nil {
		t.Fatal(err)
	}
	claims := validClaims()
	claims["iss"] = iss.server.URL
	claims["aud"] = "clamav-test"
	claims["groups"] = []any{"other-only"}
	token := signTestToken(t, key, claims)

	v := newOIDCValidator(OIDCConfig{IssuerURL: iss.server.URL, Audience: "clamav-test", RequiredGroup: "clamav-mcp-users"})
	if _, err := v.validate(context.Background(), token); err == nil {
		t.Fatal("validate() succeeded without the required group, want error")
	} else if !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("error = %v, want a forbidden message", err)
	}
}

func TestOIDCValidateForgedSignature(t *testing.T) {
	key, err := generateES256Key()
	if err != nil {
		t.Fatal(err)
	}
	other, err := generateES256Key()
	if err != nil {
		t.Fatal(err)
	}
	iss, err := startOIDCTestIssuer(t, key, false)
	if err != nil {
		t.Fatal(err)
	}
	claims := validClaims()
	claims["iss"] = iss.server.URL
	claims["aud"] = "clamav-test"
	// Signed by a key the issuer never published.
	token := signTestToken(t, other, claims)

	v := newOIDCValidator(OIDCConfig{IssuerURL: iss.server.URL, Audience: "clamav-test"})
	if _, err := v.validate(context.Background(), token); err == nil {
		t.Fatal("validate() succeeded for a forged token, want error")
	}
}

func TestOIDCValidateWrongIssuer(t *testing.T) {
	key, err := generateES256Key()
	if err != nil {
		t.Fatal(err)
	}
	iss, err := startOIDCTestIssuer(t, key, false)
	if err != nil {
		t.Fatal(err)
	}
	claims := validClaims()
	claims["iss"] = "https://evil.example.com"
	claims["aud"] = "clamav-test"
	token := signTestToken(t, key, claims)

	v := newOIDCValidator(OIDCConfig{IssuerURL: iss.server.URL, Audience: "clamav-test"})
	if _, err := v.validate(context.Background(), token); err == nil {
		t.Fatal("validate() succeeded for a foreign-issuer token, want error")
	}
}

func TestOIDCIntrospectionRevoked(t *testing.T) {
	key, err := generateES256Key()
	if err != nil {
		t.Fatal(err)
	}
	iss, err := startOIDCTestIssuer(t, key, true)
	if err != nil {
		t.Fatal(err)
	}

	claims := validClaims()
	claims["iss"] = iss.server.URL
	claims["aud"] = "clamav-test"
	token := signTestToken(t, key, claims)
	iss.revoke(token)

	v := newOIDCValidator(OIDCConfig{IssuerURL: iss.server.URL, Audience: "clamav-test", IntrospectionURL: iss.server.URL + "/introspect"})
	if _, err := v.validate(context.Background(), token); err == nil {
		t.Fatal("validate() succeeded for a revoked token, want error")
	}
	if len(iss.introspected) == 0 {
		t.Fatal("introspection endpoint was never called")
	}
}

func TestOIDCIntrospectionUnreachableFailsOpen(t *testing.T) {
	key, err := generateES256Key()
	if err != nil {
		t.Fatal(err)
	}
	iss, err := startOIDCTestIssuer(t, key, false)
	if err != nil {
		t.Fatal(err)
	}
	claims := validClaims()
	claims["iss"] = iss.server.URL
	claims["aud"] = "clamav-test"
	token := signTestToken(t, key, claims)

	// The configured introspection URL points nowhere: by design, an
	// unreachable issuer must not invalidate already-issued tokens.
	v := newOIDCValidator(OIDCConfig{IssuerURL: iss.server.URL, Audience: "clamav-test", IntrospectionURL: "http://127.0.0.1:1/introspect"})
	if _, err := v.validate(context.Background(), token); err != nil {
		t.Fatalf("validate() failed with an unreachable issuer, want fail-open: %v", err)
	}
}

func TestOIDCAuthenticateBuildsImpersonatedRequest(t *testing.T) {
	key, err := generateES256Key()
	if err != nil {
		t.Fatal(err)
	}
	iss, err := startOIDCTestIssuer(t, key, false)
	if err != nil {
		t.Fatal(err)
	}
	claims := validClaims()
	claims["iss"] = iss.server.URL
	claims["aud"] = "clamav-test"
	token := signTestToken(t, key, claims)

	var gotIdentity *OIDCIdentity
	a := NewAuthenticator(AuthOIDC, nil, &rest.Config{}, &OIDCConfig{
		IssuerURL:     iss.server.URL,
		Audience:      "clamav-test",
		RequiredGroup: "clamav-mcp-users",
	})
	a.buildImpersonatedClient = func(identity *OIDCIdentity) (client.Client, error) {
		gotIdentity = identity
		return a.ambient, nil // stand-in client for the test
	}

	ar, err := a.Authenticate(context.Background(), "Bearer "+token)
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if ar.Identity != "alice" {
		t.Errorf("Identity = %q, want alice", ar.Identity)
	}
	if gotIdentity == nil || gotIdentity.Subject != "user-123" {
		t.Errorf("impersonated identity = %+v, want subject user-123", gotIdentity)
	}
}

func TestOIDCAuthenticateWithoutConfig(t *testing.T) {
	a := NewAuthenticator(AuthOIDC, nil, &rest.Config{}, nil)
	if _, err := a.Authenticate(context.Background(), "Bearer whatever"); err == nil {
		t.Fatal("Authenticate() succeeded without OIDC configuration, want error")
	}
}

func TestParseAuthModeOIDC(t *testing.T) {
	if _, err := ParseAuthMode("oidc"); err != nil {
		t.Errorf("ParseAuthMode(oidc) error = %v", err)
	}
}
