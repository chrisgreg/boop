// Package config reads Boop's configuration from environment variables.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Config is the full server configuration.
type Config struct {
	Port          int
	BaseURL       string
	DatabasePath  string
	RetentionDays int
	// RetentionDaysSet is true when BOOP_RETENTION_DAYS was given explicitly; the
	// value then overrides whatever was saved from the web UI on every start.
	RetentionDaysSet bool
	LogLevel         string

	// Optional admin login for the web UI and admin API. Both must be set to enable it.
	AdminUser     string
	AdminPassword string
	OIDC          OIDC

	// MCPToken, when set, is a bearer token that grants read-only access to the
	// MCP endpoint (/mcp). Device credentials and admin logins work there too.
	MCPToken string

	APNS APNS
}

// OIDC configures a confidential client for the admin dashboard.
type OIDC struct {
	Issuer, ClientID, ClientSecret, RequiredGroup string
	Only                                          bool
}

func (c OIDC) validate(base string) error {
	if c == (OIDC{}) {
		return nil
	}
	if strings.TrimSpace(c.ClientID) == "" || strings.TrimSpace(c.ClientSecret) == "" {
		return fmt.Errorf("OIDC requires BOOP_OIDC_CLIENT_ID and BOOP_OIDC_CLIENT_SECRET")
	}
	for name, raw := range map[string]string{"BOOP_OIDC_ISSUER": c.Issuer, "BOOP_BASE_URL": base} {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (name == "BOOP_BASE_URL" && u.Path != "") {
			return fmt.Errorf("OIDC requires an HTTPS issuer and an HTTPS origin for BOOP_BASE_URL (invalid %s)", name)
		}
	}
	return nil
}

// APNS holds Apple Push Notification service credentials.
type APNS struct {
	TeamID         string
	KeyID          string
	BundleID       string
	PrivateKeyPath string
	PrivateKey     string // PEM contents; APNS_PRIVATE_KEY, used only when no path is set.
	Environment    string // "production" or "sandbox"
}

// Configured reports whether every value required for APNs delivery is present.
func (a APNS) Configured() bool {
	return a.TeamID != "" && a.KeyID != "" && a.BundleID != "" && (a.PrivateKeyPath != "" || a.PrivateKey != "")
}

// Missing lists the APNs settings that are still empty.
func (a APNS) Missing() []string {
	var m []string
	if a.TeamID == "" {
		m = append(m, "APNS_TEAM_ID")
	}
	if a.KeyID == "" {
		m = append(m, "APNS_KEY_ID")
	}
	if a.BundleID == "" {
		m = append(m, "APNS_BUNDLE_ID")
	}
	if a.PrivateKeyPath == "" && a.PrivateKey == "" {
		m = append(m, "APNS_PRIVATE_KEY_PATH")
	}
	return m
}

// Load reads configuration from the environment, applying defaults.
func Load() (Config, error) {
	c := Config{
		Port:          8080,
		BaseURL:       env("BOOP_BASE_URL", ""),
		DatabasePath:  env("BOOP_DATABASE_PATH", "/data/boop.db"),
		RetentionDays: 90,
		LogLevel:      env("BOOP_LOG_LEVEL", "info"),
		AdminUser:     env("BOOP_ADMIN_USER", ""),
		AdminPassword: env("BOOP_ADMIN_PASSWORD", ""),
		OIDC: OIDC{
			Issuer:        env("BOOP_OIDC_ISSUER", ""),
			ClientID:      env("BOOP_OIDC_CLIENT_ID", ""),
			ClientSecret:  env("BOOP_OIDC_CLIENT_SECRET", ""),
			RequiredGroup: env("BOOP_OIDC_REQUIRED_GROUP", ""),
		},
		MCPToken: strings.TrimSpace(env("BOOP_MCP_TOKEN", "")),
		APNS: APNS{
			TeamID:         env("APNS_TEAM_ID", ""),
			KeyID:          env("APNS_KEY_ID", ""),
			BundleID:       env("APNS_BUNDLE_ID", ""),
			PrivateKeyPath: env("APNS_PRIVATE_KEY_PATH", ""),
			PrivateKey:     env("APNS_PRIVATE_KEY", ""),
			Environment:    env("APNS_ENVIRONMENT", "production"),
		},
	}
	if v := os.Getenv("BOOP_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p <= 0 || p > 65535 {
			return c, fmt.Errorf("BOOP_PORT must be a port number, got %q", v)
		}
		c.Port = p
	}
	if v := os.Getenv("BOOP_RETENTION_DAYS"); v != "" {
		d, err := strconv.Atoi(v)
		if err != nil || d < 0 {
			return c, fmt.Errorf("BOOP_RETENTION_DAYS must be a non-negative integer, got %q", v)
		}
		c.RetentionDays = d
		c.RetentionDaysSet = true
	}
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	only, err := strconv.ParseBool(env("BOOP_OIDC_ONLY", "false"))
	if err != nil {
		return c, fmt.Errorf("BOOP_OIDC_ONLY must be a boolean")
	}
	c.OIDC.Only = only
	if err := c.OIDC.validate(c.BaseURL); err != nil {
		return c, err
	}
	if (c.AdminUser == "") != (c.AdminPassword == "") {
		return c, fmt.Errorf("BOOP_ADMIN_USER and BOOP_ADMIN_PASSWORD must be set together")
	}
	if c.AdminPassword != "" && len(c.AdminPassword) < 8 {
		return c, fmt.Errorf("BOOP_ADMIN_PASSWORD must be at least 8 characters")
	}
	if c.MCPToken != "" && len(c.MCPToken) < 16 {
		return c, fmt.Errorf("BOOP_MCP_TOKEN must be at least 16 characters")
	}
	if c.APNS.Environment != "production" && c.APNS.Environment != "sandbox" {
		return c, fmt.Errorf("APNS_ENVIRONMENT must be production or sandbox, got %q", c.APNS.Environment)
	}
	return c, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}
