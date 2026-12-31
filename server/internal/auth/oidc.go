package auth

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/chrisgreg/boop/server/internal/config"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const flowCookie = "__Host-boop_oidc"

type providerLogin struct {
	cfg      config.OIDC
	redirect string
	mu       sync.Mutex
	provider *oidc.Provider
}

func (a *Admin) EnableOIDC(cfg config.OIDC, base string) {
	a.enabled = true
	a.provider = &providerLogin{cfg: cfg, redirect: base + "/api/v1/auth/oidc/callback"}
}

func (a *Admin) OIDCEnabled() bool { return a != nil && a.provider != nil }

// Discover on first use so an identity provider outage cannot stop event ingestion.
func (p *providerLogin) client(ctx context.Context) (*oauth2.Config, *oidc.IDTokenVerifier, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.provider == nil {
		provider, err := oidc.NewProvider(ctx, p.cfg.Issuer)
		if err != nil {
			return nil, nil, err
		}
		p.provider = provider
	}
	ep := p.provider.Endpoint()
	if ep.AuthURL == "" || ep.TokenURL == "" {
		return nil, nil, errors.New("missing provider endpoints")
	}
	scopes := []string{oidc.ScopeOpenID}
	if p.cfg.RequiredGroup != "" {
		scopes = append(scopes, "groups")
	}
	client := &oauth2.Config{ClientID: p.cfg.ClientID, ClientSecret: p.cfg.ClientSecret, Endpoint: ep, RedirectURL: p.redirect, Scopes: scopes}
	return client, p.provider.Verifier(&oidc.Config{ClientID: p.cfg.ClientID}), nil
}

func flow(w http.ResponseWriter, verifier string, ttl int) {
	http.SetCookie(w, &http.Cookie{Name: flowCookie, Value: verifier, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: ttl})
}

func (a *Admin) StartOIDC(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	client, _, err := a.provider.client(ctx)
	if err != nil {
		http.Error(w, "Identity provider unavailable. Try again later.", 503)
		return
	}
	// Bind state and nonce to the browser's short-lived random PKCE verifier.
	v := oauth2.GenerateVerifier()
	flow(w, v, 300)
	target := client.AuthCodeURL(Hash("state:"+v), oauth2.S256ChallengeOption(v), oidc.Nonce(Hash("nonce:"+v)))
	http.Redirect(w, r, target, http.StatusFound)
}

func (a *Admin) FinishOIDC(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	cookie, err := r.Cookie(flowCookie)
	q := r.URL.Query()
	if err != nil || cookie.Value == "" || !Equal(q.Get("state"), Hash("state:"+cookie.Value)) {
		http.Error(w, "Invalid sign-in state. Start again.", 400)
		return
	}
	flow(w, "", -1)
	if q.Get("error") != "" || q.Get("code") == "" {
		http.Error(w, "Sign-in was not completed.", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	client, verifier, err := a.provider.client(ctx)
	if err != nil {
		http.Error(w, "Identity provider unavailable.", 503)
		return
	}
	token, err := client.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(cookie.Value))
	if err != nil {
		http.Error(w, "Code exchange failed.", 401)
		return
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := verifier.Verify(ctx, raw)
	if err != nil || id.Subject == "" || !Equal(id.Nonce, Hash("nonce:"+cookie.Value)) {
		http.Error(w, "Invalid identity token.", 401)
		return
	}
	if group := a.provider.cfg.RequiredGroup; group != "" {
		var claims struct {
			Groups []string `json:"groups"`
		}
		if id.Claims(&claims) != nil || !slices.Contains(claims.Groups, group) {
			http.Error(w, "Administrator group required.", 403)
			return
		}
	}
	a.SetCookie(w, r, a.newSession())
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
