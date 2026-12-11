package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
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
	Bid          BidConfig
	// InternalSecret protects /internal/* for schedulers. Empty leaves those routes to signed-in staff only.
	InternalSecret string
	// BusinessLocation decides which calendar day "today" is for date-only rules (BUSINESS_TIMEZONE).
	BusinessLocation *time.Location
}

// BidConfig is the booking bid configuration the contract says comes from settings, not from each request.
type BidConfig struct {
	BidMode          string
	MaxBidResponses  int
	RequestExpiryMin int // how long a booking request stays open (default 60)
	BidExpiryMin     int // how long one bid stays open before the next priority is tried (default 15)
	VehicleInfoHours int
	ExpiryEvery      time.Duration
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
	zone := os.Getenv("BUSINESS_TIMEZONE")
	if zone == "" {
		zone = "Asia/Kolkata"
	}
	if cfg.BusinessLocation, err = time.LoadLocation(zone); err != nil {
		return Config{}, errors.New("BUSINESS_TIMEZONE must be an IANA time zone name")
	}
	if cfg.Bid, err = loadBidConfig(); err != nil {
		return Config{}, err
	}
	cfg.InternalSecret = os.Getenv("INTERNAL_SECRET")
	if cfg.InternalSecret != "" && utf8.RuneCountInString(cfg.InternalSecret) < 24 {
		return Config{}, errors.New("INTERNAL_SECRET must be at least 24 characters when set")
	}
	if cfg.Bid.ExpiryEvery == 0 && cfg.InternalSecret == "" {
		return Config{}, errors.New("INTERNAL_SECRET is required when BID_EXPIRY_EVERY=0")
	}
	return cfg, nil
}

func loadBidConfig() (BidConfig, error) {
	bid := BidConfig{BidMode: "ACCEPT_WITH_RATE", MaxBidResponses: 3, RequestExpiryMin: 60, BidExpiryMin: 15, VehicleInfoHours: 6, ExpiryEvery: time.Minute}
	if v := os.Getenv("BID_MODE"); v != "" {
		if v != "ACCEPT_ONLY" && v != "ACCEPT_WITH_RATE" {
			return BidConfig{}, errors.New("BID_MODE must be ACCEPT_ONLY or ACCEPT_WITH_RATE")
		}
		bid.BidMode = v
	}
	for _, item := range []struct {
		name string
		dst  *int
		max  int
	}{{"BID_MAX_RESPONSES", &bid.MaxBidResponses, 20}, {"BID_REQUEST_EXPIRY_MIN", &bid.RequestExpiryMin, 10080}, {"BID_EXPIRY_MIN", &bid.BidExpiryMin, 10080}, {"BID_VEHICLE_INFO_HOURS", &bid.VehicleInfoHours, 168}} {
		if v := os.Getenv(item.name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > item.max {
				return BidConfig{}, fmt.Errorf("%s must be an integer between 1 and %d", item.name, item.max)
			}
			*item.dst = n
		}
	}
	if bid.BidMode == "ACCEPT_ONLY" {
		bid.MaxBidResponses = 1
	}
	if os.Getenv("BID_EXPIRY_EVERY") == "0" {
		bid.ExpiryEvery = 0
		return bid, nil
	}
	var err error
	if bid.ExpiryEvery, err = loadDuration("BID_EXPIRY_EVERY", time.Minute); err != nil {
		return BidConfig{}, err
	}
	return bid, nil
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
