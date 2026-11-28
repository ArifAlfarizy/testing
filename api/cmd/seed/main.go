// Command seed creates synthetic vendors, residents, follows and home areas
// around a reference point. It is idempotent: running it again resets the
// demo accounts and never touches real (non-synthetic) accounts.
package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"
	"time"

	"kakilima/api/internal/auth"
	"kakilima/api/internal/db"
	"kakilima/api/internal/demo"
	"kakilima/api/internal/geo"
	"kakilima/api/internal/logging"
	"kakilima/api/internal/store"
	"kakilima/api/migrations"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func envFloat(name string, def float64) (float64, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number", name)
	}
	return v, nil
}

func run() error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	lat, err := envFloat("SEED_CENTER_LAT", demo.DefaultCenter.Lat)
	if err != nil {
		return err
	}
	lng, err := envFloat("SEED_CENTER_LNG", demo.DefaultCenter.Lng)
	if err != nil {
		return err
	}
	cellM, err := envFloat("GRID_CELL_METERS", 250)
	if err != nil {
		return err
	}
	center := geo.Point{Lat: lat, Lng: lng}
	grid := geo.Grid{CellMeters: cellM}

	// One password for all demo accounts: SEED_PASSWORD, or a fresh random one.
	password := os.Getenv("SEED_PASSWORD")
	if password == "" {
		password = auth.RandomPassword()
	}
	if p := auth.CheckPassword(password, ""); p != nil {
		return fmt.Errorf("SEED_PASSWORD: %s", p.Message)
	}

	ctx := context.Background()
	pool, err := db.Connect(ctx, url, 60*time.Second, logging.New(os.Stderr))
	if err != nil {
		return err
	}
	defer pool.Close()
	if _, err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		return err
	}
	st := store.New(pool)
	hash, err := auth.HashPassword(password, 11)
	if err != nil {
		return err
	}
	now := time.Now().UTC()

	ids := map[string]string{}
	for _, v := range demo.Vendors {
		row, err := st.UpsertSyntheticVendor(ctx, v.Code, v.ShopName, v.Goods, hash, v.Status, v.Visibility)
		if err != nil {
			return fmt.Errorf("vendor %s: %w (a real account may already use this name or code)", v.Code, err)
		}
		ids[v.Code] = row.ID
	}
	for _, r := range demo.Residents {
		row, err := st.UpsertSyntheticResident(ctx, r.Nickname, hash)
		if err != nil {
			return fmt.Errorf("resident %s: %w (a real account may already use this nickname)", r.Nickname, err)
		}
		home := grid.Snap(demo.Offset(center, r.Home[0], r.Home[1]))
		if _, err := st.SetHomeArea(ctx, row.ID, home, r.RadiusM, now); err != nil {
			return err
		}
		for _, code := range r.Follows {
			if _, err := st.Follow(ctx, row.ID, ids[code]); err != nil {
				return err
			}
			muted := false
			for _, m := range r.Muted {
				muted = muted || m == code
			}
			if err := st.SetMuted(ctx, row.ID, ids[code], muted); err != nil {
				return err
			}
		}
	}

	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "Synthetic vendors (log in with shop name):")
	fmt.Fprintln(tw, "  CODE\tSHOP NAME\tSTATUS\tVISIBILITY")
	for _, v := range demo.Vendors {
		fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\n", v.Code, v.ShopName, v.Status, v.Visibility)
	}
	fmt.Fprintln(tw, "Synthetic residents (log in with nickname):")
	for _, r := range demo.Residents {
		fmt.Fprintf(tw, "  %s\thome radius %d m\tfollows %v\n", r.Nickname, r.RadiusM, r.Follows)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Printf("Password for every demo account: %s\n", password)
	fmt.Printf("Reference point: %.5f, %.5f\n", center.Lat, center.Lng)
	return nil
}
