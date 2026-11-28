// Package config loads and validates all runtime settings from the environment.
package config

import (
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Config holds every tunable value. Values marked "to be tested" in the README
// are guesses that the device tests are meant to confirm.
type Config struct {
	Env      string // "development" or "production"
	HTTPAddr string

	DatabaseURL string

	CORSAllowedOrigins []string
	MaxBodyBytes       int64
	TrustedProxyHops   int

	VAPIDPublicKey  string
	VAPIDPrivateKey string
	VAPIDSubject    string // e-mail address or https URL, without "mailto:"

	GridCellMeters       float64
	HomeRadiusOptions    []int
	HomeRadiusDefault    int
	RoamingIntervalMin   time.Duration
	RoamingIntervalMax   time.Duration
	RoamingStaleHide     time.Duration // hidden from map after this long without an update
	RoamingStaleExpire   time.Duration // expired after this long without an update
	SessionMaxDuration   time.Duration
	StayingOptions       []int // minutes
	LocationMaxAge       time.Duration
	NotifyTTL            time.Duration
	NotifyDailyLimit     int
	CleanupInterval      time.Duration
	TokenTTL             time.Duration
	LoginWindow          time.Duration
	LoginMaxPerAccount   int
	LoginMaxPerIP        int
	BcryptCost           int
	PushAllowAnyEndpoint bool
	MapMaxSpanDegrees    float64

	EnableTestEndpoints bool
	TestEndpointsToken  string
	PublicAppURL        string // PWA origin, used for links inside notifications
}

// Load reads the environment. It returns an error that names every missing or
// invalid variable so the server can refuse to start with a clear message.
func Load() (*Config, error) {
	return LoadFrom(os.Getenv)
}

// LoadFrom reads settings through getenv, which makes the loader testable.
func LoadFrom(getenv func(string) string) (*Config, error) {
	p := parser{getenv: getenv}
	c := &Config{
		Env:                  p.str("APP_ENV", "development"),
		HTTPAddr:             p.httpAddr(),
		DatabaseURL:          p.required("DATABASE_URL"),
		CORSAllowedOrigins:   p.list("CORS_ALLOWED_ORIGINS", "http://localhost:5174"),
		MaxBodyBytes:         int64(p.integer("MAX_BODY_BYTES", 16384, 1024, 1<<20)),
		TrustedProxyHops:     p.integer("TRUSTED_PROXY_HOPS", 0, 0, 5),
		VAPIDPublicKey:       p.required("VAPID_PUBLIC_KEY"),
		VAPIDPrivateKey:      p.required("VAPID_PRIVATE_KEY"),
		VAPIDSubject:         strings.TrimPrefix(p.required("VAPID_SUBJECT"), "mailto:"),
		GridCellMeters:       float64(p.integer("GRID_CELL_METERS", 250, 50, 2000)),
		HomeRadiusOptions:    p.intList("HOME_RADIUS_OPTIONS_M", "300,500,800", 100, 5000),
		HomeRadiusDefault:    p.integer("HOME_RADIUS_DEFAULT_M", 500, 100, 5000),
		RoamingIntervalMin:   p.seconds("ROAMING_INTERVAL_MIN_SEC", 120, 10, 3600),
		RoamingIntervalMax:   p.seconds("ROAMING_INTERVAL_MAX_SEC", 300, 10, 3600),
		RoamingStaleHide:     p.seconds("ROAMING_STALE_HIDE_SEC", 600, 30, 7200),
		RoamingStaleExpire:   p.seconds("ROAMING_STALE_EXPIRE_SEC", 1800, 60, 14400),
		SessionMaxDuration:   p.minutes("SESSION_MAX_MINUTES", 600, 10, 1440),
		StayingOptions:       p.intList("STAYING_OPTIONS_MIN", "30,60,120,180", 5, 720),
		LocationMaxAge:       p.seconds("LOCATION_MAX_AGE_SEC", 900, 60, 3600),
		NotifyTTL:            p.seconds("NOTIFY_TTL_SEC", 300, 30, 86400),
		NotifyDailyLimit:     p.integer("NOTIFY_DAILY_LIMIT", 5, 1, 100),
		CleanupInterval:      p.seconds("CLEANUP_INTERVAL_SEC", 60, 1, 3600),
		TokenTTL:             time.Duration(p.integer("TOKEN_TTL_DAYS", 30, 1, 365)) * 24 * time.Hour,
		LoginWindow:          p.minutes("LOGIN_LOCK_MINUTES", 15, 1, 1440),
		LoginMaxPerAccount:   p.integer("LOGIN_MAX_PER_ACCOUNT", 5, 1, 100),
		LoginMaxPerIP:        p.integer("LOGIN_MAX_PER_IP", 20, 1, 1000),
		BcryptCost:           p.integer("BCRYPT_COST", 11, 4, 14),
		PushAllowAnyEndpoint: p.boolean("PUSH_ALLOW_ANY_ENDPOINT", false),
		MapMaxSpanDegrees:    0.25,
		EnableTestEndpoints:  p.boolean("ENABLE_TEST_ENDPOINTS", false),
		TestEndpointsToken:   p.str("TEST_ENDPOINTS_TOKEN", ""),
		PublicAppURL:         p.str("PUBLIC_APP_URL", "http://localhost:5174"),
	}

	if c.Env != "development" && c.Env != "production" {
		p.fail("APP_ENV", "must be development or production")
	}
	for _, o := range c.CORSAllowedOrigins {
		if o == "*" {
			p.fail("CORS_ALLOWED_ORIGINS", "wildcard is not allowed, list exact origins")
			continue
		}
		if u, err := url.Parse(o); err != nil || u.Scheme == "" || u.Host == "" || u.Path != "" {
			p.fail("CORS_ALLOWED_ORIGINS", fmt.Sprintf("%q is not an origin like https://example.org", o))
		}
	}
	if c.RoamingIntervalMin > c.RoamingIntervalMax {
		p.fail("ROAMING_INTERVAL_MIN_SEC", "must not be greater than ROAMING_INTERVAL_MAX_SEC")
	}
	if c.RoamingStaleHide <= c.RoamingIntervalMax {
		p.fail("ROAMING_STALE_HIDE_SEC", "must be greater than ROAMING_INTERVAL_MAX_SEC")
	}
	if c.RoamingStaleExpire < c.RoamingStaleHide {
		p.fail("ROAMING_STALE_EXPIRE_SEC", "must not be less than ROAMING_STALE_HIDE_SEC")
	}
	if !slices.Contains(c.HomeRadiusOptions, c.HomeRadiusDefault) {
		p.fail("HOME_RADIUS_DEFAULT_M", "must be one of HOME_RADIUS_OPTIONS_M")
	}
	if c.VAPIDPublicKey != "" && c.VAPIDPrivateKey != "" {
		if err := ValidateVAPID(c.VAPIDPublicKey, c.VAPIDPrivateKey); err != nil {
			p.fail("VAPID_PRIVATE_KEY", err.Error())
		}
	}
	if c.EnableTestEndpoints && len(c.TestEndpointsToken) < 16 {
		p.fail("TEST_ENDPOINTS_TOKEN", "must be at least 16 characters when ENABLE_TEST_ENDPOINTS=true")
	}
	if u, err := url.Parse(c.PublicAppURL); err != nil || u.Scheme == "" || u.Host == "" {
		p.fail("PUBLIC_APP_URL", "must be an absolute URL")
	}
	if c.Env == "production" && c.PushAllowAnyEndpoint {
		p.fail("PUSH_ALLOW_ANY_ENDPOINT", "must be false in production")
	}

	if len(p.errs) > 0 {
		return nil, errors.New("invalid configuration:\n  " + strings.Join(p.errs, "\n  "))
	}
	return c, nil
}

// ValidateVAPID checks that the keys are base64url P-256 keys and that the
// private key matches the public key.
func ValidateVAPID(public, private string) error {
	pub, err := decodeB64URL(public)
	if err != nil || len(pub) != 65 || pub[0] != 0x04 {
		return errors.New("VAPID_PUBLIC_KEY is not a base64url uncompressed P-256 public key (run: make vapid)")
	}
	priv, err := decodeB64URL(private)
	if err != nil || len(priv) != 32 {
		return errors.New("VAPID_PRIVATE_KEY is not a base64url 32-byte P-256 private key (run: make vapid)")
	}
	key, err := ecdh.P256().NewPrivateKey(priv)
	if err != nil {
		return errors.New("VAPID_PRIVATE_KEY is not a valid P-256 scalar")
	}
	if string(key.PublicKey().Bytes()) != string(pub) {
		return errors.New("VAPID_PRIVATE_KEY does not match VAPID_PUBLIC_KEY")
	}
	return nil
}

func decodeB64URL(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	return base64.RawURLEncoding.DecodeString(s)
}

type parser struct {
	getenv func(string) string
	errs   []string
}

func (p *parser) fail(name, msg string) { p.errs = append(p.errs, name+": "+msg) }

func (p *parser) str(name, def string) string {
	if v := strings.TrimSpace(p.getenv(name)); v != "" {
		return v
	}
	return def
}

func (p *parser) required(name string) string {
	v := strings.TrimSpace(p.getenv(name))
	if v == "" {
		p.fail(name, "is required")
	}
	return v
}

func (p *parser) httpAddr() string {
	if v := strings.TrimSpace(p.getenv("HTTP_ADDR")); v != "" {
		return v
	}
	// Free hosts (Render, Fly, Koyeb) inject PORT.
	if port := strings.TrimSpace(p.getenv("PORT")); port != "" {
		return ":" + port
	}
	return ":8787"
}

func (p *parser) integer(name string, def, lo, hi int) int {
	raw := strings.TrimSpace(p.getenv(name))
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < lo || v > hi {
		p.fail(name, fmt.Sprintf("must be an integer between %d and %d", lo, hi))
		return def
	}
	return v
}

func (p *parser) seconds(name string, def, lo, hi int) time.Duration {
	return time.Duration(p.integer(name, def, lo, hi)) * time.Second
}

func (p *parser) minutes(name string, def, lo, hi int) time.Duration {
	return time.Duration(p.integer(name, def, lo, hi)) * time.Minute
}

func (p *parser) boolean(name string, def bool) bool {
	raw := strings.TrimSpace(p.getenv(name))
	if raw == "" {
		return def
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		p.fail(name, "must be true or false")
		return def
	}
	return v
}

func (p *parser) list(name, def string) []string {
	var out []string
	for part := range strings.SplitSeq(p.str(name, def), ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, strings.TrimRight(part, "/"))
		}
	}
	return out
}

func (p *parser) intList(name, def string, lo, hi int) []int {
	var out []int
	for _, part := range p.list(name, def) {
		v, err := strconv.Atoi(part)
		if err != nil || v < lo || v > hi {
			p.fail(name, fmt.Sprintf("every value must be an integer between %d and %d", lo, hi))
			return nil
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		p.fail(name, "needs at least one value")
	}
	slices.Sort(out)
	return slices.Compact(out)
}
