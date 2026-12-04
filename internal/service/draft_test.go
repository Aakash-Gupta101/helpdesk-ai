package service

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

type draftFixture struct {
	*ticketFixture
	drafts *DraftService
	queue  *fakeQueue
	ticket *model.Ticket
	draft  *model.AIDraft
}

func newDraftFixture(t *testing.T) *draftFixture {
	t.Helper()
	f := newTicketFixture(t)
	queue := &fakeQueue{}
	f.svc = NewTicketService(f.store, queue)
	ticket := f.raise(t, f.alice, "Password reset email never arrives")
	draft := &model.AIDraft{
		TicketID: ticket.ID, SuggestedCategory: model.CategoryAccount, SuggestedPriority: model.PriorityHigh,
		Reply: "Please check your spam folder.", Summary: "No reset email.",
		Status: model.DraftPendingReview, Model: "test", Steps: 3,
	}
	if err := f.store.Drafts.Create(context.Background(), draft); err != nil {
		t.Fatal(err)
	}
	f.store.Tickets.SetTriageStatus(context.Background(), ticket.ID, model.TriageDone)
	return &draftFixture{ticketFixture: f, drafts: NewDraftService(f.store, queue), queue: queue, ticket: ticket, draft: draft}
}

func TestCreateQueuesTriage(t *testing.T) {
	f := newDraftFixture(t)
	if len(f.queue.ids) != 1 || f.queue.ids[0] != f.ticket.ID {
		t.Errorf("queued %v, want [%d]", f.queue.ids, f.ticket.ID)
	}

	f.queue.full = true
	ticket := f.raise(t, f.alice, "Queue is full")
	got, _ := f.store.Tickets.GetByID(context.Background(), ticket.ID)
	if ticket.TriageStatus != model.TriageFailed || got.TriageStatus != model.TriageFailed {
		t.Errorf("full queue: triage_status = %q / %q, want failed", ticket.TriageStatus, got.TriageStatus)
	}
}

func TestApproveDoesAllFourChanges(t *testing.T) {
	f := newDraftFixture(t)
	ctx := context.Background()

	res, err := f.drafts.Approve(ctx, f.staff, f.ticket.ID, "  Edited: please check spam.  ")
	if err != nil {
		t.Fatal(err)
	}
	draft, _ := f.store.Drafts.Latest(ctx, f.ticket.ID)
	ticket, _ := f.store.Tickets.GetByID(ctx, f.ticket.ID)
	msgs, _ := f.store.Messages.ListByTicket(ctx, f.ticket.ID, false)

	if draft.Status != model.DraftApproved || draft.ReviewedBy == nil || *draft.ReviewedBy != f.staffID {
		t.Errorf("1. draft = %+v", draft)
	}
	if len(msgs) != 1 || msgs[0].Body != "Edited: please check spam." || msgs[0].AuthorID != f.staffID || msgs[0].Internal {
		t.Errorf("2. messages = %+v", msgs)
	}
	if ticket.Category != model.CategoryAccount || ticket.Priority != model.PriorityHigh {
		t.Errorf("3. ticket = %s/%s", ticket.Category, ticket.Priority)
	}
	if ticket.Status != model.StatusWaitingCustomer || ticket.FirstReplyAt == nil {
		t.Errorf("4. status = %s, first_reply_at = %v", ticket.Status, ticket.FirstReplyAt)
	}
	if res.Message.Body != "Edited: please check spam." {
		t.Errorf("result = %+v", res.Message)
	}

	// A second approval of the same draft is refused.
	if _, err := f.drafts.Approve(ctx, f.staff, f.ticket.ID, ""); !errors.Is(err, ErrDraftNotPending) {
		t.Errorf("double approve: err = %v, want ErrDraftNotPending", err)
	}
}

func TestApproveWithoutEditUsesDraftReply(t *testing.T) {
	f := newDraftFixture(t)
	res, err := f.drafts.Approve(context.Background(), f.staff, f.ticket.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Message.Body != "Please check your spam folder." {
		t.Errorf("message = %q", res.Message.Body)
	}
}

// If any of the four writes fails, none of them may stay.
func TestApproveRollsBackOnFailure(t *testing.T) {
	f := newDraftFixture(t)
	ctx := context.Background()
	db := f.db
	// A test-only trigger makes inserting this message fail, after the draft
	// was already marked approved inside the transaction.
	mustExec(t, db, `CREATE OR REPLACE FUNCTION fail_message() RETURNS trigger AS $$
		BEGIN IF NEW.body = 'FAIL' THEN RAISE EXCEPTION 'forced failure'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql`)
	mustExec(t, db, `CREATE TRIGGER fail_message BEFORE INSERT ON messages FOR EACH ROW EXECUTE FUNCTION fail_message()`)
	t.Cleanup(func() { mustExec(t, db, `DROP TRIGGER IF EXISTS fail_message ON messages`) })

	if _, err := f.drafts.Approve(ctx, f.staff, f.ticket.ID, "FAIL"); err == nil {
		t.Fatal("approve succeeded, want the forced failure")
	}

	draft, _ := f.store.Drafts.Latest(ctx, f.ticket.ID)
	ticket, _ := f.store.Tickets.GetByID(ctx, f.ticket.ID)
	msgs, _ := f.store.Messages.ListByTicket(ctx, f.ticket.ID, true)
	if draft.Status != model.DraftPendingReview {
		t.Errorf("draft status = %q, want pending_review after rollback", draft.Status)
	}
	if ticket.Status != model.StatusOpen || ticket.Category != model.CategoryOther || ticket.FirstReplyAt != nil {
		t.Errorf("ticket changed despite rollback: %+v", ticket)
	}
	if len(msgs) != 0 {
		t.Errorf("message saved despite rollback: %+v", msgs)
	}
}

func TestRejectAndStateChecks(t *testing.T) {
	f := newDraftFixture(t)
	ctx := context.Background()

	draft, err := f.drafts.Reject(ctx, f.staff, f.ticket.ID, "  Promises a refund  ")
	if err != nil {
		t.Fatal(err)
	}
	if draft.Status != model.DraftRejected || draft.RejectReason != "Promises a refund" {
		t.Errorf("draft = %+v", draft)
	}
	saved, _ := f.store.Drafts.Latest(ctx, f.ticket.ID)
	if saved.RejectReason != "Promises a refund" {
		t.Errorf("reason not saved: %q", saved.RejectReason)
	}
	if _, err := f.drafts.Approve(ctx, f.staff, f.ticket.ID, ""); !errors.Is(err, ErrDraftNotPending) {
		t.Errorf("approve after reject: err = %v", err)
	}
	if _, err := f.drafts.Reject(ctx, f.staff, f.ticket.ID, ""); !errors.Is(err, ErrDraftNotPending) {
		t.Errorf("reject twice: err = %v", err)
	}
	// Nothing was sent to the customer.
	if msgs, _ := f.store.Messages.ListByTicket(ctx, f.ticket.ID, true); len(msgs) != 0 {
		t.Errorf("reject posted %d messages", len(msgs))
	}

	other := f.raise(t, f.alice, "No draft yet")
	if _, err := f.drafts.Latest(ctx, other.ID); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("latest with no draft: err = %v", err)
	}
	if _, err := f.drafts.Latest(ctx, 9999); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("latest for missing ticket: err = %v", err)
	}
}

func TestApproveOnClosedTicket(t *testing.T) {
	f := newDraftFixture(t)
	closed := model.StatusClosed
	if _, err := f.svc.Update(context.Background(), f.alice, f.ticket.ID, UpdateTicketInput{Status: &closed}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.drafts.Approve(context.Background(), f.staff, f.ticket.ID, ""); !errors.Is(err, ErrTicketClosed) {
		t.Errorf("err = %v, want ErrTicketClosed", err)
	}
}

func TestRetriage(t *testing.T) {
	f := newDraftFixture(t)
	ctx := context.Background()
	f.queue.ids = nil

	if err := f.drafts.Retriage(ctx, f.ticket.ID); err != nil {
		t.Fatal(err)
	}
	if len(f.queue.ids) != 1 {
		t.Errorf("queued %v", f.queue.ids)
	}
	// Already pending: refused, not queued twice.
	if err := f.drafts.Retriage(ctx, f.ticket.ID); !errors.Is(err, ErrTriageRunning) {
		t.Errorf("second retriage: err = %v, want ErrTriageRunning", err)
	}

	f.store.Tickets.SetTriageStatus(ctx, f.ticket.ID, model.TriageDone)
	f.queue.full = true
	if err := f.drafts.Retriage(ctx, f.ticket.ID); !errors.Is(err, ErrQueueFull) {
		t.Errorf("full queue: err = %v, want ErrQueueFull", err)
	}
	got, _ := f.store.Tickets.GetByID(ctx, f.ticket.ID)
	if got.TriageStatus != model.TriageFailed {
		t.Errorf("triage_status = %q, want failed", got.TriageStatus)
	}
	if err := f.drafts.Retriage(ctx, 9999); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("missing ticket: err = %v", err)
	}
}

func TestStats(t *testing.T) {
	f := newDraftFixture(t)
	ctx := context.Background()
	stats := NewStatsService(f.store)

	empty, err := stats.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if empty.AvgFirstResponseSeconds != nil || empty.Drafts.ApprovalRate != nil || empty.Drafts.PendingReview != 1 {
		t.Errorf("before review: %+v", empty)
	}

	if _, err := f.drafts.Approve(ctx, f.staff, f.ticket.ID, ""); err != nil {
		t.Fatal(err)
	}
	second := f.raise(t, f.alice, "Second")
	f.store.Drafts.Create(ctx, &model.AIDraft{TicketID: second.ID, SuggestedCategory: model.CategoryOther,
		SuggestedPriority: model.PriorityLow, Reply: "x", Status: model.DraftPendingReview, Model: "m"})
	if _, err := f.drafts.Reject(ctx, f.staff, second.ID, ""); err != nil {
		t.Fatal(err)
	}

	got, err := stats.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.TicketsByStatus[model.StatusWaitingCustomer] != 1 || got.TicketsByStatus[model.StatusOpen] != 1 {
		t.Errorf("by status = %v", got.TicketsByStatus)
	}
	if _, ok := got.TicketsByStatus[model.StatusClosed]; !ok {
		t.Error("statuses with no tickets should still be listed")
	}
	if got.AvgFirstResponseSeconds == nil || *got.AvgFirstResponseSeconds < 0 {
		t.Errorf("avg first response = %v", got.AvgFirstResponseSeconds)
	}
	if got.Drafts.Approved != 1 || got.Drafts.Rejected != 1 || got.Drafts.ApprovalRate == nil || *got.Drafts.ApprovalRate != 0.5 {
		t.Errorf("drafts = %+v", got.Drafts)
	}
}

func mustExec(t *testing.T, db *gorm.DB, sql string) {
	t.Helper()
	if err := db.Exec(sql).Error; err != nil {
		t.Fatalf("exec: %v", err)
	}
}
