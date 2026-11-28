package config

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
)

func keys(t *testing.T) (string, string) {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(k.Bytes())
}

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func valid(t *testing.T) map[string]string {
	pub, priv := keys(t)
	return map[string]string{
		"DATABASE_URL": "postgres://x/y", "VAPID_PUBLIC_KEY": pub, "VAPID_PRIVATE_KEY": priv, "VAPID_SUBJECT": "mailto:tim@example.org",
	}
}

func TestDefaults(t *testing.T) {
	c, err := LoadFrom(env(valid(t)))
	if err != nil {
		t.Fatal(err)
	}
	if c.GridCellMeters != 250 || c.HomeRadiusDefault != 500 || len(c.HomeRadiusOptions) != 3 {
		t.Fatalf("grid/radius defaults: %+v", c)
	}
	if c.RoamingIntervalMin.Seconds() != 120 || c.RoamingIntervalMax.Seconds() != 300 {
		t.Fatalf("interval defaults: %v %v", c.RoamingIntervalMin, c.RoamingIntervalMax)
	}
	if c.EnableTestEndpoints {
		t.Fatal("test endpoints must be off by default")
	}
	if c.VAPIDSubject != "tim@example.org" {
		t.Fatalf("mailto: prefix should be stripped, got %q", c.VAPIDSubject)
	}
}

func TestMissingRequiredValuesAreNamed(t *testing.T) {
	_, err := LoadFrom(env(map[string]string{}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, name := range []string{"DATABASE_URL", "VAPID_PUBLIC_KEY", "VAPID_PRIVATE_KEY", "VAPID_SUBJECT"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not name %s: %v", name, err)
		}
	}
}

func TestBadVAPIDKeysFailAtStartup(t *testing.T) {
	m := valid(t)
	_, otherPriv := keys(t)
	cases := map[string]map[string]string{
		"garbage public":  {"VAPID_PUBLIC_KEY": "not-a-key"},
		"garbage private": {"VAPID_PRIVATE_KEY": "!!!"},
		"mismatched pair": {"VAPID_PRIVATE_KEY": otherPriv},
	}
	for name, over := range cases {
		t.Run(name, func(t *testing.T) {
			e := map[string]string{}
			for k, v := range m {
				e[k] = v
			}
			for k, v := range over {
				e[k] = v
			}
			if _, err := LoadFrom(env(e)); err == nil || !strings.Contains(err.Error(), "VAPID") {
				t.Fatalf("expected VAPID error, got %v", err)
			}
		})
	}
}

func TestInvalidValues(t *testing.T) {
	cases := map[string]string{
		"GRID_CELL_METERS":         "abc",
		"CORS_ALLOWED_ORIGINS":     "*",
		"ROAMING_INTERVAL_MIN_SEC": "600",
		"HOME_RADIUS_DEFAULT_M":    "450",
		"ENABLE_TEST_ENDPOINTS":    "true", // without a token
		"APP_ENV":                  "staging",
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			e := valid(t)
			e[name] = value
			if _, err := LoadFrom(env(e)); err == nil {
				t.Fatalf("%s=%s should be rejected", name, value)
			}
		})
	}
}

func TestProductionRefusesAnyPushEndpoint(t *testing.T) {
	e := valid(t)
	e["APP_ENV"] = "production"
	e["PUSH_ALLOW_ANY_ENDPOINT"] = "true"
	if _, err := LoadFrom(env(e)); err == nil {
		t.Fatal("expected error")
	}
}

func TestPortFromHost(t *testing.T) {
	e := valid(t)
	e["PORT"] = "10000"
	c, err := LoadFrom(env(e))
	if err != nil || c.HTTPAddr != ":10000" {
		t.Fatalf("PORT not used: %v %v", c, err)
	}
}
