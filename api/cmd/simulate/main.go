// Command simulate walks synthetic vendors along short routes through the
// test-only API, so the map and push notifications can be demonstrated and
// tested without walking around with a phone. The server must run with
// ENABLE_TEST_ENDPOINTS=true.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"kakilima/api/internal/demo"
	"kakilima/api/internal/geo"
	"kakilima/api/internal/roaming"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "simulate:", err)
		os.Exit(1)
	}
}

type client struct {
	base  string
	token string
	http  *http.Client
}

func (c *client) do(ctx context.Context, method, path string, body any, out any) (int, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil {
		return resp.StatusCode, json.Unmarshal(raw, out)
	}
	return resp.StatusCode, nil
}

// wake calls /healthz until the server answers. Free hosts sleep when idle
// and the first request can take tens of seconds.
func (c *client) wake(ctx context.Context) error {
	deadline := time.Now().Add(90 * time.Second)
	for attempt := 1; ; attempt++ {
		status, err := c.do(ctx, http.MethodGet, "/healthz", nil, nil)
		if err == nil && status == http.StatusOK {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("server did not wake up: %w", err)
		}
		fmt.Printf("connecting to %s (attempt %d)...\n", c.base, attempt)
		select {
		case <-time.After(3 * time.Second):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func run() error {
	api := flag.String("api", envOr("API_BASE_URL", "http://localhost:8787"), "API base URL")
	token := flag.String("token", os.Getenv("TEST_ENDPOINTS_TOKEN"), "test endpoint token (or TEST_ENDPOINTS_TOKEN)")
	codes := flag.String("vendors", "DMBKS2,DMSTE3,DMRTK4,DMSYR5", "comma-separated synthetic vendor codes")
	tick := flag.Duration("tick", 10*time.Second, "time between updates in demo mode")
	step := flag.Float64("step", 120, "meters walked per update")
	adaptive := flag.Bool("adaptive", false, "use the adaptive roaming interval from /api/v1/config instead of -tick")
	lat := flag.Float64("lat", demo.DefaultCenter.Lat, "reference latitude")
	lng := flag.Float64("lng", demo.DefaultCenter.Lng, "reference longitude")
	duration := flag.Duration("for", 0, "stop after this long (0 runs until Ctrl+C)")
	flag.Parse()

	if *token == "" {
		return errors.New("set -token or TEST_ENDPOINTS_TOKEN")
	}
	c := &client{base: strings.TrimRight(*api, "/"), token: *token, http: &http.Client{Timeout: 20 * time.Second}}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *duration)
		defer cancel()
	}
	if err := c.wake(ctx); err != nil {
		return err
	}

	var cfg struct {
		Min  int     `json:"roaming_interval_min_sec"`
		Max  int     `json:"roaming_interval_max_sec"`
		Grid float64 `json:"grid_cell_m"`
	}
	if _, err := c.do(ctx, http.MethodGet, "/api/v1/config", nil, &cfg); err != nil {
		return err
	}
	grid := geo.Grid{CellMeters: cfg.Grid}
	limits := roaming.Limits{Min: *tick, Max: *tick}
	if *adaptive {
		limits = roaming.Limits{Min: time.Duration(cfg.Min) * time.Second, Max: time.Duration(cfg.Max) * time.Second}
	}

	center := geo.Point{Lat: *lat, Lng: *lng}
	routes := map[string][][2]float64{}
	for _, v := range demo.Vendors {
		routes[v.Code] = v.Route
	}
	var wg sync.WaitGroup
	for code := range strings.SplitSeq(*codes, ",") {
		code = strings.ToUpper(strings.TrimSpace(code))
		route, ok := routes[code]
		if !ok {
			return fmt.Errorf("unknown synthetic vendor %s", code)
		}
		wg.Go(func() { walk(ctx, c, code, demo.NewWalker(center, route), grid, *step, limits) })
	}
	wg.Wait()

	// Finish every session so nothing lingers on the map.
	finishCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for code := range strings.SplitSeq(*codes, ",") {
		code = strings.ToUpper(strings.TrimSpace(code))
		if _, err := c.do(finishCtx, http.MethodPost, "/api/v1/test/sim/vendors/"+code+"/finish", nil, nil); err != nil {
			fmt.Printf("%s: finish: %v\n", code, err)
		} else {
			fmt.Printf("%s: session finished\n", code)
		}
	}
	return nil
}

func walk(ctx context.Context, c *client, code string, w *demo.Walker, grid geo.Grid, step float64, limits roaming.Limits) {
	var interval time.Duration
	var lastCell *geo.Point
	for {
		pos := w.Step(step)
		cell := grid.Snap(pos)
		moved := lastCell == nil || *lastCell != cell
		lastCell = &cell
		var out struct {
			Accepted bool `json:"accepted"`
			Session  struct {
				State string `json:"state"`
				OnMap bool   `json:"on_map"`
			} `json:"session"`
		}
		_, err := c.do(ctx, http.MethodPost, "/api/v1/test/sim/vendors/"+code+"/position", map[string]float64{"lat": cell.Lat, "lng": cell.Lng}, &out)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			fmt.Printf("%s: %v\n", code, err)
		default:
			fmt.Printf("%s %s: cell %.5f,%.5f accepted=%v on_map=%v\n", time.Now().Format("15:04:05"), code, cell.Lat, cell.Lng, out.Accepted, out.Session.OnMap)
		}
		interval = roaming.NextInterval(interval, moved, limits)
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}
