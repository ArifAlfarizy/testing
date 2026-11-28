// Package admin implements the team's manual account tasks during the trial.
// There is deliberately no web interface for any of this.
package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"kakilima/api/internal/auth"
	"kakilima/api/internal/store"
)

// Admin wraps the store with admin operations.
type Admin struct {
	Store      *store.Store
	BcryptCost int
	Now        func() time.Time
}

// Pending lists vendors waiting for approval.
func (a *Admin) Pending(ctx context.Context) ([]store.Vendor, error) {
	return a.Store.PendingVendors(ctx)
}

func normCode(code string) string { return strings.ToUpper(strings.TrimSpace(code)) }

// Approve marks a vendor approved. "Everyone nearby" becomes selectable.
func (a *Admin) Approve(ctx context.Context, code string) (store.Vendor, error) {
	return a.Store.SetVendorStatus(ctx, normCode(code), "approved")
}

// Reject marks a vendor rejected, resets visibility and ends any open session.
func (a *Admin) Reject(ctx context.Context, code string) (store.Vendor, error) {
	v, err := a.Store.SetVendorStatus(ctx, normCode(code), "rejected")
	if err != nil {
		return v, err
	}
	return v, a.Store.EndOpenSessions(ctx, v.ID, a.Now())
}

// ResetVendorPassword sets a new random password, revokes all tokens and
// returns the new password so the team can hand it over in person.
func (a *Admin) ResetVendorPassword(ctx context.Context, codeOrName string) (store.Vendor, string, error) {
	v, err := a.Store.VendorByCode(ctx, normCode(codeOrName))
	if errors.Is(err, store.ErrNotFound) {
		v, err = a.Store.VendorByNameKey(ctx, auth.NameKey(codeOrName))
	}
	if err != nil {
		return v, "", err
	}
	pw, hash, err := a.newPassword()
	if err != nil {
		return v, "", err
	}
	return v, pw, a.Store.SetVendorPassword(ctx, v.ID, hash, a.Now())
}

// ResetResidentPassword does the same for a resident nickname.
func (a *Admin) ResetResidentPassword(ctx context.Context, nickname string) (store.Resident, string, error) {
	r, err := a.Store.ResidentByNameKey(ctx, auth.NameKey(nickname))
	if err != nil {
		return r, "", err
	}
	pw, hash, err := a.newPassword()
	if err != nil {
		return r, "", err
	}
	return r, pw, a.Store.SetResidentPassword(ctx, r.ID, hash, a.Now())
}

func (a *Admin) newPassword() (string, string, error) {
	pw := auth.RandomPassword()
	hash, err := auth.HashPassword(pw, a.BcryptCost)
	if err != nil {
		return "", "", fmt.Errorf("hash: %w", err)
	}
	return pw, hash, nil
}
