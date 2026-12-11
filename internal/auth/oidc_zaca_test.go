package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/v2"
)

func TestZacaOIDCRedirectURL(t *testing.T) {
	cases := []struct {
		name, root, redirect, want string
	}{
		{"sin redirect_url: root_url de upstream", "https://news.zacatrus.com", "", "https://news.zacatrus.com/auth/oidc"},
		{"sin redirect_url, root_url con barra", "https://news.zacatrus.com/", "", "https://news.zacatrus.com/auth/oidc"},
		{"redirect_url solo espacios = sin redirect_url", "https://news.zacatrus.com", "   ", "https://news.zacatrus.com/auth/oidc"},
		{"con redirect_url: se usa tal cual", "https://news.zacatrus.com", "https://listmonk.zacatrus.com/auth/oidc", "https://listmonk.zacatrus.com/auth/oidc"},
		{"con redirect_url con espacios", "https://news.zacatrus.com", " https://listmonk.zacatrus.com/auth/oidc\n", "https://listmonk.zacatrus.com/auth/oidc"},
	}
	for _, c := range cases {
		if got := ZacaOIDCRedirectURL(c.root, c.redirect); got != c.want {
			t.Errorf("%s: ZacaOIDCRedirectURL(%q, %q) = %q; want %q", c.name, c.root, c.redirect, got, c.want)
		}
	}
}

// The redirect_url comes from the env, but the rest of security.oidc comes from
// the settings in the DB, which are loaded afterwards as a whole object
// (cmd/main.go init() + cmd/init.go initSettings()). Check that the DB object
// doesn't wipe out the env key.
func TestZacaOIDCRedirectURLFromEnvSurvivesDBSettings(t *testing.T) {
	t.Setenv("LISTMONK_security__oidc__redirect_url", "https://listmonk.zacatrus.com/auth/oidc")

	ko := koanf.New(".")
	if err := ko.Load(confmap.Provider(map[string]any{"app.root_url": "https://news.zacatrus.com"}, "."), nil); err != nil {
		t.Fatal(err)
	}

	// Same key transform as cmd/main.go.
	if err := ko.Load(env.Provider("LISTMONK_", ".", func(s string) string {
		key := strings.ToLower(strings.TrimPrefix(s, "LISTMONK_"))
		key = strings.Replace(key, "__", ".", -1)
		if !strings.Contains(key, ".") {
			key = strings.Replace(key, "_", "-", -1)
		}
		return key
	}), nil); err != nil {
		t.Fatal(err)
	}

	// Same shape as the settings row in the DB (models.Settings, "security.oidc").
	db := map[string]any{}
	if err := json.Unmarshal([]byte(`{"security.oidc": {"enabled": true, "provider_url": "https://auth.zacatrus.com/application/o/listmonk/",
		"provider_name": "Authentik", "client_id": "x", "client_secret": "y", "auto_create_users": false,
		"default_user_role_id": null, "default_list_role_id": null}}`), &db); err != nil {
		t.Fatal(err)
	}
	if err := ko.Load(confmap.Provider(db, "."), nil); err != nil {
		t.Fatal(err)
	}

	if !ko.Bool("security.oidc.enabled") {
		t.Fatal("security.oidc.enabled from the DB settings not loaded")
	}
	got := ZacaOIDCRedirectURL(ko.String("app.root_url"), ko.String("security.oidc.redirect_url"))
	if want := "https://listmonk.zacatrus.com/auth/oidc"; got != want {
		t.Fatalf("redirect URL = %q; want %q", got, want)
	}
}

// Full OIDC round trip against a fake provider: the redirect_uri sent to the
// provider must be redirect_url (not root_url) both in the authorization request
// and in the code exchange, as Authentik checks it in strict mode on both.
func TestZacaOIDCRedirectURLRoundTrip(t *testing.T) {
	const (
		clientID    = "listmonk"
		redirectURL = "https://listmonk.zacatrus.com/auth/oidc"
		nonce       = "n0nc3"
	)

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString

	var (
		srv            *httptest.Server
		gotRedirectURI string
	)
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                srv.URL,
			"authorization_endpoint":                srv.URL + "/authorize",
			"token_endpoint":                        srv.URL + "/token",
			"jwks_uri":                              srv.URL + "/jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotRedirectURI = r.PostForm.Get("redirect_uri")

		hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"})
		claims, _ := json.Marshal(map[string]any{
			"iss": srv.URL, "aud": clientID, "sub": "1", "nonce": nonce,
			"email": "laura@zacatrus.es", "email_verified": true,
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
		})
		signing := b64(hdr) + "." + b64(claims)
		sum := sha256.Sum256([]byte(signing))
		sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "at", "token_type": "Bearer", "expires_in": 3600,
			"id_token": signing + "." + b64(sig),
		})
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	a := &Auth{
		cfg: Config{OIDC: OIDCConfig{
			Enabled:      true,
			ProviderURL:  srv.URL,
			ClientID:     clientID,
			ClientSecret: "secret",
			RedirectURL:  ZacaOIDCRedirectURL("https://news.zacatrus.com", redirectURL),
		}},
		log: log.New(io.Discard, "", 0),
	}

	// 1. Authorization request (POST /auth/oidc -> provider).
	u, err := url.Parse(a.GetOIDCAuthURL("state", nonce))
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("redirect_uri"); got != redirectURL {
		t.Fatalf("authorize redirect_uri = %q; want %q", got, redirectURL)
	}

	// 2. Code exchange (GET /auth/oidc callback -> provider's token endpoint).
	_, claims, err := a.ExchangeOIDCToken("code", nonce)
	if err != nil {
		t.Fatal(err)
	}
	if gotRedirectURI != redirectURL {
		t.Fatalf("token redirect_uri = %q; want %q", gotRedirectURI, redirectURL)
	}
	if claims.Email != "laura@zacatrus.es" {
		t.Fatalf("email claim = %q", claims.Email)
	}
}
