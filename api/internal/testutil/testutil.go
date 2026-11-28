// Package testutil provides a real PostgreSQL database, a controllable clock,
// a captured log and a fake browser push service for integration tests.
package testutil

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"kakilima/api/internal/config"
	"kakilima/api/internal/db"
	"kakilima/api/migrations"
)

// NewDB creates an empty database on TEST_DATABASE_URL's server, migrates it
// and drops it when the test ends. Without TEST_DATABASE_URL the test is
// skipped, unless KAKILIMA_REQUIRE_DB=1 (set by make test), where it fails.
func NewDB(t testing.TB) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		if os.Getenv("KAKILIMA_REQUIRE_DB") == "1" {
			t.Fatal("TEST_DATABASE_URL is required (make test starts a test database)")
		}
		t.Skip("TEST_DATABASE_URL not set; run `make test` for integration tests")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect test server: %v", err)
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	name := "kakilima_t_" + hex.EncodeToString(b)
	// Database names cannot be parameters; name is built from hex digits only.
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatalf("create database: %v", err)
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := db.Connect(ctx, u.String(), 10*time.Second, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
		_ = admin.Close(context.Background())
	})
	return pool
}

// Clock is a manually advanced clock.
type Clock struct {
	mu sync.Mutex
	t  time.Time
}

// NewClock starts at t.
func NewClock(t time.Time) *Clock { return &Clock{t: t.UTC()} }

// Now returns the current fake time.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

// Advance moves the clock forward.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// Set moves the clock to t.
func (c *Clock) Set(t time.Time) {
	c.mu.Lock()
	c.t = t.UTC()
	c.mu.Unlock()
}

// LogBuffer is a concurrency-safe log sink.
type LogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *LogBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// String returns everything logged so far.
func (l *LogBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// Logger returns a debug-level JSON logger writing into the buffer, so tests
// check even the most verbose output for leaks.
func (l *LogBuffer) Logger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(l, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// VAPIDKeys returns a fresh key pair as base64url strings.
func VAPIDKeys(t testing.TB) (public, private string) {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding
	return enc.EncodeToString(k.PublicKey().Bytes()), enc.EncodeToString(k.Bytes())
}

// Config returns a valid test configuration. overrides replace env values.
func Config(t testing.TB, overrides map[string]string) *config.Config {
	pub, priv := VAPIDKeys(t)
	env := map[string]string{
		"DATABASE_URL":            "postgres://unused/for-tests",
		"VAPID_PUBLIC_KEY":        pub,
		"VAPID_PRIVATE_KEY":       priv,
		"VAPID_SUBJECT":           "mailto:tim@example.org",
		"CORS_ALLOWED_ORIGINS":    "http://localhost:5174",
		"BCRYPT_COST":             "4",
		"PUSH_ALLOW_ANY_ENDPOINT": "true",
		"ENABLE_TEST_ENDPOINTS":   "true",
		"TEST_ENDPOINTS_TOKEN":    "test-token-0123456789",
	}
	for k, v := range overrides {
		env[k] = v
	}
	cfg, err := config.LoadFrom(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// PushMessage is one decrypted message received by the fake push service.
type PushMessage struct {
	Endpoint      string
	TTL           string
	Authorization string
	Payload       map[string]any
	Raw           string
}

// FakePush is a stand-in for a browser push service (FCM, Mozilla, Apple).
// It decrypts every message with the subscriber keys it handed out, exactly
// as a browser would, so tests can read the real payload.
type FakePush struct {
	Server *httptest.Server

	mu       sync.Mutex
	subs     map[string]*fakeSub // by path
	messages []PushMessage
	status   map[string]int // forced response status by path
}

type fakeSub struct {
	priv *ecdh.PrivateKey
	auth []byte
}

// NewFakePush starts the fake service.
func NewFakePush(t testing.TB) *FakePush {
	f := &FakePush{subs: map[string]*fakeSub{}, status: map[string]int{}}
	f.Server = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.Server.Close)
	return f
}

// Subscription is the JSON a browser would send to the API.
type Subscription struct {
	Endpoint string            `json:"endpoint"`
	Keys     map[string]string `json:"keys"`
}

// NewSubscription creates a subscriber with fresh keys.
func (f *FakePush) NewSubscription(t testing.TB) Subscription {
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	path := "/push/" + hex.EncodeToString(b)
	f.mu.Lock()
	f.subs[path] = &fakeSub{priv: priv, auth: auth}
	f.mu.Unlock()
	enc := base64.RawURLEncoding
	return Subscription{Endpoint: f.Server.URL + path, Keys: map[string]string{
		"p256dh": enc.EncodeToString(priv.PublicKey().Bytes()),
		"auth":   enc.EncodeToString(auth),
	}}
}

// RespondWith forces a status code (e.g. 410) for one subscription.
func (f *FakePush) RespondWith(endpoint string, status int) {
	u, _ := url.Parse(endpoint)
	f.mu.Lock()
	f.status[u.Path] = status
	f.mu.Unlock()
}

// Messages returns the messages received so far.
func (f *FakePush) Messages() []PushMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]PushMessage(nil), f.messages...)
}

// MessagesFor returns messages delivered to one endpoint.
func (f *FakePush) MessagesFor(endpoint string) []PushMessage {
	var out []PushMessage
	for _, m := range f.Messages() {
		if m.Endpoint == endpoint {
			out = append(out, m)
		}
	}
	return out
}

func (f *FakePush) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	sub := f.subs[r.URL.Path]
	forced := f.status[r.URL.Path]
	f.mu.Unlock()
	if forced != 0 {
		w.WriteHeader(forced)
		return
	}
	if sub == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	body, _ := io.ReadAll(r.Body)
	plain, err := decrypt(sub, body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	msg := PushMessage{Endpoint: f.Server.URL + r.URL.Path, TTL: r.Header.Get("TTL"),
		Authorization: r.Header.Get("Authorization"), Raw: string(plain)}
	_ = json.Unmarshal(plain, &msg.Payload)
	f.mu.Lock()
	f.messages = append(f.messages, msg)
	f.mu.Unlock()
	w.WriteHeader(http.StatusCreated)
}

// decrypt implements the receiving side of RFC 8291 (aes128gcm).
func decrypt(sub *fakeSub, body []byte) ([]byte, error) {
	if len(body) < 21 {
		return nil, errors.New("short body")
	}
	salt := body[:16]
	_ = binary.BigEndian.Uint32(body[16:20]) // record size
	idLen := int(body[20])
	if len(body) < 21+idLen {
		return nil, errors.New("short header")
	}
	asPublicBytes := body[21 : 21+idLen]
	ciphertext := body[21+idLen:]
	asPublic, err := ecdh.P256().NewPublicKey(asPublicBytes)
	if err != nil {
		return nil, fmt.Errorf("server key: %w", err)
	}
	shared, err := sub.priv.ECDH(asPublic)
	if err != nil {
		return nil, err
	}
	info := append(append([]byte("WebPush: info\x00"), sub.priv.PublicKey().Bytes()...), asPublicBytes...)
	ikm, err := hkdf.Key(sha256.New, shared, sub.auth, string(info), 32)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}
	plain = bytes.TrimRight(plain, "\x00")
	if len(plain) == 0 || plain[len(plain)-1] != 0x02 {
		return nil, errors.New("missing padding delimiter")
	}
	return plain[:len(plain)-1], nil
}

// Contains reports whether any of the needles occurs in s.
func Contains(s string, needles ...string) (string, bool) {
	for _, n := range needles {
		if n != "" && strings.Contains(s, n) {
			return n, true
		}
	}
	return "", false
}
