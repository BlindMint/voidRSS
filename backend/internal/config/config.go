package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	ListenAddr       string
	DataDir          string
	BaseURL          string
	AuthMode         string
	AuthProxyHeader  string
	AuthAllowedUser  string
	SecretKey        []byte
	LogLevel         string
	FetchWorkers     int
	PerHostLimit     int
	AllowPrivateURLs bool
}

func Load() (Config, error) {
	cfg := Config{
		ListenAddr:       env("VOIDRSS_LISTEN_ADDR", ":8080"),
		DataDir:          env("VOIDRSS_DATA_DIR", "/data"),
		BaseURL:          env("VOIDRSS_BASE_URL", "http://localhost:8080"),
		AuthMode:         env("VOIDRSS_AUTH_MODE", "proxy"),
		AuthProxyHeader:  env("VOIDRSS_AUTH_PROXY_HEADER", "Remote-User"),
		AuthAllowedUser:  strings.TrimSpace(os.Getenv("VOIDRSS_AUTH_ALLOWED_USER")),
		LogLevel:         env("VOIDRSS_LOG_LEVEL", "info"),
		FetchWorkers:     envInt("VOIDRSS_FETCH_WORKERS", 12),
		PerHostLimit:     envInt("VOIDRSS_PER_HOST_LIMIT", 2),
		AllowPrivateURLs: envBool("VOIDRSS_ALLOW_PRIVATE_URLS", false),
	}

	parsedBase, err := url.Parse(cfg.BaseURL)
	if err != nil || parsedBase.Scheme == "" || parsedBase.Host == "" {
		return Config{}, fmt.Errorf("VOIDRSS_BASE_URL must be an absolute URL")
	}
	if cfg.AuthMode != "proxy" && cfg.AuthMode != "disabled" {
		return Config{}, errors.New("VOIDRSS_AUTH_MODE must be proxy or disabled")
	}
	if cfg.AuthMode == "proxy" && cfg.AuthAllowedUser == "" {
		return Config{}, errors.New("VOIDRSS_AUTH_ALLOWED_USER is required in proxy mode")
	}
	if cfg.FetchWorkers < 1 || cfg.FetchWorkers > 64 {
		return Config{}, errors.New("VOIDRSS_FETCH_WORKERS must be between 1 and 64")
	}
	if cfg.PerHostLimit < 1 || cfg.PerHostLimit > cfg.FetchWorkers {
		return Config{}, errors.New("VOIDRSS_PER_HOST_LIMIT is invalid")
	}

	if encoded := os.Getenv("VOIDRSS_SECRET_KEY"); encoded != "" && !strings.HasPrefix(encoded, "replace-") {
		key, decodeErr := base64.StdEncoding.DecodeString(encoded)
		if decodeErr != nil || len(key) != 32 {
			return Config{}, errors.New("VOIDRSS_SECRET_KEY must be a base64-encoded 32-byte key")
		}
		cfg.SecretKey = key
	}
	if cfg.AuthMode == "proxy" && len(cfg.SecretKey) != 32 {
		return Config{}, errors.New("VOIDRSS_SECRET_KEY is required in proxy mode")
	}
	return cfg, nil
}

func env(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func envInt(name string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envBool(name string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}
