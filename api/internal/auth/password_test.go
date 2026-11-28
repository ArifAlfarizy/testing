package auth

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestCheckPassword(t *testing.T) {
	cases := []struct {
		pw, name, code string
	}{
		{"abc", "", "password_too_short"},
		{"12345", "", "password_too_short"},
		{"123456", "", "password_too_common"},
		{"Password", "", "password_too_common"},
		{"bismillah", "", "password_too_common"},
		{"aaaaaaa", "", "password_too_common"},
		{"abcdefg", "", "password_too_common"},
		{"987654", "", "password_too_common"},
		{" spasi99", "", "password_spaces"},
		{strings.Repeat("x1", 40), "", "password_too_long"},
		{"Bakso Pak Ujang", "bakso pak ujang", "password_matches_name"},
		{"mangga-muda-7", "Bakso Pak Ujang", ""},
		{"kopi susu 88", "Rina", ""},
	}
	for _, c := range cases {
		p := CheckPassword(c.pw, c.name)
		got := ""
		if p != nil {
			got = p.Code
			if p.Message == "" {
				t.Errorf("%q: empty message", c.pw)
			}
		}
		if got != c.code {
			t.Errorf("CheckPassword(%q) = %q, want %q", c.pw, got, c.code)
		}
	}
}

func TestHashAndVerify(t *testing.T) {
	h, err := HashPassword("mangga-muda-7", bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(h, "mangga") {
		t.Fatal("hash contains the password")
	}
	if !VerifyPassword(h, "mangga-muda-7") {
		t.Fatal("correct password rejected")
	}
	if VerifyPassword(h, "mangga-muda-8") {
		t.Fatal("wrong password accepted")
	}
	if VerifyPassword("", "anything") {
		t.Fatal("empty hash must never verify")
	}
}

func TestTokens(t *testing.T) {
	a, ha := NewToken()
	b, hb := NewToken()
	if a == b || bytes.Equal(ha, hb) {
		t.Fatal("tokens must be unique")
	}
	if len(a) < 40 {
		t.Fatalf("token too short: %d", len(a))
	}
	if !bytes.Equal(HashToken(a), ha) {
		t.Fatal("hash mismatch")
	}
	if bytes.Contains(ha, []byte(a)) {
		t.Fatal("stored hash must not contain the token")
	}
}

func TestNames(t *testing.T) {
	if got := NormalizeName("  Bakso   Pak  Ujang "); got != "Bakso Pak Ujang" {
		t.Fatalf("got %q", got)
	}
	if NameKey("Bakso PAK ujang") != NameKey(" bakso pak  Ujang") {
		t.Fatal("keys should match")
	}
}

func TestRandomPassword(t *testing.T) {
	p := RandomPassword()
	if CheckPassword(p, "") != nil {
		t.Fatalf("random password %q fails the policy", p)
	}
}
