package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

func TestTicketListFilters(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	alice := mustUser(t, s, "a@example.com", model.RoleCustomer)
	bob := mustUser(t, s, "b@example.com", model.RoleCustomer)
	staff := mustUser(t, s, "s@example.com", model.RoleStaff)

	t1 := mustTicket(t, s, alice.ID, "one", "x", model.StatusOpen)
	t2 := mustTicket(t, s, alice.ID, "two", "x", model.StatusResolved)
	mustTicket(t, s, bob.ID, "three", "x", model.StatusOpen)
	t1.AssigneeID, t1.Priority, t1.Category = &staff.ID, model.PriorityUrgent, model.CategoryBilling
	if err := s.Tickets.Update(ctx, t1); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		filter TicketFilter
		want   int64
	}{
		{"all", TicketFilter{}, 3},
		{"customer", TicketFilter{CustomerID: &alice.ID}, 2},
		{"assignee", TicketFilter{AssigneeID: &staff.ID}, 1},
		{"status", TicketFilter{Status: model.StatusResolved}, 1},
		{"priority", TicketFilter{Priority: model.PriorityUrgent}, 1},
		{"category", TicketFilter{Category: model.CategoryBilling}, 1},
		{"combined, no match", TicketFilter{CustomerID: &bob.ID, Category: model.CategoryBilling}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.filter.Page, tt.filter.Limit = 1, 20
			items, total, err := s.Tickets.List(ctx, tt.filter)
			if err != nil {
				t.Fatal(err)
			}
			if total != tt.want || int64(len(items)) != tt.want {
				t.Errorf("total %d, items %d, want %d", total, len(items), tt.want)
			}
		})
	}

	page2, total, _ := s.Tickets.List(ctx, TicketFilter{Page: 2, Limit: 2})
	if total != 3 || len(page2) != 1 {
		t.Errorf("page 2: total %d, items %d", total, len(page2))
	}
	if _, err := s.Tickets.GetByID(ctx, 9999); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("missing ticket: err = %v", err)
	}
	_ = t2
}

func TestTriageStatusQueries(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	c := mustUser(t, s, "c@example.com", model.RoleCustomer)
	t1 := mustTicket(t, s, c.ID, "one", "x", model.StatusOpen)
	t2 := mustTicket(t, s, c.ID, "two", "x", model.StatusOpen)
	s.Tickets.SetTriageStatus(ctx, t1.ID, model.TriagePending)
	s.Tickets.SetTriageStatus(ctx, t2.ID, model.TriageFailed)

	ids, err := s.Tickets.PendingTriageIDs(ctx)
	if err != nil || len(ids) != 1 || ids[0] != t1.ID {
		t.Errorf("pending = %v, %v; want [%d]", ids, err, t1.ID)
	}
	if ok, _ := s.Tickets.ClaimTriage(ctx, t1.ID); ok {
		t.Error("claimed a ticket that was already pending")
	}
	if ok, _ := s.Tickets.ClaimTriage(ctx, t2.ID); !ok {
		t.Error("could not claim a failed ticket")
	}
	if ids, _ := s.Tickets.PendingTriageIDs(ctx); len(ids) != 2 {
		t.Errorf("pending after claim = %v", ids)
	}
}

func TestMessagesAndUsers(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	c := mustUser(t, s, "c@example.com", model.RoleCustomer)
	staff := mustUser(t, s, "s@example.com", model.RoleStaff)
	tk := mustTicket(t, s, c.ID, "one", "x", model.StatusOpen)
	s.Messages.Create(ctx, &model.Message{TicketID: tk.ID, AuthorID: c.ID, Body: "public"})
	s.Messages.Create(ctx, &model.Message{TicketID: tk.ID, AuthorID: staff.ID, Body: "note", Internal: true})

	public, _ := s.Messages.ListByTicket(ctx, tk.ID, false)
	all, _ := s.Messages.ListByTicket(ctx, tk.ID, true)
	if len(public) != 1 || len(all) != 2 || all[0].Body != "public" {
		t.Errorf("public %d, all %d", len(public), len(all))
	}

	users, err := s.Users.List(ctx)
	if err != nil || len(users) != 2 || users[0].ID != c.ID {
		t.Errorf("users = %v, %v", users, err)
	}
	if err := s.Users.UpdateRole(ctx, c.ID, model.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Users.GetByID(ctx, c.ID)
	if got.Role != model.RoleAdmin {
		t.Errorf("role = %q", got.Role)
	}
}

func TestRefreshTokens(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := mustUser(t, s, "c@example.com", model.RoleCustomer)
	tok := &model.RefreshToken{UserID: u.ID, TokenHash: "hash-1", ExpiresAt: time.Now().Add(time.Hour)}
	if err := s.Tokens.Create(ctx, tok); err != nil {
		t.Fatal(err)
	}

	got, err := s.Tokens.Consume(ctx, "hash-1")
	if err != nil || got.UserID != u.ID {
		t.Fatalf("consume = %+v, %v", got, err)
	}
	if _, err := s.Tokens.Consume(ctx, "hash-1"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("second consume: err = %v, want ErrNotFound", err)
	}

	s.Tokens.Create(ctx, &model.RefreshToken{UserID: u.ID, TokenHash: "hash-2", ExpiresAt: time.Now().Add(time.Hour)})
	if err := s.Tokens.DeleteByHash(ctx, "hash-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Tokens.Consume(ctx, "hash-2"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("deleted token still usable: err = %v", err)
	}
}

func TestDraftsAndStats(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	c := mustUser(t, s, "c@example.com", model.RoleCustomer)
	staff := mustUser(t, s, "s@example.com", model.RoleStaff)
	tk := mustTicket(t, s, c.ID, "one", "x", model.StatusOpen)

	if _, err := s.Drafts.Latest(ctx, tk.ID); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("no drafts: err = %v", err)
	}
	newDraft := func(reply string) *model.AIDraft {
		d := &model.AIDraft{TicketID: tk.ID, SuggestedCategory: model.CategoryAccount, SuggestedPriority: model.PriorityHigh,
			Reply: reply, Status: model.DraftPendingReview, Model: "m", Steps: 3}
		if err := s.Drafts.Create(ctx, d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	first := newDraft("first")
	second := newDraft("second")

	latest, _ := s.Drafts.Latest(ctx, tk.ID)
	if latest.ID != second.ID {
		t.Errorf("latest = %d, want %d", latest.ID, second.ID)
	}
	if ok, err := s.Drafts.Decide(ctx, first.ID, model.DraftRejected, staff.ID, "old"); !ok || err != nil {
		t.Errorf("decide first: %v %v", ok, err)
	}
	if ok, _ := s.Drafts.Decide(ctx, first.ID, model.DraftApproved, staff.ID, ""); ok {
		t.Error("decided the same draft twice")
	}
	s.Drafts.Decide(ctx, second.ID, model.DraftApproved, staff.ID, "")

	byDraft, _ := s.Stats.DraftCountsByStatus(ctx)
	if byDraft[model.DraftApproved] != 1 || byDraft[model.DraftRejected] != 1 {
		t.Errorf("draft counts = %v", byDraft)
	}
	byTicket, _ := s.Stats.TicketCountsByStatus(ctx)
	if byTicket[model.StatusOpen] != 1 {
		t.Errorf("ticket counts = %v", byTicket)
	}

	if avg, _ := s.Stats.AvgFirstResponseSeconds(ctx); avg != nil {
		t.Errorf("avg with no replies = %v, want nil", *avg)
	}
	replied := tk.CreatedAt.Add(2 * time.Hour)
	tk.FirstReplyAt = &replied
	s.Tickets.Update(ctx, tk)
	avg, err := s.Stats.AvgFirstResponseSeconds(ctx)
	if err != nil || avg == nil || *avg < 7199 || *avg > 7201 {
		t.Errorf("avg = %v, %v; want 7200", avg, err)
	}
}
