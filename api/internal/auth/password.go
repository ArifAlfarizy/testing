// Package auth holds password rules, hashing and opaque session tokens.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// MinPasswordLength is the minimum number of characters.
const MinPasswordLength = 6

// maxPasswordBytes is bcrypt's input limit.
const maxPasswordBytes = 72

// commonPasswords are rejected outright. Lowercase, compared case-insensitively.
var commonPasswords = map[string]struct{}{}

func init() {
	for _, p := range strings.Fields(`
		123456 1234567 12345678 123456789 1234567890 654321 111111 000000 112233 121212
		123123 123321 666666 696969 777777 888888 999999 555555 987654321 147258 159753
		password password1 passw0rd qwerty qwerty123 qwertyuiop asdfgh asdfghjkl zxcvbn
		abc123 abcdef abcd1234 iloveyou letmein welcome monkey dragon master sunshine
		princess football baseball admin admin123 secret 1q2w3e 1q2w3e4r azerty
		sayang sayangku cintaku bismillah alhamdulillah indonesia jakarta bandung
		surabaya merdeka rahasia katasandi sandiku kakilima pedagang jualan warung
		bakso sateayam gorengan`) {
		commonPasswords[p] = struct{}{}
	}
}

// PasswordProblem is a user-facing reason a password is rejected.
type PasswordProblem struct {
	Code    string
	Message string
}

// CheckPassword returns nil when the password is acceptable. name is the shop
// name or nickname, which must not be reused as the password.
func CheckPassword(pw, name string) *PasswordProblem {
	n := utf8.RuneCountInString(pw)
	switch {
	case n < MinPasswordLength:
		return &PasswordProblem{"password_too_short", "Kata sandi minimal 6 karakter."}
	case len(pw) > maxPasswordBytes:
		return &PasswordProblem{"password_too_long", "Kata sandi maksimal 72 karakter."}
	case strings.TrimSpace(pw) != pw:
		return &PasswordProblem{"password_spaces", "Kata sandi tidak boleh diawali atau diakhiri spasi."}
	}
	lower := strings.ToLower(pw)
	if _, ok := commonPasswords[lower]; ok {
		return &PasswordProblem{"password_too_common", "Kata sandi ini terlalu umum. Pakai gabungan kata atau angka yang mudah Anda ingat tetapi sulit ditebak orang lain."}
	}
	if allSame(pw) {
		return &PasswordProblem{"password_too_common", "Kata sandi tidak boleh berupa satu karakter yang diulang."}
	}
	if isSequence(lower) {
		return &PasswordProblem{"password_too_common", "Kata sandi tidak boleh berupa urutan seperti 123456 atau abcdef."}
	}
	if name != "" && strings.EqualFold(strings.ReplaceAll(pw, " ", ""), strings.ReplaceAll(name, " ", "")) {
		return &PasswordProblem{"password_matches_name", "Kata sandi tidak boleh sama dengan nama."}
	}
	return nil
}

func allSame(s string) bool {
	first, _ := utf8.DecodeRuneInString(s)
	for _, r := range s {
		if r != first {
			return false
		}
	}
	return true
}

func isSequence(s string) bool {
	if len(s) < 2 {
		return false
	}
	up, down := true, true
	for i := 1; i < len(s); i++ {
		if s[i] != s[i-1]+1 {
			up = false
		}
		if s[i] != s[i-1]-1 {
			down = false
		}
	}
	return up || down
}

// HashPassword hashes with bcrypt at the given cost.
func HashPassword(pw string, cost int) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), cost)
	return string(h), err
}

// dummyHash is compared against when an account does not exist, so a login
// for an unknown name takes as long as one for a known name.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)

// VerifyPassword reports whether pw matches hash. An empty hash runs a dummy
// comparison and returns false.
func VerifyPassword(hash, pw string) bool {
	if hash == "" {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// NewToken returns a random opaque token and the SHA-256 hash that is stored.
func NewToken() (token string, hash []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

// HashToken hashes a presented token for lookup.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// HashKey hashes a rate-limit key (account name or IP) so raw values are not stored.
func HashKey(kind, value string) []byte {
	sum := sha256.Sum256([]byte(kind + "\x00" + value))
	return sum[:]
}

// RandomPassword returns a readable random password for admin resets and seeds.
func RandomPassword() string {
	const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b[:5]) + "-" + string(b[5:])
}

// NormalizeName trims and collapses spaces. Key returns the case-insensitive
// form used for uniqueness and login lookup.
func NormalizeName(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// NameKey is the lookup key for a normalized name.
func NameKey(s string) string {
	return strings.ToLower(NormalizeName(s))
}
