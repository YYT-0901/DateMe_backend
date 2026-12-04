package service

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"dateme/internal/config"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type oidcIdentity struct {
	Issuer        string
	Subject       string
	Email         string
	EmailVerified bool
	HostedDomain  string
}

func (i oidcIdentity) authoritativeEmail(email string) bool {
	switch i.Issuer {
	case "https://accounts.google.com", "accounts.google.com":
		return strings.HasSuffix(email, "@gmail.com") || i.HostedDomain != ""
	default:
		return true
	}
}

type oidcAuthenticator interface {
	AuthorizationURL(context.Context, string, string, string) (string, error)
	Authenticate(context.Context, string, string, string) (oidcIdentity, error)
}

type remoteOIDC struct {
	issuer       string
	clientID     string
	clientSecret string
	redirectURL  string
	httpClient   *http.Client

	mu       sync.Mutex
	oauth    *oauth2.Config
	verifier *oidc.IDTokenVerifier
}

func newRemoteOIDC(c config.Config) *remoteOIDC {
	return &remoteOIDC{
		issuer:       c.OIDCIssuerURL,
		clientID:     c.OIDCClientID,
		clientSecret: c.OIDCClientSecret,
		redirectURL:  strings.TrimRight(c.PublicURL, "/") + "/api/auth/oidc/callback",
		httpClient: &http.Client{
			Timeout:       10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (o *remoteOIDC) configuration(ctx context.Context) (*oauth2.Config, *oidc.IDTokenVerifier, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.oauth != nil && o.verifier != nil {
		return o.oauth, o.verifier, nil
	}
	ctx = oidc.ClientContext(ctx, o.httpClient)
	provider, err := oidc.NewProvider(ctx, o.issuer)
	if err != nil {
		return nil, nil, err
	}
	endpoint := provider.Endpoint()
	var metadata struct {
		JWKSURL string `json:"jwks_uri"`
	}
	if err := provider.Claims(&metadata); err != nil {
		return nil, nil, err
	}
	for _, rawURL := range []string{endpoint.AuthURL, endpoint.TokenURL, metadata.JWKSURL} {
		u, err := url.Parse(rawURL)
		if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
			return nil, nil, errors.New("invalid OpenID Connect endpoint URL")
		}
		loopback := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
		if u.Scheme != "https" && !(u.Scheme == "http" && loopback && strings.HasPrefix(o.issuer, "http://")) {
			return nil, nil, errors.New("OpenID Connect endpoints require HTTPS")
		}
	}
	o.oauth = &oauth2.Config{
		ClientID:     o.clientID,
		ClientSecret: o.clientSecret,
		Endpoint:     endpoint,
		RedirectURL:  o.redirectURL,
		Scopes:       []string{oidc.ScopeOpenID, oidc.ScopeEmail},
	}
	o.verifier = provider.Verifier(&oidc.Config{ClientID: o.clientID})
	return o.oauth, o.verifier, nil
}

func (o *remoteOIDC) AuthorizationURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	oauth, _, err := o.configuration(ctx)
	if err != nil {
		return "", err
	}
	return oauth.AuthCodeURL(
		state,
		oauth2.SetAuthURLParam("nonce", nonce),
		oauth2.S256ChallengeOption(verifier),
	), nil
}

func (o *remoteOIDC) Authenticate(ctx context.Context, code, verifier, nonce string) (oidcIdentity, error) {
	oauth, tokenVerifier, err := o.configuration(ctx)
	if err != nil {
		return oidcIdentity{}, err
	}
	ctx = oidc.ClientContext(ctx, o.httpClient)
	token, err := oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return oidcIdentity{}, err
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return oidcIdentity{}, errors.New("OIDC token response omitted id_token")
	}
	idToken, err := tokenVerifier.Verify(ctx, rawIDToken)
	if err != nil {
		return oidcIdentity{}, err
	}
	var claims struct {
		AuthorizedParty string `json:"azp"`
		Nonce           string `json:"nonce"`
		Email           string `json:"email"`
		EmailVerified   bool   `json:"email_verified"`
		HostedDomain    string `json:"hd"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return oidcIdentity{}, err
	}
	if len(idToken.Audience) != 1 || (claims.AuthorizedParty != "" && claims.AuthorizedParty != o.clientID) {
		return oidcIdentity{}, errors.New("OIDC token must be issued exclusively to the configured client")
	}
	if len(nonce) != len(claims.Nonce) || subtle.ConstantTimeCompare([]byte(nonce), []byte(claims.Nonce)) != 1 {
		return oidcIdentity{}, errors.New("OIDC nonce mismatch")
	}
	return oidcIdentity{
		Issuer:        idToken.Issuer,
		Subject:       idToken.Subject,
		Email:         claims.Email,
		EmailVerified: claims.EmailVerified,
		HostedDomain:  claims.HostedDomain,
	}, nil
}

type OIDCMethod struct {
	Name  string `json:"name"`
	Start string `json:"start"`
}

func (s *Service) OIDCMethod() *OIDCMethod {
	if s == nil || s.oidc == nil {
		return nil
	}
	return &OIDCMethod{Name: strings.TrimSpace(s.Config.OIDCProviderName), Start: "/api/auth/oidc/start"}
}

func (s *Service) BeginOIDC(ctx context.Context, ip string) (string, string, error) {
	if s.oidc == nil {
		return "", "", missing()
	}
	if err := s.rateLimit(ctx, "oauth-start-ip:"+ip, 30, time.Hour, 0); err != nil {
		return "", "", err
	}
	state := randomToken(32)
	browser := randomToken(32)
	nonce := randomToken(32)
	verifier := randomToken(32)
	location, err := s.oidc.AuthorizationURL(ctx, state, nonce, verifier)
	if err != nil {
		slog.Warn("OIDC authorization initialization failed", "error_type", fmtType(err))
		return "", "", &Error{"oauth_unavailable", 502}
	}
	now := s.Now()
	login := OAuthLogin{
		ID:           digest(state),
		BrowserHash:  digest(browser),
		Nonce:        nonce,
		PKCEVerifier: verifier,
		ExpiresAt:    now.Add(10 * time.Minute),
		CreatedAt:    now,
	}
	if err := s.runTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("expires_at <= ?", now).Delete(&OAuthLogin{}).Error; err != nil {
			return err
		}
		return tx.Create(&login).Error
	}, nil); err != nil {
		return "", "", err
	}
	return location, browser, nil
}

type OIDCResult struct {
	SessionToken      string
	RegistrationToken string
}

func (s *Service) CompleteOIDC(ctx context.Context, state, browser, code, providerError, ip string) (OIDCResult, error) {
	if s.oidc == nil {
		return OIDCResult{}, missing()
	}
	if len(state) != 64 || len(browser) != 64 || len(code) > 4096 || len(providerError) > 128 {
		return OIDCResult{}, &Error{"oauth_failed", 400}
	}
	if err := s.rateLimit(ctx, "oauth-callback-ip:"+ip, 120, time.Hour, 0); err != nil {
		return OIDCResult{}, err
	}
	var login OAuthLogin
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(&OAuthLogin{ID: digest(state)}).Take(&login).Error; err != nil {
			return err
		}
		if !s.Now().Before(login.ExpiresAt) || subtle.ConstantTimeCompare([]byte(login.BrowserHash), []byte(digest(browser))) != 1 {
			return &Error{"oauth_failed", 400}
		}
		return tx.Delete(&login).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return OIDCResult{}, &Error{"oauth_failed", 400}
		}
		return OIDCResult{}, err
	}
	if providerError == "access_denied" {
		return OIDCResult{}, &Error{"oauth_cancelled", 400}
	}
	if code == "" || providerError != "" {
		return OIDCResult{}, &Error{"oauth_failed", 400}
	}
	identity, err := s.oidc.Authenticate(ctx, code, login.PKCEVerifier, login.Nonce)
	if err != nil {
		slog.Warn("OIDC authentication failed", "error_type", fmtType(err))
		return OIDCResult{}, &Error{"oauth_failed", 401}
	}
	if identity.Issuer == "" || identity.Subject == "" || !identity.EmailVerified {
		return OIDCResult{}, &Error{"oauth_email_unverified", 403}
	}
	email, err := normalizeEmail(identity.Email)
	if err != nil {
		return OIDCResult{}, &Error{"oauth_email_unverified", 403}
	}
	binding := OAuthIdentity{ID: digest(identity.Issuer + "\x00" + identity.Subject), IssuerID: digest(identity.Issuer)}
	if err := s.rateLimit(ctx, "oauth-identity:"+binding.ID, 30, 15*time.Minute, 0); err != nil {
		return OIDCResult{}, err
	}
	sessionToken, err := s.loginOIDC(ctx, binding, email, identity.authoritativeEmail(email))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		registrationToken, err := s.beginOIDCRegistration(ctx, binding, email)
		return OIDCResult{RegistrationToken: registrationToken}, err
	}
	return OIDCResult{SessionToken: sessionToken}, err
}

func (s *Service) loginOIDC(ctx context.Context, binding OAuthIdentity, email string, authoritative bool) (string, error) {
	var token string
	err := s.runTransaction(ctx, func(tx *gorm.DB) error {
		var linked OAuthIdentity
		err := tx.Where(&OAuthIdentity{ID: binding.ID}).Take(&linked).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if !authoritative {
				return &Error{"oauth_email_verification_required", 403}
			}
			var user User
			if err := tx.Where(&User{Email: email}).Take(&user).Error; err != nil {
				return err
			}
			binding.UserID = user.ID
			binding.CreatedAt = s.Now()
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&binding).Error; err != nil {
				return err
			}
			// A locking read sees the winning binding even when it committed
			// after this transaction took its initial consistent snapshot.
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(&OAuthIdentity{ID: binding.ID}).Take(&linked).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &Error{"oauth_identity_conflict", 409}
				}
				return err
			}
		} else if err != nil {
			return err
		}
		var createErr error
		token, createErr = s.newSession(tx, linked.UserID)
		return createErr
	}, nil)
	return token, err
}
