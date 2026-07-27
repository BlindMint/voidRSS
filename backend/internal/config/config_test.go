package config

import (
	"encoding/base64"
	"testing"
)

func TestLoadDisabledAuth(t *testing.T) {
	t.Setenv("VOIDRSS_AUTH_MODE", "disabled")
	t.Setenv("VOIDRSS_BASE_URL", "http://localhost:8080")
	t.Setenv("VOIDRSS_SECRET_KEY", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AuthMode != "disabled" {
		t.Fatalf("unexpected auth mode %q", cfg.AuthMode)
	}
}

func TestLoadProxyAuth(t *testing.T) {
	t.Setenv("VOIDRSS_AUTH_MODE", "proxy")
	t.Setenv("VOIDRSS_BASE_URL", "https://voidrss.example")
	t.Setenv("VOIDRSS_AUTH_ALLOWED_USER", "reader")
	t.Setenv("VOIDRSS_SECRET_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AuthAllowedUser != "reader" || len(cfg.SecretKey) != 32 {
		t.Fatalf("unexpected configuration: %#v", cfg)
	}
}
