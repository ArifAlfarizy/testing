// Command migrate applies SQL migrations. It is idempotent.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"kakilima/api/internal/db"
	"kakilima/api/internal/logging"
	"kakilima/api/migrations"
)

func main() {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		fmt.Fprintln(os.Stderr, "migrate: DATABASE_URL is required")
		os.Exit(1)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url, 60*time.Second, logging.New(os.Stderr))
	if err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
	defer pool.Close()
	applied, err := db.Migrate(ctx, pool, migrations.FS)
	if err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
	if len(applied) == 0 {
		fmt.Println("migrate: schema is up to date")
		return
	}
	for _, v := range applied {
		fmt.Println("migrate: applied", v)
	}
}
