package httpapi

import (
	"bufio"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"kakilima/api/internal/testutil"
)

// TestOpenAPIMatchesRoutes keeps api/openapi.yaml honest: every route the
// server mounts (with test endpoints enabled) is documented with the same
// method, and every documented operation exists.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	cfg := testutil.Config(t, map[string]string{"ENABLE_TEST_ENDPOINTS": "true"})
	srv := New(cfg, nil, slog.New(slog.DiscardHandler), time.Now, nil)
	router, ok := srv.Handler().(chi.Routes)
	if !ok {
		t.Fatal("handler is not a chi router")
	}
	var served []string
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(strings.ReplaceAll(route, "/*", ""), "/")
		served = append(served, strings.ToLower(method)+" "+route)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	f, err := os.Open("../../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	pathRE := regexp.MustCompile(`^  (/\S*):\s*$`)
	methodRE := regexp.MustCompile(`^    (get|post|put|delete|patch):\s*$`)
	var documented []string
	inPaths, current := false, ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "paths:" {
			inPaths = true
			continue
		}
		if !inPaths {
			continue
		}
		if m := pathRE.FindStringSubmatch(line); m != nil {
			current = m[1]
		} else if m := methodRE.FindStringSubmatch(line); m != nil && current != "" {
			documented = append(documented, m[1]+" "+current)
		}
	}
	slices.Sort(served)
	slices.Sort(documented)
	for _, r := range served {
		if !slices.Contains(documented, r) {
			t.Errorf("route %q is served but not in openapi.yaml", r)
		}
	}
	for _, d := range documented {
		if !slices.Contains(served, d) {
			t.Errorf("openapi.yaml documents %q but the server does not serve it", d)
		}
	}
	if len(served) < 30 {
		t.Fatalf("only %d routes found", len(served))
	}
}
