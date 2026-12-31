package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/chrisgreg/boop/server/internal/config"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"
)

func TestOIDC(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	issuer := httptest.NewServer(mux)
	defer issuer.Close()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"issuer": issuer.URL, "authorization_endpoint": issuer.URL + "/authorize",
			"token_endpoint": issuer.URL + "/token", "jwks_uri": issuer.URL + "/keys", "id_token_signing_alg_values_supported": []string{"ES256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, Use: "sig"}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		user, secret, ok := r.BasicAuth()
		if !ok || user != "dashboard" || secret != "test-secret" {
			t.Error("missing client authentication")
		}
		v := r.FormValue("code_verifier")
		if v == "" || r.FormValue("redirect_uri") != "https://app.example/api/v1/auth/oidc/callback" {
			t.Error("incorrect exchange")
		}
		claims := map[string]any{"iss": issuer.URL, "aud": "dashboard", "sub": "user", "exp": time.Now().Add(time.Minute).Unix(),
			"nonce": Hash("nonce:" + v), "groups": []string{"admins"}}
		switch r.FormValue("code") {
		case "wrong-group":
			claims["groups"] = []string{"other"}
		case "missing-group":
			delete(claims, "groups")
		case "wrong-nonce":
			claims["nonce"] = "different"
		case "wrong-audience":
			claims["aud"] = "another-client"
		case "expired":
			claims["exp"] = time.Now().Add(-time.Hour).Unix()
		}
		id, err := jwt.Signed(signer).Claims(claims).Serialize()
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"id_token": id, "access_token": "test"})
	})
	for _, tc := range []struct {
		code string
		want int
	}{
		{"ok", 303}, {"bad-state", 400}, {"wrong-group", 403}, {"missing-group", 403}, {"wrong-nonce", 401}, {"wrong-audience", 401}, {"expired", 401},
	} {
		t.Run(tc.code, func(t *testing.T) {
			a := NewAdmin("user", "test-password")
			a.EnableOIDC(config.OIDC{Issuer: issuer.URL, ClientID: "dashboard", ClientSecret: "test-secret", RequiredGroup: "admins", Only: true}, "https://app.example")
			r := httptest.NewRequest("GET", "https://app.example/api/v1/auth/oidc/login", nil)
			r.SetBasicAuth("user", "test-password")
			if !a.Enabled() || a.Authorized(r) {
				t.Fatal("OIDC-only mode accepted Basic")
			}
			w := httptest.NewRecorder()
			a.StartOIDC(w, r)
			u, err := url.Parse(w.Header().Get("Location"))
			if err != nil || w.Code != 302 {
				t.Fatal(w.Body.String())
			}
			cookie := w.Result().Cookies()[0]
			q := u.Query()
			if !cookie.Secure || !cookie.HttpOnly || q.Get("nonce") != Hash("nonce:"+cookie.Value) || q.Get("code_challenge_method") != "S256" ||
				q.Get("code_challenge") != oauth2.S256ChallengeFromVerifier(cookie.Value) || q.Get("scope") != "openid groups" {
				t.Fatal("incorrect authorization request")
			}
			state := q.Get("state")
			if tc.code == "bad-state" {
				state = "different"
			}
			cb := httptest.NewRequest("GET", "https://app.example/api/v1/auth/oidc/callback?state="+state+"&code="+tc.code, nil)
			cb.AddCookie(cookie)
			w = httptest.NewRecorder()
			a.FinishOIDC(w, cb)
			if w.Code != tc.want {
				t.Fatalf("got %d: %s", w.Code, w.Body)
			}
			for _, c := range w.Result().Cookies() {
				if c.Name == SessionCookie {
					r.AddCookie(c)
				}
			}
			if a.Authorized(r) != (tc.want == 303) {
				t.Fatal("unexpected session authorization")
			}
		})
	}
}

func TestOIDCPasswordFallback(t *testing.T) {
	for _, user := range []string{"", "admin"} {
		a := NewAdmin(user, "test-password")
		a.EnableOIDC(config.OIDC{Issuer: "https://issuer.example"}, "https://app.example")
		if !a.Enabled() || a.Check(user, "test-password") != (user == "admin") {
			t.Fatal("incorrect password mode")
		}
	}
}
