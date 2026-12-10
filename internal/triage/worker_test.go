package triage

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/ai"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/testdb"
)

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m))
}

func newWorkerFixture(t *testing.T, llm ai.LLM, timeout time.Duration) (*Worker, *repository.Store, *model.Ticket) {
	t.Helper()
	store := repository.NewStore(testdb.Open(t))
	ctx := context.Background()
	cust := &model.User{Name: "c", Email: "c@example.com", PasswordHash: "x", Role: model.RoleCustomer}
	if err := store.Users.Create(ctx, cust); err != nil {
		t.Fatal(err)
	}
	ticket := &model.Ticket{
		Subject: "Password reset email never arrives", Body: "Nothing comes.",
		Status: model.StatusOpen, Priority: model.PriorityMedium, Category: model.CategoryOther,
		CustomerID: cust.ID, TriageStatus: model.TriagePending,
	}
	if err := store.Tickets.Create(ctx, ticket); err != nil {
		t.Fatal(err)
	}
	triager := NewTriager(llm, StoreSearcher{Store: store}, zap.NewNop())
	return NewWorker(store, triager, "test-model", timeout, zap.NewNop()), store, ticket
}

func TestWorkerSavesDraft(t *testing.T) {
	llm := &fakeLLM{replies: []ai.Message{searchBoth, triageAndDraft, answer("No reset email.")}}
	w, store, ticket := newWorkerFixture(t, llm, time.Minute)

	w.Process(context.Background(), ticket.ID)

	draft, err := store.Drafts.Latest(context.Background(), ticket.ID)
	if err != nil {
		t.Fatalf("no draft saved: %v", err)
	}
	if draft.Status != model.DraftPendingReview || draft.SuggestedCategory != model.CategoryAccount ||
		draft.Reply != "Please check your spam folder." || draft.Model != "test-model" || draft.Steps != 3 {
		t.Errorf("draft = %+v", draft)
	}
	got, _ := store.Tickets.GetByID(context.Background(), ticket.ID)
	if got.TriageStatus != model.TriageDone {
		t.Errorf("triage_status = %q, want done", got.TriageStatus)
	}
	// The ticket itself is not changed until staff approve.
	if got.Category != model.CategoryOther || got.Status != model.StatusOpen {
		t.Errorf("ticket changed before approval: %+v", got)
	}
}

func TestWorkerMarksFailedAndSavesNothing(t *testing.T) {
	llm := &fakeLLM{replies: []ai.Message{searchBoth, answer("I give up.")}} // never drafts
	w, store, ticket := newWorkerFixture(t, llm, time.Minute)

	w.Process(context.Background(), ticket.ID)

	if _, err := store.Drafts.Latest(context.Background(), ticket.ID); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("a half-finished draft was saved: err = %v", err)
	}
	got, _ := store.Tickets.GetByID(context.Background(), ticket.ID)
	if got.TriageStatus != model.TriageFailed {
		t.Errorf("triage_status = %q, want failed", got.TriageStatus)
	}
}

// slowLLM waits until the context is cancelled, like a model that is too slow.
type slowLLM struct{}

func (slowLLM) Chat(ctx context.Context, _ []ai.Message, _ []ai.Tool) (ai.Message, error) {
	<-ctx.Done()
	return ai.Message{}, ctx.Err()
}

func TestWorkerTimeout(t *testing.T) {
	w, store, ticket := newWorkerFixture(t, slowLLM{}, 50*time.Millisecond)
	start := time.Now()
	w.Process(context.Background(), ticket.ID)
	if time.Since(start) > 5*time.Second {
		t.Error("timeout did not stop the run")
	}
	got, _ := store.Tickets.GetByID(context.Background(), ticket.ID)
	if got.TriageStatus != model.TriageFailed {
		t.Errorf("triage_status = %q, want failed after a timeout", got.TriageStatus)
	}
}

func TestWorkerMissingTicket(t *testing.T) {
	w, _, _ := newWorkerFixture(t, &fakeLLM{}, time.Minute)
	w.Process(context.Background(), 9999) // must not panic
}
