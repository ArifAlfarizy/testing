// Command admin is the team's tool for approving vendors and resetting
// passwords during the trial. It needs only DATABASE_URL.
//
//	admin pending
//	admin approve <code>
//	admin reject <code>
//	admin reset-password vendor <code-or-shop-name>
//	admin reset-password resident <nickname>
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"
	_ "time/tzdata"

	"kakilima/api/internal/admin"
	"kakilima/api/internal/db"
	"kakilima/api/internal/logging"
	"kakilima/api/internal/store"
)

const usage = `usage:
  admin pending                                   list vendors waiting for approval
  admin approve <code>                            approve a vendor
  admin reject <code>                             reject a vendor and end its session
  admin reset-password vendor <code|shop name>    print a new random password
  admin reset-password resident <nickname>        print a new random password`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "admin:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("missing command\n" + usage)
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url, 30*time.Second, logging.New(os.Stderr))
	if err != nil {
		return err
	}
	defer pool.Close()
	a := &admin.Admin{Store: store.New(pool), BcryptCost: 11, Now: time.Now}

	switch {
	case args[0] == "pending" && len(args) == 1:
		list, err := a.Pending(ctx)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			fmt.Println("No pending vendors.")
			return nil
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "CODE\tSHOP NAME\tGOODS\tREGISTERED (WIB)")
		for _, v := range list {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", v.Code, v.ShopName, v.Goods, v.CreatedAt.In(jakarta()).Format("2006-01-02 15:04"))
		}
		return tw.Flush()
	case args[0] == "approve" && len(args) == 2:
		v, err := a.Approve(ctx, args[1])
		if err != nil {
			return notFound(err, "vendor")
		}
		fmt.Printf("Approved %s (%s).\n", v.Code, v.ShopName)
	case args[0] == "reject" && len(args) == 2:
		v, err := a.Reject(ctx, args[1])
		if err != nil {
			return notFound(err, "vendor")
		}
		fmt.Printf("Rejected %s (%s). Any open session was ended.\n", v.Code, v.ShopName)
	case args[0] == "reset-password" && len(args) >= 3 && args[1] == "vendor":
		v, pw, err := a.ResetVendorPassword(ctx, strings.Join(args[2:], " "))
		if err != nil {
			return notFound(err, "vendor")
		}
		fmt.Printf("New password for %s (%s): %s\nAll existing logins were signed out. Give the password to the vendor in person.\n", v.Code, v.ShopName, pw)
	case args[0] == "reset-password" && len(args) >= 3 && args[1] == "resident":
		r, pw, err := a.ResetResidentPassword(ctx, strings.Join(args[2:], " "))
		if err != nil {
			return notFound(err, "resident")
		}
		fmt.Printf("New password for resident %s: %s\nAll existing logins were signed out.\n", r.Nickname, pw)
	default:
		return errors.New("unknown command\n" + usage)
	}
	return nil
}

func notFound(err error, what string) error {
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("no %s found with that code or name", what)
	}
	return err
}

func jakarta() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}
