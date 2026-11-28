package httpapi

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"kakilima/api/internal/auth"
	"kakilima/api/internal/geo"
)

var (
	uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	codeRE = regexp.MustCompile(`^[2-9A-HJ-NP-Z]{6}$`)
	hhmmRE = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])$`)
)

func validUUID(s string) bool { return uuidRE.MatchString(s) }

// normalizeCode accepts lower case and surrounding spaces from people typing a code.
func normalizeCode(s string) (string, bool) {
	c := strings.ToUpper(strings.TrimSpace(s))
	return c, codeRE.MatchString(c)
}

// validationError is a 422 with a stable code and a helpful message.
type validationError struct {
	code, message string
}

func (v *validationError) write(w http.ResponseWriter) {
	writeError(w, http.StatusUnprocessableEntity, v.code, v.message)
}

func invalid(code, format string, args ...any) *validationError {
	return &validationError{code: code, message: fmt.Sprintf(format, args...)}
}

// cleanText normalizes spaces and checks length and allowed characters.
func cleanText(raw, label string, minLen, maxLen int) (string, *validationError) {
	s := auth.NormalizeName(raw)
	n := utf8.RuneCountInString(s)
	if n < minLen || n > maxLen {
		return "", invalid("validation_failed", "%s harus %d sampai %d karakter.", label, minLen, maxLen)
	}
	for _, r := range s {
		if unicode.IsControl(r) || strings.ContainsRune("<>{}\\`", r) {
			return "", invalid("validation_failed", "%s berisi karakter yang tidak diizinkan.", label)
		}
	}
	return s, nil
}

func checkPoint(lat, lng *float64) (geo.Point, *validationError) {
	if lat == nil || lng == nil {
		return geo.Point{}, invalid("validation_failed", "Kolom lat dan lng wajib diisi.")
	}
	p := geo.Point{Lat: *lat, Lng: *lng}
	if !p.Valid() {
		return geo.Point{}, invalid("validation_failed", "Koordinat di luar jangkauan.")
	}
	return p, nil
}

// parseBBox reads "minLng,minLat,maxLng,maxLat" (Leaflet's toBBoxString order).
func parseBBox(raw string, maxSpan float64) (geo.BBox, *validationError) {
	parts := strings.Split(raw, ",")
	if len(parts) != 4 {
		return geo.BBox{}, invalid("bbox_invalid", "Parameter bbox harus berisi minLng,minLat,maxLng,maxLat.")
	}
	var v [4]float64
	for i, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return geo.BBox{}, invalid("bbox_invalid", "Parameter bbox harus berisi angka.")
		}
		v[i] = f
	}
	b := geo.BBox{MinLng: v[0], MinLat: v[1], MaxLng: v[2], MaxLat: v[3]}
	if !(geo.Point{Lat: b.MinLat, Lng: b.MinLng}).Valid() || !(geo.Point{Lat: b.MaxLat, Lng: b.MaxLng}).Valid() ||
		b.MinLat > b.MaxLat || b.MinLng > b.MaxLng {
		return geo.BBox{}, invalid("bbox_invalid", "Batas peta tidak valid.")
	}
	if b.MaxLat-b.MinLat > maxSpan || b.MaxLng-b.MinLng > maxSpan {
		return geo.BBox{}, invalid("bbox_too_large", "Area peta terlalu luas. Perbesar peta untuk melihat pedagang.")
	}
	return b, nil
}

func parseHHMM(s string) (int, bool) {
	m := hhmmRE.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	h, _ := strconv.Atoi(m[1])
	mm, _ := strconv.Atoi(m[2])
	return h*60 + mm, true
}

func formatHHMM(minute int) string {
	return fmt.Sprintf("%02d:%02d", minute/60, minute%60)
}

// pushHostSuffixes are the browser push services we deliver to. Restricting
// hosts keeps the server from being used to POST to arbitrary URLs.
var pushHostSuffixes = []string{
	"fcm.googleapis.com",
	"push.services.mozilla.com",
	"push.apple.com",
	"notify.windows.com",
}

func checkPushSubscription(endpoint, p256dh, authKey string, allowAny bool) *validationError {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || len(endpoint) > 1024 {
		return invalid("push_subscription_invalid", "Alamat langganan notifikasi tidak valid.")
	}
	if !allowAny {
		if u.Scheme != "https" {
			return invalid("push_subscription_invalid", "Alamat langganan notifikasi harus memakai HTTPS.")
		}
		host := strings.ToLower(u.Hostname())
		ok := false
		for _, s := range pushHostSuffixes {
			if host == s || strings.HasSuffix(host, "."+s) {
				ok = true
				break
			}
		}
		if !ok {
			return invalid("push_service_not_supported", "Layanan notifikasi peramban ini belum didukung.")
		}
	} else if u.Scheme != "https" && u.Scheme != "http" {
		return invalid("push_subscription_invalid", "Alamat langganan notifikasi tidak valid.")
	}
	if k, err := b64url(p256dh); err != nil || len(k) != 65 || k[0] != 0x04 {
		return invalid("push_subscription_invalid", "Kunci langganan notifikasi (p256dh) tidak valid.")
	}
	if k, err := b64url(authKey); err != nil || len(k) != 16 {
		return invalid("push_subscription_invalid", "Kunci langganan notifikasi (auth) tidak valid.")
	}
	return nil
}

func b64url(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}
