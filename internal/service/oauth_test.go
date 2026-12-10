package service

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"dateme/internal/config"
	"github.com/go-jose/go-jose/v4"
)

type fakeOIDC struct {
	identity               oidcIdentity
	state, nonce, verifier string
}

func (f *fakeOIDC) AuthorizationURL(_ context.Context, state, nonce, verifier string) (string, error) {
	if state == "" || nonce == "" || verifier == "" {
		return "", errors.New("missing OIDC transaction value")
	}
	f.state, f.nonce, f.verifier = state, nonce, verifier
	return "https://identity.example.test/authorize?state=" + state, nil
}

func (f *fakeOIDC) Authenticate(_ context.Context, code, verifier, nonce string) (oidcIdentity, error) {
	if code != "fixture-code" || verifier != f.verifier || nonce != f.nonce {
		return oidcIdentity{}, errors.New("OIDC transaction binding mismatch")
	}
	return f.identity, nil
}

func TestRemoteOIDCCodeFlow(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithHeader("kid", "fixture-key"),
	)
	if err != nil {
		t.Fatal(err)
	}
	const clientID = "fixture-client"
	const verifier = "fixture-verifier-with-enough-entropy-for-pkce"
	const nonce = "fixture-nonce"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		issuer := "http://" + r.Host
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]any{
				"issuer": issuer, "authorization_endpoint": issuer + "/authorize",
				"token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys",
				"response_types_supported":              []string{"code"},
				"subject_types_supported":               []string{"public"},
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/keys":
			json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{
				Key: &key.PublicKey, KeyID: "fixture-key", Algorithm: "RS256", Use: "sig",
			}}})
		case "/token":
			if err := r.ParseForm(); err != nil {
				t.Errorf("parse token request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if r.Form.Get("code_verifier") != verifier {
				t.Error("token request did not include the expected PKCE verifier")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			now := time.Now()
			claims := map[string]any{
				"iss": issuer, "sub": "fixture-subject", "aud": clientID,
				"iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": nonce,
				"email": "person@example.test", "email_verified": true,
			}
			code := r.Form.Get("code")
			switch code {
			case "wrong-issuer":
				claims["iss"] = "https://other.example.test"
			case "wrong-audience":
				claims["aud"] = "other-client"
			case "additional-audience":
				claims["aud"] = []string{clientID, "other-client"}
			case "wrong-authorized-party":
				claims["azp"] = "other-client"
			case "expired":
				claims["exp"] = now.Add(-time.Minute).Unix()
			case "fixture-code", "wrong-signature":
			default:
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			payload, err := json.Marshal(claims)
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			signed, err := signer.Sign(payload)
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			raw, err := signed.CompactSerialize()
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if code == "wrong-signature" {
				index := strings.LastIndexByte(raw, '.') + 1
				replacement := "A"
				if raw[index] == 'A' {
					replacement = "B"
				}
				raw = raw[:index] + replacement + raw[index+1:]
			}
			json.NewEncoder(w).Encode(map[string]any{
				"access_token": "discarded-access-token", "token_type": "Bearer",
				"expires_in": 60, "id_token": raw,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	issuer := provider.URL

	oauth := newRemoteOIDC(config.Config{
		OIDCIssuerURL: issuer, OIDCClientID: clientID, OIDCClientSecret: "fixture-secret",
		PublicURL: "http://127.0.0.1:8080",
	})
	location, err := oauth.AuthorizationURL(context.Background(), "fixture-state", nonce, verifier)
	if err != nil {
		t.Fatal(err)
	}
	authorizationURL, err := url.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	query := authorizationURL.Query()
	if authorizationURL.Path != "/authorize" || query.Get("state") != "fixture-state" || query.Get("nonce") != nonce ||
		query.Get("code_challenge_method") != "S256" || query.Get("code_challenge") == "" ||
		query.Get("redirect_uri") != "http://127.0.0.1:8080/api/auth/oidc/callback" {
		t.Fatalf("incomplete authorization request: %s", location)
	}
	identity, err := oauth.Authenticate(context.Background(), "fixture-code", verifier, nonce)
	if err != nil {
		t.Fatal(err)
	}
	if identity.Issuer != issuer || identity.Subject != "fixture-subject" ||
		identity.Email != "person@example.test" || !identity.EmailVerified {
		t.Fatalf("unexpected verified identity: %+v", identity)
	}
	for _, test := range []struct{ name, code, nonce string }{
		{"different nonce", "fixture-code", "wrong-nonce"},
		{"different issuer", "wrong-issuer", nonce},
		{"different audience", "wrong-audience", nonce},
		{"additional audience", "additional-audience", nonce},
		{"different authorized party", "wrong-authorized-party", nonce},
		{"expiry", "expired", nonce},
		{"invalid signature", "wrong-signature", nonce},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := oauth.Authenticate(context.Background(), test.code, verifier, test.nonce); err == nil {
				t.Fatal("accepted an invalid ID token")
			}
		})
	}
}

func TestOIDCClientChallengeValidation(t *testing.T) {
	s := New(nil, config.Config{
		OIDCIssuerURL:    "https://accounts.example.test",
		OIDCClientID:     "client",
		OIDCClientSecret: "secret",
		OIDCProviderName: "Example",
	}, nil)
	s.oidc = &fakeOIDC{}
	validHex := strings.Repeat("a", 64)
	for _, tc := range []struct {
		name, mode, challenge string
	}{
		{"invalid mode", "mobile", validHex},
		{"web with app challenge", OAuthClientWeb, validHex},
		{"app without challenge", OAuthClientApp, ""},
		{"app short challenge", OAuthClientApp, "deadbeef"},
		{"app uppercase challenge", OAuthClientApp, strings.Repeat("A", 64)},
		{"app non-hex challenge", OAuthClientApp, strings.Repeat("z", 64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := s.BeginOIDCForClient(context.Background(), tc.mode, tc.challenge, "127.0.0.1")
			wantCode(t, err, "oauth_failed")
		})
	}
}
