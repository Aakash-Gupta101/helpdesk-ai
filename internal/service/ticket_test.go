package service

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/testdb"
)

type ticketFixture struct {
	db      *gorm.DB
	store   *repository.Store
	svc     *TicketService
	alice   model.Actor // customer
	bob     model.Actor // another customer
	staff   model.Actor
	staffID uint
}

func newTicketFixture(t *testing.T) *ticketFixture {
	t.Helper()
	db := testdb.Open(t)
	store := repository.NewStore(db)
	alice := createUser(t, store, "alice@example.com", model.RoleCustomer)
	bob := createUser(t, store, "bob@example.com", model.RoleCustomer)
	staff := createUser(t, store, "staff@example.com", model.RoleStaff)
	return &ticketFixture{
		db:      db,
		store:   store,
		svc:     NewTicketService(store, &fakeQueue{}),
		alice:   model.Actor{UserID: alice.ID, Role: model.RoleCustomer},
		bob:     model.Actor{UserID: bob.ID, Role: model.RoleCustomer},
		staff:   model.Actor{UserID: staff.ID, Role: model.RoleStaff},
		staffID: staff.ID,
	}
}

func (f *ticketFixture) raise(t *testing.T, actor model.Actor, subject string) *model.Ticket {
	t.Helper()
	ticket, err := f.svc.Create(context.Background(), actor, CreateTicketInput{Subject: subject, Body: "details"})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}
	return ticket
}

func TestCreateTicketDefaults(t *testing.T) {
	f := newTicketFixture(t)
	ticket := f.raise(t, f.alice, "  Cannot log in  ")

	if ticket.Subject != "Cannot log in" || ticket.CustomerID != f.alice.UserID {
		t.Errorf("ticket = %+v", ticket)
	}
	if ticket.Status != model.StatusOpen || ticket.Priority != model.PriorityMedium ||
		ticket.Category != model.CategoryOther || ticket.TriageStatus != model.TriagePending {
		t.Errorf("defaults wrong: %s %s %s %s", ticket.Status, ticket.Priority, ticket.Category, ticket.TriageStatus)
	}

	var verr *ValidationError
	if _, err := f.svc.Create(context.Background(), f.alice, CreateTicketInput{Subject: "   ", Body: "x"}); !errors.As(err, &verr) {
		t.Errorf("blank subject: err = %v, want ValidationError", err)
	}
}

func TestCustomersOnlySeeOwnTickets(t *testing.T) {
	f := newTicketFixture(t)
	ctx := context.Background()
	mine := f.raise(t, f.alice, "Alice ticket")
	f.raise(t, f.bob, "Bob ticket")

	if _, err := f.svc.Get(ctx, f.bob, mine.ID); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("bob reading alice's ticket: err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.AddMessage(ctx, f.bob, mine.ID, "hi", false); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("bob replying on alice's ticket: err = %v, want ErrNotFound", err)
	}

	page, err := f.svc.List(ctx, f.alice, ListTicketsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].ID != mine.ID {
		t.Errorf("alice sees %d tickets, want only her own", page.Total)
	}

	staffPage, _ := f.svc.List(ctx, f.staff, ListTicketsInput{})
	if staffPage.Total != 2 {
		t.Errorf("staff sees %d tickets, want 2", staffPage.Total)
	}
}

func TestListFiltersAndPaging(t *testing.T) {
	f := newTicketFixture(t)
	ctx := context.Background()
	for range 5 {
		f.raise(t, f.alice, "Ticket")
	}
	last := f.raise(t, f.alice, "Newest")
	urgent := model.PriorityUrgent
	assignee := f.staffID
	if _, err := f.svc.Update(ctx, f.staff, last.ID, UpdateTicketInput{Priority: &urgent, AssigneeID: &assignee}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		in        ListTicketsInput
		wantTotal int64
		wantItems int
	}{
		{"defaults", ListTicketsInput{}, 6, 6},
		{"page 2 of 4", ListTicketsInput{Page: 2, Limit: 4}, 6, 2},
		{"priority urgent", ListTicketsInput{Priority: model.PriorityUrgent}, 1, 1},
		{"assigned to me", ListTicketsInput{AssignedToMe: true}, 1, 1},
		{"status closed", ListTicketsInput{Status: model.StatusClosed}, 0, 0},
		{"limit capped at 100", ListTicketsInput{Limit: 500}, 6, 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := f.svc.List(ctx, f.staff, tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if page.Total != tt.wantTotal || len(page.Items) != tt.wantItems {
				t.Errorf("got total %d items %d, want %d and %d", page.Total, len(page.Items), tt.wantTotal, tt.wantItems)
			}
			if page.Limit > 100 {
				t.Errorf("limit = %d, want at most 100", page.Limit)
			}
		})
	}

	page, _ := f.svc.List(ctx, f.staff, ListTicketsInput{})
	if page.Items[0].ID != last.ID {
		t.Error("list is not newest first")
	}
}

func TestConversationAndStatusFlow(t *testing.T) {
	f := newTicketFixture(t)
	ctx := context.Background()
	ticket := f.raise(t, f.alice, "Refund question")

	// Internal note: hidden from the customer, no status change.
	if _, err := f.svc.AddMessage(ctx, f.staff, ticket.ID, "check billing first", true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.AddMessage(ctx, f.alice, ticket.ID, "sneaky", true); !errors.Is(err, ErrForbidden) {
		t.Errorf("customer internal note: err = %v, want ErrForbidden", err)
	}
	assertStatus(t, f, ticket.ID, model.StatusOpen)

	// Public staff reply → waiting_customer, first_reply_at set.
	if _, err := f.svc.AddMessage(ctx, f.staff, ticket.ID, "Can you share the invoice number?", false); err != nil {
		t.Fatal(err)
	}
	got := assertStatus(t, f, ticket.ID, model.StatusWaitingCustomer)
	if got.FirstReplyAt == nil {
		t.Error("first_reply_at not set by staff reply")
	}

	// Customer answers → back to open.
	if _, err := f.svc.AddMessage(ctx, f.alice, ticket.ID, "INV-42", false); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, f, ticket.ID, model.StatusOpen)

	alice, _ := f.svc.Get(ctx, f.alice, ticket.ID)
	staff, _ := f.svc.Get(ctx, f.staff, ticket.ID)
	if len(alice.Messages) != 2 || len(staff.Messages) != 3 {
		t.Errorf("customer sees %d messages, staff %d; want 2 and 3", len(alice.Messages), len(staff.Messages))
	}
	for _, m := range alice.Messages {
		if m.Internal {
			t.Error("customer received an internal note")
		}
	}

	if _, err := f.svc.AddMessage(ctx, f.alice, ticket.ID, "   ", false); err == nil {
		t.Error("blank message accepted")
	}
}

func TestUpdateRules(t *testing.T) {
	f := newTicketFixture(t)
	ctx := context.Background()
	ticket := f.raise(t, f.alice, "Broken page")
	resolved, closed, high := model.StatusResolved, model.StatusClosed, model.PriorityHigh

	// Customer may only close, nothing else.
	if _, err := f.svc.Update(ctx, f.alice, ticket.ID, UpdateTicketInput{Priority: &high}); !errors.Is(err, ErrForbidden) {
		t.Errorf("customer priority change: err = %v, want ErrForbidden", err)
	}
	if _, err := f.svc.Update(ctx, f.alice, ticket.ID, UpdateTicketInput{Status: &resolved}); !errors.Is(err, ErrForbidden) {
		t.Errorf("customer resolving: err = %v, want ErrForbidden", err)
	}
	if _, err := f.svc.Update(ctx, f.bob, ticket.ID, UpdateTicketInput{Status: &closed}); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("bob closing alice's ticket: err = %v, want ErrNotFound", err)
	}

	// Assignee must be staff or admin.
	customerID := f.alice.UserID
	var verr *ValidationError
	if _, err := f.svc.Update(ctx, f.staff, ticket.ID, UpdateTicketInput{AssigneeID: &customerID}); !errors.As(err, &verr) {
		t.Errorf("customer as assignee: err = %v, want ValidationError", err)
	}
	missing := uint(9999)
	if _, err := f.svc.Update(ctx, f.staff, ticket.ID, UpdateTicketInput{AssigneeID: &missing}); !errors.As(err, &verr) {
		t.Errorf("unknown assignee: err = %v, want ValidationError", err)
	}
	staffID, zero := f.staffID, uint(0)
	updated, err := f.svc.Update(ctx, f.staff, ticket.ID, UpdateTicketInput{AssigneeID: &staffID, Status: &resolved})
	if err != nil {
		t.Fatal(err)
	}
	if updated.AssigneeID == nil || *updated.AssigneeID != staffID || updated.ResolvedAt == nil {
		t.Errorf("assign + resolve failed: %+v", updated)
	}
	updated, _ = f.svc.Update(ctx, f.staff, ticket.ID, UpdateTicketInput{AssigneeID: &zero})
	if updated.AssigneeID != nil {
		t.Error("assignee_id 0 did not unassign")
	}

	// Customer closes their own ticket; closed is final.
	if _, err := f.svc.Update(ctx, f.alice, ticket.ID, UpdateTicketInput{Status: &closed}); err != nil {
		t.Fatalf("customer close: %v", err)
	}
	inProgress := model.StatusInProgress
	if _, err := f.svc.Update(ctx, f.staff, ticket.ID, UpdateTicketInput{Status: &inProgress}); !errors.Is(err, ErrTicketClosed) {
		t.Errorf("reopening closed: err = %v, want ErrTicketClosed", err)
	}
	if _, err := f.svc.AddMessage(ctx, f.alice, ticket.ID, "one more thing", false); !errors.Is(err, ErrTicketClosed) {
		t.Errorf("reply on closed: err = %v, want ErrTicketClosed", err)
	}
}

func assertStatus(t *testing.T, f *ticketFixture, id uint, want model.Status) *model.Ticket {
	t.Helper()
	got, err := f.store.Tickets.GetByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != want {
		t.Fatalf("status = %q, want %q", got.Status, want)
	}
	return got
}
