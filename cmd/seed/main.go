// Command seed creates the first admin. Admins are never created through
// the public API: /auth/register always makes a customer.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/config"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/service"
)

const adminEmail = "admin@helpdesk.local"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed failed:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	password := os.Getenv("SEED_PASSWORD")
	if len(password) < 8 {
		return errors.New("SEED_PASSWORD must be set (at least 8 characters)")
	}
	db, err := repository.Connect(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	store := repository.NewStore(db)
	ctx := context.Background()

	if _, err := store.Users.GetByEmail(ctx, adminEmail); err == nil {
		fmt.Println("already seeded: nothing to do")
		return nil
	} else if !errors.Is(err, model.ErrNotFound) {
		return err
	}

	hash, err := service.HashPassword(password)
	if err != nil {
		return err
	}
	admin := &model.User{Name: "Admin", Email: adminEmail, PasswordHash: hash, Role: model.RoleAdmin}
	if err := store.Users.Create(ctx, admin); err != nil {
		return err
	}
	fmt.Printf("created admin %s (password from SEED_PASSWORD)\n", adminEmail)
	return nil
}
