// Package triage runs the AI triage agent on a ticket, and (from
// pool.go) runs it in the background for every new ticket.
package triage

import (
	"context"
	"errors"
	"strings"

	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/ai"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
)

// MaxSteps caps model calls per ticket (course, lesson 23.5).
const MaxSteps = 8

// ErrIncomplete means the model finished without calling both write tools.
// A half-finished draft is never saved.
var ErrIncomplete = errors.New("triage incomplete: set_triage and draft_reply must both be called")

// Searcher is what the read-only tools need. The store implements it in
// production; tests pass a fake with fixed results.
type Searcher interface {
	SearchSimilar(ctx context.Context, excludeID uint, query string, limit int) ([]repository.SimilarTicket, error)
	SearchKB(ctx context.Context, query string, limit int) ([]model.KBArticle, error)
}

// Result is a finished triage, ready to be saved as an AI draft.
type Result struct {
	Category model.Category
	Priority model.Priority
	Reply    string
	Summary  string
	Steps    int
}

type Triager struct {
	llm    ai.LLM
	search Searcher
	log    *zap.Logger
}

func NewTriager(llm ai.LLM, search Searcher, log *zap.Logger) *Triager {
	return &Triager{llm: llm, search: search, log: log}
}

// Run triages one ticket. It reads only; saving is the caller's job.
func (t *Triager) Run(ctx context.Context, ticket *model.Ticket) (Result, error) {
	d := &draft{}
	agent := ai.NewAgent(t.llm, MaxSteps, t.log.With(zap.Uint("ticket_id", ticket.ID)))

	out, err := agent.Run(ctx, buildMessages(ticket), t.tools(ticket, d), ai.Goal{
		Remind:      d.reminder,
		Done:        func() bool { return d.triaged && d.drafted },
		FinalPrompt: "Triage and draft are saved. Now answer with one sentence that summarises the ticket.",
	})
	if err != nil {
		return Result{Steps: out.Steps}, err
	}
	if !d.triaged || !d.drafted {
		return Result{Steps: out.Steps}, ErrIncomplete
	}
	return Result{
		Category: d.category,
		Priority: d.priority,
		Reply:    d.reply,
		Summary:  cleanSummary(out.Answer),
		Steps:    out.Steps,
	}, nil
}

// StoreSearcher adapts the repositories to the Searcher interface.
type StoreSearcher struct {
	Store *repository.Store
}

func (s StoreSearcher) SearchSimilar(ctx context.Context, excludeID uint, query string, limit int) ([]repository.SimilarTicket, error) {
	return s.Store.Tickets.SearchSimilar(ctx, excludeID, query, limit)
}

func (s StoreSearcher) SearchKB(ctx context.Context, query string, limit int) ([]model.KBArticle, error) {
	return s.Store.KB.Search(ctx, query, limit)
}

// cleanSummary drops a lead-in line such as "Here is the summary:" that
// small models like to add before the actual sentence.
func cleanSummary(answer string) string {
	answer = strings.TrimSpace(answer)
	if intro, rest, found := strings.Cut(answer, "\n"); found && strings.HasSuffix(strings.TrimSpace(intro), ":") {
		return strings.TrimSpace(rest)
	}
	return answer
}
