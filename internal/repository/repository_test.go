package repository

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/testdb"
)

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m))
}

func newStore(t *testing.T) *Store {
	t.Helper()
	return NewStore(testdb.Open(t))
}

func mustUser(t *testing.T, s *Store, email string, role model.Role) *model.User {
	t.Helper()
	u := &model.User{Name: email, Email: email, PasswordHash: "x", Role: role}
	if err := s.Users.Create(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	return u
}

func mustTicket(t *testing.T, s *Store, customer uint, subject, body string, status model.Status) *model.Ticket {
	t.Helper()
	tk := &model.Ticket{
		Subject: subject, Body: body, Status: status,
		Priority: model.PriorityMedium, Category: model.CategoryOther,
		CustomerID: customer, TriageStatus: model.TriageDone,
	}
	if err := s.Tickets.Create(context.Background(), tk); err != nil {
		t.Fatal(err)
	}
	return tk
}

func TestSearchSimilar(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	cust := mustUser(t, s, "c@example.com", model.RoleCustomer)
	staff := mustUser(t, s, "s@example.com", model.RoleStaff)

	resolved := mustTicket(t, s, cust.ID, "Password reset email not received", "No email after reset", model.StatusResolved)
	closed := mustTicket(t, s, cust.ID, "Reset email missing", "password reset email never came", model.StatusClosed)
	mustTicket(t, s, cust.ID, "Password reset email still open", "password reset email", model.StatusOpen) // not resolved: excluded
	mustTicket(t, s, cust.ID, "Invoice download", "where is my invoice", model.StatusResolved)             // no match
	current := mustTicket(t, s, cust.ID, "Password reset email", "password reset email", model.StatusResolved)

	// The customer's own messages and internal notes are not "the staff reply".
	s.Messages.Create(ctx, &model.Message{TicketID: resolved.ID, AuthorID: cust.ID, Body: "any news?"})
	s.Messages.Create(ctx, &model.Message{TicketID: resolved.ID, AuthorID: staff.ID, Body: "internal only", Internal: true})
	s.Messages.Create(ctx, &model.Message{TicketID: resolved.ID, AuthorID: staff.ID, Body: "Check your spam folder."})

	got, err := s.Tickets.SearchSimilar(ctx, current.ID, "password reset email", 5)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[uint]SimilarTicket{}
	for _, g := range got {
		ids[g.ID] = g
	}
	if len(got) != 2 || ids[resolved.ID].ID == 0 || ids[closed.ID].ID == 0 {
		t.Fatalf("got %+v, want only the resolved and closed matches", got)
	}
	if ids[resolved.ID].StaffReply != "Check your spam folder." {
		t.Errorf("staff reply = %q", ids[resolved.ID].StaffReply)
	}

	limited, _ := s.Tickets.SearchSimilar(ctx, current.ID, "password reset email", 1)
	if len(limited) != 1 {
		t.Errorf("limit 1 returned %d", len(limited))
	}
}

func TestSearchIsSafeFromSQLInjection(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	s.KB.Create(ctx, &model.KBArticle{Title: "Refund policy", Body: "Refunds within 14 days."})

	for _, q := range []string{"'; DROP TABLE kb_articles;--", "x' OR '1'='1"} {
		got, err := s.KB.Search(ctx, q, 5)
		if err != nil {
			t.Fatalf("search %q: %v", q, err)
		}
		if len(got) != 0 {
			t.Errorf("search %q returned %d rows", q, len(got))
		}
	}
	if all, err := s.KB.List(ctx); err != nil || len(all) != 1 {
		t.Errorf("table damaged: %d rows, %v", len(all), err)
	}
}

func TestKBSearchRanksBestFirst(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	s.KB.Create(ctx, &model.KBArticle{Title: "Invoices", Body: "Download invoices. A refund appears on the next invoice."})
	s.KB.Create(ctx, &model.KBArticle{Title: "Refund policy", Body: "Refund rules: refund within 14 days. Each refund is reviewed."})

	got, err := s.KB.Search(ctx, "refund", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Title != "Refund policy" {
		t.Errorf("order = %v, want Refund policy first", titles(got))
	}
}

func TestKBCrud(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	a := &model.KBArticle{Title: "Old", Body: "Body"}
	if err := s.KB.Create(ctx, a); err != nil {
		t.Fatal(err)
	}
	a.Title = "New"
	if err := s.KB.Update(ctx, a); err != nil {
		t.Fatal(err)
	}
	got, err := s.KB.GetByID(ctx, a.ID)
	if err != nil || got.Title != "New" {
		t.Errorf("get = %+v, %v", got, err)
	}
	if err := s.KB.Delete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.KB.Delete(ctx, a.ID); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
	if _, err := s.KB.GetByID(ctx, a.ID); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("get deleted: err = %v", err)
	}
}

func TestTransactionRollsBack(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	boom := errors.New("boom")
	err := s.Tx(ctx, func(tx *Store) error {
		mustUser(t, tx, "ghost@example.com", model.RoleCustomer)
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if _, err := s.Users.GetByEmail(ctx, "ghost@example.com"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("user survived the rollback: err = %v", err)
	}
	if err := s.Ping(ctx); err != nil {
		t.Errorf("ping: %v", err)
	}
}

func TestDuplicateEmail(t *testing.T) {
	s := newStore(t)
	mustUser(t, s, "a@example.com", model.RoleCustomer)
	err := s.Users.Create(context.Background(), &model.User{Name: "b", Email: "a@example.com", PasswordHash: "x", Role: model.RoleCustomer})
	if !errors.Is(err, ErrDuplicate) {
		t.Errorf("err = %v, want ErrDuplicate", err)
	}
	if err := s.Users.UpdateRole(context.Background(), 9999, model.RoleStaff); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("update missing user: err = %v", err)
	}
}

func titles(as []model.KBArticle) []string {
	var out []string
	for _, a := range as {
		out = append(out, a.Title)
	}
	return out
}
