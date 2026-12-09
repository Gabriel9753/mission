package httpapp

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"

	"mission/internal/auth"
)

const oidcCallbackPath = "/auth/oidc/callback"
const oidcCookie = "__Host-mission_oidc"

type OIDC struct {
	issuer   string
	config   oauth2.Config
	client   *http.Client
	mu       sync.Mutex
	provider *oidc.Provider
}

func NewOIDC(origin *url.URL, issuer, clientID, secret, redirectURL string) (*OIDC, error) {
	if issuer == "" && clientID == "" && secret == "" && redirectURL == "" {
		return nil, nil
	}
	issuerURL, err := url.Parse(issuer)
	if err != nil || issuerURL.Scheme != "https" || issuerURL.Hostname() == "" || issuerURL.User != nil ||
		issuerURL.RawQuery != "" || issuerURL.ForceQuery || strings.Contains(issuer, "#") {
		return nil, errors.New("MISSION_OIDC_ISSUER must be an HTTPS issuer URL")
	}
	if clientID == "" || secret == "" {
		return nil, errors.New("OIDC requires MISSION_OIDC_CLIENT_ID and MISSION_OIDC_CLIENT_SECRET")
	}
	if origin.Scheme != "https" || redirectURL != origin.String()+oidcCallbackPath {
		return nil, errors.New("MISSION_OIDC_REDIRECT_URL must equal the HTTPS MISSION_ORIGIN plus /auth/oidc/callback")
	}
	return &OIDC{
		issuer: issuer,
		config: oauth2.Config{ClientID: clientID, ClientSecret: secret, RedirectURL: redirectURL, Scopes: []string{oidc.ScopeOpenID}},
		client: &http.Client{Timeout: 8 * time.Second},
	}, nil
}

func (o *OIDC) Issuer() string { return o.issuer }

func (o *OIDC) discover(ctx context.Context) (*oidc.Provider, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider != nil {
		return o.provider, nil
	}
	provider, err := oidc.NewProvider(ctx, o.issuer)
	if err == nil {
		o.provider = provider
	}
	return provider, err
}

func (o *OIDC) start(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := oidc.ClientContext(r.Context(), o.client)
	provider, err := o.discover(ctx)
	if err != nil {
		oidcError(w, r, "failed")
		return
	}
	state, nonce, verifier := oauth2.GenerateVerifier(), oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	setOIDCCookie(w, strings.Join([]string{state, nonce, verifier}, "."), 300)
	config := o.config
	config.Endpoint = provider.Endpoint()
	http.Redirect(w, r, config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), http.StatusSeeOther)
}

func (a *App) oidcCallback(o *OIDC) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		cookie, err := r.Cookie(oidcCookie)
		if err != nil {
			oidcError(w, r, "failed")
			return
		}
		setOIDCCookie(w, "", -1)
		flow := strings.Split(cookie.Value, ".")
		query := r.URL.Query()
		code := query.Get("code")
		if len(flow) != 3 || len(flow[0]) != 43 || code == "" || subtle.ConstantTimeCompare([]byte(flow[0]), []byte(query.Get("state"))) != 1 {
			oidcError(w, r, "failed")
			return
		}

		ctx, cancel := context.WithTimeout(oidc.ClientContext(r.Context(), o.client), 12*time.Second)
		defer cancel()
		provider, err := o.discover(ctx)
		if err != nil {
			oidcError(w, r, "failed")
			return
		}
		config := o.config
		config.Endpoint = provider.Endpoint()
		token, err := config.Exchange(ctx, code, oauth2.VerifierOption(flow[2]))
		if err != nil {
			oidcError(w, r, "failed")
			return
		}
		raw, _ := token.Extra("id_token").(string)
		identity, err := provider.Verifier(&oidc.Config{ClientID: config.ClientID}).Verify(ctx, raw)
		if err != nil || identity.Subject == "" || len(identity.Audience) != 1 ||
			subtle.ConstantTimeCompare([]byte(identity.Nonce), []byte(flow[1])) != 1 {
			oidcError(w, r, "failed")
			return
		}

		session, digest := auth.NewToken()
		if err := a.accounts.SignInOIDC(ctx, identity.Issuer, identity.Subject, digest); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				oidcError(w, r, "unlinked")
				return
			}
			failed(w, err)
			return
		}
		a.setCookie(w, session, int(sessionLifetime.Seconds()))
		http.Redirect(w, r, "/#/", http.StatusSeeOther)
	}
}

func setOIDCCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: oidcCookie, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func oidcError(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, "/#/anmelden?oidc="+code, http.StatusSeeOther)
}
