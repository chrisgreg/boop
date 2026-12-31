package config

import "testing"

func TestOIDCSettings(t *testing.T) {
	for _, key := range []string{"BOOP_OIDC_ISSUER", "BOOP_OIDC_CLIENT_ID", "BOOP_OIDC_CLIENT_SECRET", "BOOP_OIDC_REQUIRED_GROUP", "BOOP_BASE_URL", "BOOP_ADMIN_USER", "BOOP_ADMIN_PASSWORD"} {
		t.Setenv(key, "")
	}
	t.Setenv("BOOP_OIDC_ONLY", "false")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BOOP_OIDC_ONLY", "true")
	if _, err := Load(); err == nil {
		t.Fatal("accepted incomplete configuration")
	}
	t.Setenv("BOOP_OIDC_CLIENT_ID", "dashboard")
	t.Setenv("BOOP_OIDC_CLIENT_SECRET", "secret")
	t.Setenv("BOOP_OIDC_ISSUER", "https://provider.example/tenant")
	t.Setenv("BOOP_BASE_URL", "https://app.example/")
	if c, err := Load(); err != nil || !c.OIDC.Only {
		t.Fatalf("valid configuration: %v", err)
	}
	for _, raw := range []string{"http://app.example", "https://app.example/path", "https://user@app.example", "https://app.example?query"} {
		t.Setenv("BOOP_BASE_URL", raw)
		if _, err := Load(); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
