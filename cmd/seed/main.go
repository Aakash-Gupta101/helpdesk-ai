// Command seed loads demo data: one admin, two staff, two customers, eight
// knowledge-base articles and ten resolved tickets with staff replies.
// Without resolved tickets, search_similar_tickets has nothing to find.
//
// Admins are only ever created here, never through the public API:
// /auth/register always makes a customer. Running seed twice does nothing.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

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
	// One transaction: either all demo data is created, or none.
	err = store.Tx(ctx, func(tx *repository.Store) error {
		users, err := seedUsers(ctx, tx, hash)
		if err != nil {
			return err
		}
		if err := seedKB(ctx, tx); err != nil {
			return err
		}
		return seedTickets(ctx, tx, users)
	})
	if err != nil {
		return err
	}

	fmt.Println("seeded: 1 admin, 2 staff, 2 customers, 8 KB articles, 10 resolved tickets")
	fmt.Println("accounts (password from SEED_PASSWORD):")
	for _, u := range demoUsers() {
		fmt.Printf("  %-8s %s\n", u.role, u.email)
	}
	return nil
}

type demoUser struct {
	name  string
	email string
	role  model.Role
}

func demoUsers() []demoUser {
	return []demoUser{
		{"Admin", adminEmail, model.RoleAdmin},
		{"Priya (staff)", "priya@helpdesk.local", model.RoleStaff},
		{"Arjun (staff)", "arjun@helpdesk.local", model.RoleStaff},
		{"Asha", "asha@example.com", model.RoleCustomer},
		{"Ravi", "ravi@example.com", model.RoleCustomer},
	}
}

func seedUsers(ctx context.Context, tx *repository.Store, hash string) (map[string]*model.User, error) {
	users := map[string]*model.User{}
	for _, d := range demoUsers() {
		u := &model.User{Name: d.name, Email: d.email, PasswordHash: hash, Role: d.role}
		if err := tx.Users.Create(ctx, u); err != nil {
			return nil, fmt.Errorf("create %s: %w", d.email, err)
		}
		users[d.email] = u
	}
	return users, nil
}

func seedKB(ctx context.Context, tx *repository.Store) error {
	for _, a := range kbArticles() {
		article := &model.KBArticle{Title: a[0], Body: a[1]}
		if err := tx.KB.Create(ctx, article); err != nil {
			return fmt.Errorf("create article %q: %w", a[0], err)
		}
	}
	return nil
}

type demoTicket struct {
	customer string
	subject  string
	body     string
	category model.Category
	priority model.Priority
	reply    string
}

func seedTickets(ctx context.Context, tx *repository.Store, users map[string]*model.User) error {
	staff := users["priya@helpdesk.local"]
	start := time.Now().AddDate(0, 0, -30)
	for i, d := range resolvedTickets() {
		created := start.Add(time.Duration(i) * 49 * time.Hour)
		replied := created.Add(time.Duration(1+i%4) * time.Hour)
		resolved := created.Add(26 * time.Hour)
		ticket := &model.Ticket{
			Subject: d.subject, Body: d.body,
			Status: model.StatusResolved, Category: d.category, Priority: d.priority,
			CustomerID: users[d.customer].ID, AssigneeID: &staff.ID,
			TriageStatus: model.TriageDone, // never picked up by the triage worker
			FirstReplyAt: &replied, ResolvedAt: &resolved,
			CreatedAt: created, UpdatedAt: resolved,
		}
		if err := tx.Tickets.Create(ctx, ticket); err != nil {
			return fmt.Errorf("create ticket %q: %w", d.subject, err)
		}
		msg := &model.Message{TicketID: ticket.ID, AuthorID: staff.ID, Body: d.reply, CreatedAt: replied}
		if err := tx.Messages.Create(ctx, msg); err != nil {
			return fmt.Errorf("create reply for %q: %w", d.subject, err)
		}
	}
	return nil
}
