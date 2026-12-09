package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Config struct {
	Port         int
	DatabaseURL  string
	JWTSecret    string
	AccessTTL    time.Duration
	RefreshTTL   time.Duration
	CookieSecure bool
	CORSOrigins  []string
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		JWTSecret:    os.Getenv("JWT_SECRET"),
		CookieSecure: true,
	}
	if utf8.RuneCountInString(strings.TrimSpace(cfg.JWTSecret)) < 32 {
		return Config{}, errors.New("JWT_SECRET must be at least 32 characters")
	}
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}

	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8081"
	}
	var err error
	cfg.Port, err = strconv.Atoi(port)
	if err != nil || cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, errors.New("APP_PORT must be an integer between 1 and 65535")
	}

	cfg.AccessTTL, err = loadDuration("ACCESS_TTL", 15*time.Minute)
	if err != nil {
		return Config{}, err
	}
	cfg.RefreshTTL, err = loadDuration("REFRESH_TTL", 168*time.Hour)
	if err != nil {
		return Config{}, err
	}

	if value := os.Getenv("COOKIE_SECURE"); value != "" {
		cfg.CookieSecure, err = strconv.ParseBool(value)
		if err != nil {
			return Config{}, errors.New("COOKIE_SECURE must be a boolean")
		}
	}

	for _, part := range strings.Split(os.Getenv("CORS_ORIGINS"), ",") {
		origin := strings.TrimSpace(part)
		if origin == "" {
			continue
		}
		parsed, err := url.Parse(origin)
		if err != nil || strings.ContainsAny(origin, "*#") ||
			(parsed.Scheme != "http" && parsed.Scheme != "https") ||
			parsed.Hostname() == "" || parsed.User != nil ||
			parsed.Path != "" || parsed.ForceQuery || parsed.RawQuery != "" {
			return Config{}, errors.New("CORS_ORIGINS must contain explicit HTTP(S) origins without paths, queries, or fragments")
		}
		cfg.CORSOrigins = append(cfg.CORSOrigins, origin)
	}
	return cfg, nil
}

func loadDuration(name string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration < time.Second || duration%time.Second != 0 {
		return 0, fmt.Errorf("%s must be a positive duration in whole seconds", name)
	}
	return duration, nil
}
